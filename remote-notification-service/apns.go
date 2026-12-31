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
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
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
	eventStart  = "start"
	eventUpdate = "update"
	eventEnd    = "end"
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
		return nil, errors.New("the APNs key is no PEM, as Apple's .p8 is")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("the APNs key did not parse: %w", err)
	}
	signer, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("the APNs key is a %T, and Apple signs with an ECDSA key", parsed)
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
		return "", fmt.Errorf("the provider token was not signed: %w", err)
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
	// 「[Opus 5.6] Since is when the activity started, in unix seconds. 0 is one that starts now.」
	Since int64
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
		// 「[Opus 5.6] An alert opens the island for about 7 seconds: by when it was sent, the island knows it is open by one.」
		state := map[string]json.RawMessage{}
		if err := json.Unmarshal(t.State, &state); err != nil {
			return nil, err
		}
		if state == nil {
			return nil, errors.New("what it displays is null, and a content-state is an object")
		}
		state["alerted"] = json.RawMessage(strconv.FormatInt(at, 10))
		aps["content-state"] = state
	}
	if t.Event != eventEnd {
		// "for some reason the incoming one isnt placed on top or something like that."
		// 「[Opus 5.6] Apple shows the highest score, and of equal scores the one that started first. So the score is」
		// 「[Opus 5.6] when it started, and each update says it again: an older one does not come before a newer.」
		since := t.Since
		if since == 0 {
			since = at
		}
		aps["relevance-score"] = since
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
		// 「[Opus 5.5] The failure names the request's address, which holds the whole token: it is said with the token's first 8.」
		var at *url.Error
		if errors.As(err, &at) {
			err = fmt.Errorf("%s %s/3/device/%s…: %w", at.Op, a.at, firstOf(t.Token), at.Err)
		}
		sent(t, len(body), 0, "", err.Error())
		return "", fmt.Errorf("Apple at %s was not reached: %w", a.at, err)
	}
	defer func() { _ = answer.Body.Close() }()
	said, _ := io.ReadAll(io.LimitReader(answer.Body, 4096))
	sent(t, len(body), answer.StatusCode, answer.Header.Get("apns-id"), string(said))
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

// 「[Opus 5.5] firstOf is a token as the log names it: its first 8 characters.」
func firstOf(token string) string {
	if len(token) > 8 {
		return token[:8]
	}
	return token
}

// 「[Opus 5.5] sent puts every send to Apple, and Apple's answer, in the log: what reached the phone is never only」
// 「[Opus 5.5] the phone's to say. The token is named by its first 8 characters.」
func sent(t told, size, status int, id, said string) {
	line, _ := json.Marshal(map[string]any{"sent": t.Event, "token": firstOf(t.Token), "priority": t.Priority, "bytes": size, "dismissal": t.Dismissal, "apple": status, "apns_id": id, "said": said})
	log.Print(string(line))
}
