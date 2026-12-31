package auth

import (
	"context"
	"crypto/rand"
	"strings"
	"sync"
	"testing"
	"time"

	"kitandbard/internal/storage"
	"kitandbard/internal/storage/tenantdb"
)

func authFixture(t *testing.T, seed ...func(*storage.Store)) (*Service, string, *time.Time) {
	t.Helper()
	store, err := storage.Open(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	now := time.Unix(1800000000, 0)
	for _, prepare := range seed {
		prepare(store)
	}
	// Each adapter exposes only its consumer contract. Auth must work without
	// access to the concrete store, provider vault, library or player methods.
	s, code, err := New(t.Context(), Options{
		Users: struct{ Users }{store}, Sessions: struct{ Sessions }{store},
		SessionAdmin: struct{ SessionAdmin }{store}, Random: rand.Reader, Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	return s, code, &now
}

func TestClaimNeedsTheCurrentStartupCode(t *testing.T) {
	s, code, _ := authFixture(t)
	attempt := Attempt{Name: "parent", Password: "a long passphrase", IP: "claim-device"}
	for _, invalid := range []string{"", code + "-wrong"} {
		attempt.SetupCode = invalid
		if token, err := s.Login(t.Context(), attempt, true); token != "" || err != ErrRejected {
			t.Fatal("missing or wrong setup code did not give a generic refusal")
		}
	}
	attempt.SetupCode = code
	if _, err := s.Login(t.Context(), attempt, true); err != nil {
		t.Fatal("refusal used the valid setup code")
	}
}

func TestOnlyOneConcurrentClaimAndPasswordLogin(t *testing.T) {
	s, code, _ := authFixture(t)
	var mu sync.Mutex
	var tokens []string
	var wg sync.WaitGroup
	for _, name := range []string{"parent-one", "parent-two"} {
		wg.Go(func() {
			token, err := s.Login(t.Context(), Attempt{Name: name, Password: "a long passphrase", SetupCode: code, IP: name}, true)
			if err == nil {
				mu.Lock()
				tokens = append(tokens, token)
				mu.Unlock()
			}
		})
	}
	wg.Wait()
	if len(tokens) != 1 {
		t.Fatalf("successful claims = %d", len(tokens))
	}
	u, err := s.Identify(t.Context(), tokens[0])
	if err != nil || u.Role != "admin" {
		t.Fatal("claim did not create an admin")
	}
	if _, err := s.Login(t.Context(), Attempt{Name: "other", Password: "a long passphrase", SetupCode: code}, true); err == nil {
		t.Fatal("setup code reused")
	}
	for _, attempt := range []Attempt{{Name: u.Name, Password: "wrong"}, {Name: "unknown", Password: "wrong"}} {
		if _, err := s.Login(t.Context(), attempt, false); err != ErrRejected {
			t.Fatal("login failure leaked identity")
		}
	}
	token, err := s.Login(t.Context(), Attempt{Name: u.Name, Password: "a long passphrase", IP: "new-device"}, false)
	if err != nil || token == tokens[0] {
		t.Fatal("password login did not rotate token")
	}
	if _, err := s.store.FindSession(t.Context(), tenantdb.FindSessionParams{IDSha256: token, ExpiresAt: 0}); err == nil {
		t.Fatal("raw session token stored")
	}
}

func TestSessionsSlideExpireAndStayOwned(t *testing.T) {
	s, code, now := authFixture(t)
	token, err := s.Login(t.Context(), Attempt{Name: "parent", Password: "a long passphrase", SetupCode: code}, true)
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.Login(t.Context(), Attempt{Name: "parent", Password: "a long passphrase", IP: "second-browser"}, false)
	if err != nil {
		t.Fatal(err)
	}
	*now = now.Add(29 * 24 * time.Hour)
	if _, err := s.Identify(t.Context(), token); err != nil {
		t.Fatal("session did not slide")
	}
	user, err := s.Identify(t.Context(), second)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RevokeSession(t.Context(), user.ID+1, digest(token)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Identify(t.Context(), token); err != nil {
		t.Fatal("another user revoked the admin session")
	}
	if err := s.Logout(t.Context(), token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Identify(t.Context(), token); err == nil {
		t.Fatal("revoked session accepted")
	}
	*now = now.Add(31 * 24 * time.Hour)
	if _, err := s.Identify(t.Context(), second); err == nil {
		t.Fatal("expired session accepted")
	}
}

func TestThrottleBoundsAttemptsByIPAndName(t *testing.T) {
	now := time.Unix(1800000000, 0)
	l := limiter{entries: make(map[string]bucket)}
	for i := 0; i < 5; i++ {
		if !l.allow([]string{"ip:a", "name:parent"}, now) {
			t.Fatal("early lockout")
		}
	}
	if l.allow([]string{"ip:a", "name:new"}, now) || l.allow([]string{"ip:new", "name:parent"}, now) {
		t.Fatal("lockout bypassed by changing one identifier")
	}
	if !l.allow([]string{"ip:a", "name:parent"}, now.Add(time.Minute)) {
		t.Fatal("lockout never expires")
	}
	for i := 0; i < 4; i++ {
		_ = l.allow([]string{"ip:a", "name:parent"}, now.Add(time.Minute))
	}
	if l.allow([]string{"ip:a", "name:parent"}, now.Add(2*time.Minute)) {
		t.Fatal("repeat lockout did not back off")
	}
}

func TestMemberCredentialsAndOldMemberSessionsCannotEnterAdminDashboard(t *testing.T) {
	hash, err := hashPassword(rand.Reader, "another passphrase")
	if err != nil {
		t.Fatal(err)
	}
	var legacy *storage.Store
	s, _, now := authFixture(t, func(store *storage.Store) {
		legacy = store
		if _, err := store.AddMember(t.Context(), tenantdb.AddMemberParams{Name: "member", PasswordHash: hash}); err != nil {
			t.Fatal(err)
		}
	})
	if _, err := s.Login(t.Context(), Attempt{Name: "member", Password: "another passphrase"}, false); err != ErrRejected {
		t.Fatal("member credentials accepted for admin login")
	}
	row, err := s.store.UserByName(t.Context(), "member")
	if err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("a", 64)
	if len(token) != 64 {
		t.Fatal("invalid test token length")
	}
	if err := legacy.CreateSession(t.Context(), tenantdb.CreateSessionParams{IDSha256: digest(token), UserID: row.ID, CreatedAt: now.Unix(), ExpiresAt: now.Add(sessionLife).Unix()}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Identify(t.Context(), token); err != ErrRejected {
		t.Fatal("old member session gained dashboard access")
	}
	if claim, err := s.NeedsClaim(t.Context()); err != nil || !claim {
		t.Fatal("legacy member rows blocked administrator setup")
	}
}

func TestAdminCredentialsAndSessionsSurviveRestart(t *testing.T) {
	s, code, now := authFixture(t)
	token, err := s.Login(t.Context(), Attempt{Name: "owner", Password: "an admin passphrase", SetupCode: code}, true)
	if err != nil {
		t.Fatal(err)
	}
	restarted, newCode, err := New(t.Context(), Options{Users: s.store.Users, Sessions: s.store.Sessions, SessionAdmin: s.store.SessionAdmin, Random: rand.Reader, Now: func() time.Time { return *now }})
	if err != nil || newCode != "" {
		t.Fatal("existing administrator was offered a new claim")
	}
	if _, err := restarted.Identify(t.Context(), token); err != nil {
		t.Fatal("existing admin session was lost")
	}
	if _, err := restarted.Login(t.Context(), Attempt{Name: "owner", Password: "an admin passphrase"}, false); err != nil {
		t.Fatal("existing admin password was lost")
	}
}
