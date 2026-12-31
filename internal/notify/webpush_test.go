package notify

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func b64(t *testing.T, s string) []byte {
	t.Helper()
	out, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// RFC 8291 Appendix A: the published example must encrypt to the published bytes.
func TestPushEncryptionMatchesRFC8291Example(t *testing.T) {
	sender, err := ecdh.P256().NewPrivateKey(b64(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	ua, err := ecdh.P256().NewPublicKey(b64(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := encryptPush([]byte("When I grow up, I want to be a watermelon"), ua, b64(t, "BTBZMqHH6r4Tts7J_aSIgg"), sender, b64(t, "DGv6ra1nlYgDCS1FRnbzlw"))
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if base64.RawURLEncoding.EncodeToString(got) != want {
		t.Fatalf("got %s", base64.RawURLEncoding.EncodeToString(got))
	}
}

// browser is a test push subscriber: it decrypts what the server sends, as a browser would.
type browser struct {
	key  *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) browser {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return browser{key: key, auth: bytes.Repeat([]byte{7}, 16)}
}

func (b browser) keys() *PushKeys {
	return &PushKeys{P256DH: base64.RawURLEncoding.EncodeToString(b.key.PublicKey().Bytes()), Auth: base64.RawURLEncoding.EncodeToString(b.auth)}
}

func (b browser) decrypt(t *testing.T, body []byte) map[string]string {
	t.Helper()
	salt, rs, idlen := body[:16], binary.BigEndian.Uint32(body[16:20]), int(body[20])
	if rs != pushRecordSize || idlen != 65 {
		t.Fatalf("header rs=%d idlen=%d", rs, idlen)
	}
	sender, err := ecdh.P256().NewPublicKey(body[21 : 21+idlen])
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.key.ECDH(sender)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), b.key.PublicKey().Bytes()...), sender.Bytes()...)
	ikm, _ := hkdf.Key(sha256.New, shared, b.auth, string(info), 32)
	cek, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: aes128gcm\x00", 16)
	nonce, _ := hkdf.Key(sha256.New, ikm, salt, "Content-Encoding: nonce\x00", 12)
	block, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(block)
	plain, err := gcm.Open(nil, nonce, body[21+idlen:], nil)
	if err != nil || plain[len(plain)-1] != 0x02 {
		t.Fatalf("cannot open push body: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(plain[:len(plain)-1], &out); err != nil {
		t.Fatal(err)
	}
	return out
}

type pushService struct {
	mu       sync.Mutex
	codes    []int
	requests []*http.Request
	bodies   [][]byte
}

func (p *pushService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.requests, p.bodies = append(p.requests, r), append(p.bodies, body)
	code := http.StatusCreated
	if len(p.codes) > 0 {
		code, p.codes = p.codes[0], p.codes[1:]
	}
	w.WriteHeader(code)
}

func newPushService(t *testing.T, server *httptest.Server) (*Service, *memoryRepo, *Pusher) {
	t.Helper()
	pusher, err := NewPusher(bytes.Repeat([]byte{1}, 32), "https://kitandbard.example.test/settings")
	if err != nil {
		t.Fatal(err)
	}
	s, repo := newService(t, server.Client(), &clock{now: at(12, 0)})
	s.opts.Pusher = pusher
	return s, repo, pusher
}

func TestPushIsEncryptedForTheBrowserAndSignedWithVAPID(t *testing.T) {
	service := &pushService{}
	server := httptest.NewTLSServer(service)
	defer server.Close()
	s, _, pusher := newPushService(t, server)
	b := newBrowser(t)
	created, err := s.Create(t.Context(), Input{Kind: KindWebPush, Name: "Phone", Enabled: true, Events: []string{EventBatteryLevel},
		URL: server.URL + "/push/abc", Keys: b.keys()})
	if err != nil {
		t.Fatal(err)
	}
	if created.Host == "" || created.EndpointID != endpointID(server.URL+"/push/abc") || created.HasToken {
		t.Fatalf("public channel: %+v", created)
	}
	msg := Message{Event: EventBatteryLevel, Key: "battery_level:p1", Title: "Battery low", Body: "Mini is at 10%.", Priority: 4}
	s.dispatch(t.Context(), msg)
	s.deliveries.Wait()
	if len(service.requests) != 1 {
		t.Fatalf("requests: %d", len(service.requests))
	}
	r := service.requests[0]
	if r.Header.Get("Content-Encoding") != "aes128gcm" || r.Header.Get("TTL") == "" || r.Header.Get("Urgency") != "high" || len(r.Header.Get("Topic")) != 32 {
		t.Fatalf("headers: %v", r.Header)
	}
	got := b.decrypt(t, service.bodies[0])
	if got["title"] != msg.Title || got["body"] != msg.Body || got["tag"] != msg.Key {
		t.Fatalf("payload: %v", got)
	}
	verifyVAPID(t, r.Header.Get("Authorization"), pusher, server.URL)
}

func verifyVAPID(t *testing.T, header string, pusher *Pusher, origin string) {
	t.Helper()
	token, key, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	if !ok || key != pusher.PublicKey() {
		t.Fatalf("authorization: %q", header)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("token: %q", token)
	}
	var claims struct {
		Aud string `json:"aud"`
		Exp int64  `json:"exp"`
		Sub string `json:"sub"`
	}
	if err := json.Unmarshal(b64(t, parts[1]), &claims); err != nil || claims.Aud != origin || claims.Sub != "https://kitandbard.example.test" ||
		claims.Exp != at(12, 0).Add(vapidLifetime).Unix() {
		t.Fatalf("claims: %+v %v", claims, err)
	}
	x, y := elliptic.Unmarshal(elliptic.P256(), b64(t, key)) //nolint:staticcheck // test-only check of the raw point
	public := &ecdsa.PublicKey{Curve: elliptic.P256(), X: x, Y: y}
	signature, digest := b64(t, parts[2]), sha256.Sum256([]byte(parts[0]+"."+parts[1]))
	if len(signature) != 64 || !ecdsa.Verify(public, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		t.Fatal("VAPID signature does not verify")
	}
}

func TestEndedSubscriptionIsRemovedAndRenewalReusesTheChannel(t *testing.T) {
	service := &pushService{codes: []int{http.StatusGone}}
	server := httptest.NewTLSServer(service)
	defer server.Close()
	s, repo, _ := newPushService(t, server)
	in := Input{Kind: KindWebPush, Name: "Phone", Enabled: true, Events: []string{EventSystem}, URL: server.URL + "/push/x", Keys: newBrowser(t).keys()}
	first, err := s.Create(t.Context(), in)
	if err != nil {
		t.Fatal(err)
	}
	in.Keys = newBrowser(t).keys()
	again, err := s.Create(t.Context(), in)
	if err != nil || again.ID != first.ID || again.Revision != first.Revision+1 {
		t.Fatalf("renewal: %+v %v", again, err)
	}
	s.dispatch(t.Context(), Message{Event: EventSystem, Key: EventSystem, Title: "t", Body: "b", Priority: 3})
	s.deliveries.Wait()
	if rows, _ := repo.NotifyChannels(t.Context()); len(rows) != 0 {
		t.Fatalf("ended subscription kept: %+v", rows)
	}
}

func TestPushSubscriptionsAreChecked(t *testing.T) {
	s, _ := newService(t, &http.Client{}, &clock{now: at(12, 0)})
	good := newBrowser(t).keys()
	for name, in := range map[string]Input{
		"plain http":   {URL: "http://push.example.test/x", Keys: good},
		"no keys":      {URL: "https://push.example.test/x"},
		"short auth":   {URL: "https://push.example.test/x", Keys: &PushKeys{P256DH: good.P256DH, Auth: "AAAA"}},
		"not a point":  {URL: "https://push.example.test/x", Keys: &PushKeys{P256DH: base64.RawURLEncoding.EncodeToString(make([]byte, 65)), Auth: good.Auth}},
		"with a token": {URL: "https://push.example.test/x", Keys: good, Token: "t"},
	} {
		in.Kind, in.Name, in.Enabled = KindWebPush, "Phone", true
		if _, err := s.Create(t.Context(), in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := s.Create(t.Context(), Input{Kind: KindNtfy, Name: "n", URL: "https://ntfy.example.test/t", Keys: good}); err == nil {
		t.Error("keys accepted on an ntfy channel")
	}
}

func TestPushWithoutHTTPSIsNotAttempted(t *testing.T) {
	service := &pushService{}
	server := httptest.NewTLSServer(service)
	defer server.Close()
	s, _, _ := newPushService(t, server)
	created, err := s.Create(t.Context(), Input{Kind: KindWebPush, Name: "Phone", Enabled: true, URL: server.URL + "/p", Keys: newBrowser(t).keys()})
	if err != nil {
		t.Fatal(err)
	}
	s.opts.Pusher = nil
	tested, err := s.Test(t.Context(), created.ID)
	if err != nil || tested.LastStatus != StatusInvalid || len(service.requests) != 0 {
		t.Fatalf("test without https: %+v %v (%d requests)", tested, err, len(service.requests))
	}
}

func TestVAPIDKeyIsDerivedFromTheMasterKey(t *testing.T) {
	a, _ := NewPusher(bytes.Repeat([]byte{1}, 32), "https://a.example.test")
	b, _ := NewPusher(bytes.Repeat([]byte{1}, 32), "https://b.example.test")
	c, _ := NewPusher(bytes.Repeat([]byte{2}, 32), "https://a.example.test")
	if a.PublicKey() != b.PublicKey() || a.PublicKey() == c.PublicKey() || len(b64(t, a.PublicKey())) != 65 {
		t.Fatal("VAPID key is not a stable function of the master key")
	}
	if _, err := NewPusher(bytes.Repeat([]byte{1}, 32), "http://a.example.test"); err == nil {
		t.Fatal("plain http subject accepted")
	}
	if clip("aé", 2) != "a" || clip("abc", 5) != "abc" {
		t.Fatal("clip splits characters")
	}
}
