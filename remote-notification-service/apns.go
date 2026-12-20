package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"

	sacred "github.com/teranos/sacred-error"
)

const (
	apnsProduction  = "https://api.push.apple.com"
	apnsDevelopment = "https://api.sandbox.push.apple.com"
)

// 「[Opus 5.5] Apple takes a provider token for an hour, and refuses one renewed more often than every twenty minutes.」
const tokenLives = 40 * time.Minute

// 「[Opus 5.5] The most Apple takes as what one thing said to a Live Activity carries, in bytes.」
const atMost = 4096

const (
	eventStart = "start"
	// 「[Opus 5.5] answer is no push: the caller asks what was pressed on its activity.」
	eventAnswer = "answer"
	eventUpdate = "update"
	eventEnd    = "end"
	// 「[Opus 5.5] trust is no push: the caller vouches for the key a phone attested last.」
	eventTrust = "trust"
)

type appleKey struct {
	P8     []byte
	KeyID  string
	TeamID string
}

type apns struct {
	bundleID string
	at       string
	client   *http.Client
	now      func() time.Time

	key    appleKey
	signer *ecdsa.PrivateKey

	mu     sync.Mutex
	signed string
	since  time.Time
}

func newAPNs(bundleID, at string, key appleKey, now func() time.Time) (*apns, error) {
	block, _ := pem.Decode(key.P8)
	if block == nil {
		return nil, sacred.New("the APNs key is no PEM, as Apple's .p8 is")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, sacred.Wrapf(err, "the APNs key did not parse")
	}
	signer, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, sacred.Newf("the APNs key is a %T, and Apple signs with an ECDSA key", parsed)
	}
	return &apns{bundleID: bundleID, at: at, client: &http.Client{Timeout: 3 * time.Second}, now: now, key: key, signer: signer}, nil
}

func b64(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

func (a *apns) providerToken() (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	if a.signed != "" && now.Sub(a.since) < tokenLives {
		return a.signed, nil
	}
	header, _ := json.Marshal(map[string]string{"alg": "ES256", "kid": a.key.KeyID})
	claims, _ := json.Marshal(map[string]any{"iss": a.key.TeamID, "iat": now.Unix()})
	unsigned := b64(header) + "." + b64(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, a.signer, digest[:])
	if err != nil {
		return "", sacred.Wrapf(err, "the provider token was not signed")
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	a.signed, a.since = unsigned+"."+b64(sig), now
	return a.signed, nil
}

// 「[Opus 5.5] refused is Apple's own answer to what it did not take. Gone is the token no longer being one.」
type refused struct {
	Status int    `json:"status"`
	Reason string `json:"reason"`
	Gone   bool   `json:"gone"`
}

func (r *refused) Error() string {
	return "Apple refused it: " + strconv.Itoa(r.Status) + " " + r.Reason
}

// 「[Opus 5.5] told is one thing said to one Live Activity, in Apple's own fields.」
type told struct {
	Token      string
	Event      string
	Type       string
	Attributes json.RawMessage
	State      json.RawMessage
	Title      string
	Body       string
	Stale      int64
	Dismissal  int64
	Priority   int
}

func (t told) body(at int64) ([]byte, error) {
	aps := map[string]any{"timestamp": at, "event": t.Event, "content-state": t.State}
	if t.Event == eventStart {
		aps["attributes-type"], aps["attributes"] = t.Type, t.Attributes
		// 「[Opus 5.5] iOS 18 hands the app the started activity's own token only when asked for it.」
		aps["input-push-token"] = 1
	}
	if t.Event != eventEnd && t.Title != "" {
		aps["alert"] = map[string]string{"title": t.Title, "body": t.Body}
	}
	if t.Stale != 0 {
		aps["stale-date"] = t.Stale
	}
	if t.Event == eventEnd && t.Dismissal != 0 {
		aps["dismissal-date"] = t.Dismissal
	}
	return json.Marshal(map[string]any{"aps": aps})
}

func (a *apns) send(ctx context.Context, t told) (string, error) {
	body, err := t.body(a.now().Unix())
	if err != nil {
		return "", err
	}
	token, err := a.providerToken()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.at+"/3/device/"+t.Token, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("authorization", "bearer "+token)
	req.Header.Set("apns-push-type", "liveactivity")
	req.Header.Set("apns-topic", a.bundleID+".push-type.liveactivity")
	req.Header.Set("apns-priority", strconv.Itoa(t.Priority))
	req.Header.Set("apns-expiration", "0")
	req.Header.Set("content-type", "application/json")
	answer, err := a.client.Do(req)
	if err != nil {
		return "", sacred.Wrapf(err, "Apple at %s was not reached", a.at)
	}
	defer func() { _ = answer.Body.Close() }()
	said, _ := io.ReadAll(io.LimitReader(answer.Body, 4096))
	if answer.StatusCode == http.StatusOK {
		return answer.Header.Get("apns-id"), nil
	}
	var why struct {
		Reason string `json:"reason"`
	}
	_ = json.Unmarshal(said, &why)
	if why.Reason == "" {
		why.Reason = string(said)
	}
	// 「[Opus 5.5] Unregistered is the app off the phone. BadDeviceToken is not: the other host's token is refused so too.」
	return "", &refused{Status: answer.StatusCode, Reason: why.Reason, Gone: answer.StatusCode == http.StatusGone || why.Reason == "Unregistered"}
}
