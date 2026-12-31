package notify

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"
)

// Web Push: each browser that turns notifications on is a channel whose secret is its
// push subscription. Messages are encrypted for that browser (RFC 8291, aes128gcm of RFC
// 8188) and signed with the instance's VAPID key (RFC 8292), using the standard library only.

const (
	pushTTL        = 12 * 60 * 60 // seconds a push service keeps an undelivered alert
	pushRecordSize = 4096
	maxPushPayload = 3000 // well under the 4096-byte limit push services accept
	vapidLifetime  = 12 * time.Hour
	vapidInfo      = "kitandbard/default/webpush-vapid"
)

// PushKeys are a subscription's keys, base64url as the browser gives them.
type PushKeys struct {
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

// Pusher holds the VAPID key and the contact the push services see (RFC 8292 "sub"): the
// instance's own https address.
type Pusher struct {
	key     *ecdsa.PrivateKey
	public  []byte
	subject string
}

// NewPusher derives the VAPID key from the master key, so it needs no storage of its own:
// an encrypted backup keeps it with the master key, and a plain one (which leaves out the
// subscriptions too) gets a new one. subject must be an https address.
func NewPusher(masterKey []byte, subject string) (*Pusher, error) {
	u, err := url.Parse(subject)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(masterKey) < 32 {
		return nil, errors.New("web push needs the master key and an https instance address")
	}
	for counter := 0; counter < 16; counter++ {
		d, err := hkdf.Key(sha256.New, masterKey, nil, vapidInfo+"/"+strconv.Itoa(counter), 32)
		if err != nil {
			return nil, err
		}
		key, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d)
		clear(d)
		if err != nil {
			continue // out of range for P-256, about 2^-32 likely; try the next counter
		}
		public, err := key.PublicKey.Bytes()
		if err != nil {
			return nil, err
		}
		return &Pusher{key: key, public: public, subject: u.Scheme + "://" + u.Host}, nil
	}
	return nil, errors.New("cannot derive the web push key")
}

// PublicKey is the browser's applicationServerKey: the uncompressed point, base64url.
func (p *Pusher) PublicKey() string { return base64.RawURLEncoding.EncodeToString(p.public) }

// validPush checks a subscription: an https endpoint and keys of the right sizes, with
// p256dh a point on P-256.
func validPush(endpoint string, keys *PushKeys) error {
	u, err := url.Parse(endpoint)
	if err != nil || len(endpoint) > 2048 || u.Scheme != "https" || u.Hostname() == "" || u.Fragment != "" || u.User != nil || keys == nil {
		return ErrInvalid
	}
	if _, _, err := decodeKeys(*keys); err != nil {
		return ErrInvalid
	}
	return nil
}

func decodeKeys(keys PushKeys) (*ecdh.PublicKey, []byte, error) {
	point, err := base64.RawURLEncoding.DecodeString(trimPad(keys.P256DH))
	if err != nil {
		return nil, nil, err
	}
	public, err := ecdh.P256().NewPublicKey(point)
	if err != nil {
		return nil, nil, err
	}
	auth, err := base64.RawURLEncoding.DecodeString(trimPad(keys.Auth))
	if err != nil || len(auth) != 16 {
		return nil, nil, ErrInvalid
	}
	return public, auth, nil
}

func trimPad(s string) string { return string(bytes.TrimRight([]byte(s), "=")) }

// endpointID names a subscription without revealing its endpoint, which is a capability:
// the browser computes the same value to find its own channel.
func endpointID(endpoint string) string {
	sum := sha256.Sum256([]byte(endpoint))
	return hex.EncodeToString(sum[:16])
}

// pushRequest builds one encrypted, signed delivery.
func (p *Pusher) pushRequest(ctx context.Context, secret Secret, msg Message, now time.Time) (*http.Request, error) {
	if secret.Push == nil || validPush(secret.URL, secret.Push) != nil {
		return nil, ErrInvalid
	}
	ua, auth, err := decodeKeys(*secret.Push)
	if err != nil {
		return nil, ErrInvalid
	}
	payload, err := json.Marshal(map[string]string{"title": msg.Title, "body": clip(msg.Body, maxPushPayload-len(msg.Title)-200), "tag": msg.Key, "event": msg.Event})
	if err != nil {
		return nil, err
	}
	sender, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	body, err := encryptPush(payload, ua, auth, sender, salt)
	if err != nil {
		return nil, err
	}
	token, err := p.vapid(secret.URL, now)
	if err != nil {
		return nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, secret.URL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	h := request.Header
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Content-Encoding", "aes128gcm")
	h.Set("TTL", strconv.Itoa(pushTTL))
	h.Set("Urgency", "normal")
	if msg.Priority >= 4 {
		h.Set("Urgency", "high")
	}
	// A newer alert with the same key replaces one the phone has not received yet.
	topic := sha256.Sum256([]byte(msg.Key))
	h.Set("Topic", hex.EncodeToString(topic[:16]))
	h.Set("Authorization", "vapid t="+token+", k="+p.PublicKey())
	h.Set("User-Agent", UserAgent)
	return request, nil
}

// clip shortens s to at most n bytes without splitting a character.
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// encryptPush is RFC 8291 §3.4 with one aes128gcm record (RFC 8188 §2).
func encryptPush(plain []byte, ua *ecdh.PublicKey, auth []byte, sender *ecdh.PrivateKey, salt []byte) ([]byte, error) {
	shared, err := sender.ECDH(ua)
	if err != nil {
		return nil, err
	}
	asPublic, uaPublic := sender.PublicKey().Bytes(), ua.Bytes()
	info := append(append([]byte("WebPush: info\x00"), uaPublic...), asPublic...)
	ikm, err := hkdf.Key(sha256.New, shared, auth, string(info), 32)
	if err != nil {
		return nil, err
	}
	prk, err := hkdf.Extract(sha256.New, ikm, salt)
	if err != nil {
		return nil, err
	}
	cek, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	nonce, err := hkdf.Expand(sha256.New, prk, "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	header := make([]byte, 0, 21+len(asPublic))
	header = append(header, salt...)
	header = binary.BigEndian.AppendUint32(header, pushRecordSize)
	header = append(header, byte(len(asPublic)))
	header = append(header, asPublic...)
	record := append(append([]byte{}, plain...), 0x02) // last-record delimiter, no padding
	return gcm.Seal(header, nonce, record, nil), nil
}

// vapid is the RFC 8292 token: an ES256 JWT for the push service's origin.
func (p *Pusher) vapid(endpoint string, now time.Time) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"typ":"JWT","alg":"ES256"}`))
	claims, err := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": now.Add(vapidLifetime).Unix(), "sub": p.subject})
	if err != nil {
		return "", err
	}
	signing := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, p.key, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return signing + "." + base64.RawURLEncoding.EncodeToString(signature), nil
}
