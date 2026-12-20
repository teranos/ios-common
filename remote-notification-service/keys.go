package main

// "make it so the system cannot lie"
//
// 「[Opus 5.5] How a phone's key comes to speak for it: the phone asks a challenge, App Attest attests its key over it,」
// 「[Opus 5.5] and the key waits until a caller vouches for it. From then on the door takes from that phone only what」
// 「[Opus 5.5] the key signed, each signature at a count above the last.」

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"net/http"

	sacred "github.com/teranos/sacred-error"
)

// 「[Opus 5.5] attestSaid is what a phone says of the key App Attest made for it, each part in base64.」
type attestSaid struct {
	Key         string `json:"key"`
	Attestation string `json:"attestation"`
	Challenge   string `json:"challenge"`
}

// 「[Opus 5.5] attestHeader carries App Attest's assertion over the body, in base64. Function URLs give headers lower case.」
const attestHeader = "x-app-attest"

func pendingID(phone string) string    { return "pending:" + phone }
func keyID(phone string) string        { return "key:" + phone }
func challengeID(c []byte) string      { return "challenge:" + hex.EncodeToString(c) }
func challengeSpentID(c []byte) string { return "challenge-spent:" + hex.EncodeToString(c) }

// 「[Opus 5.5] challenge gives a phone something only now to attest its key over: it is taken once, within Attesting.」
func (s *service) challenge(ctx context.Context) answer {
	c := make([]byte, 32)
	if _, err := rand.Read(c); err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "no challenge was made: " + err.Error(), cause: err}
	}
	if _, err := s.store.spend(ctx, challengeID(c), s.now().Add(s.rules.Attesting).Unix()); err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "the challenge was not kept: " + err.Error(), cause: err}
	}
	return answer{Status: http.StatusOK, Challenge: base64.StdEncoding.EncodeToString(c)}
}

// 「[Opus 5.5] attest keeps the key App Attest attested for a phone, waiting for a caller to vouch for it.」
func (s *service) attest(ctx context.Context, phone string, said attestSaid) answer {
	if phone == "" {
		return refuse(http.StatusBadRequest, "a phone says which it is, and this does not")
	}
	key, err1 := base64.StdEncoding.DecodeString(said.Key)
	object, err2 := base64.StdEncoding.DecodeString(said.Attestation)
	c, err3 := base64.StdEncoding.DecodeString(said.Challenge)
	if err := firstErr(err1, err2, err3); err != nil {
		no := refuse(http.StatusBadRequest, "the key, its attestation and the challenge are each base64, and one is not: %v", err)
		no.cause = err
		return no
	}
	now := s.now()
	given, err := s.store.get(ctx, challengeID(c))
	if err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "the challenge was not read: " + err.Error(), cause: err}
	}
	if given == nil || given.Expires <= now.Unix() {
		return refuse(http.StatusForbidden, "the challenge is none this door gave, or its %s are over", s.rules.Attesting)
	}
	first, err := s.store.spend(ctx, challengeSpentID(c), given.Expires)
	if err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "the challenge was not spent: " + err.Error(), cause: err}
	}
	if !first {
		return refuse(http.StatusForbidden, "the challenge was attested over already")
	}
	public, err := s.attests.attested(key, object, c)
	if err != nil {
		no := refuse(http.StatusForbidden, "%v", err)
		no.cause = err
		return no
	}
	if err := s.store.put(ctx, &activity{ID: pendingID(phone), Ended: true, Key: public, KeyID: key, Started: now.Unix(),
		Expires: now.Add(s.rules.Attesting).Unix()}); err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "the attested key was not kept: " + err.Error(), cause: err}
	}
	return answer{Status: http.StatusAccepted, Key: hex.EncodeToString(key)}
}

// 「[Opus 5.5] trust makes the key attested last for a phone the one it speaks by, as a caller vouches. The key it」
// 「[Opus 5.5] stood by before speaks for it no more.」
func (s *service) trust(ctx context.Context, phone string) answer {
	if phone == "" {
		return refuse(http.StatusBadRequest, "a key is vouched for on a phone, and this names none")
	}
	now := s.now()
	waiting, err := s.store.get(ctx, pendingID(phone))
	if err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "the key waiting was not read: " + err.Error(), cause: err}
	}
	if waiting == nil || waiting.Expires <= now.Unix() {
		return refuse(http.StatusNotFound, "%s attested no key in the last %s: the app attests one as it starts", phone, s.rules.Attesting)
	}
	if err := s.store.put(ctx, &activity{ID: keyID(phone), Ended: true, Key: waiting.Key, KeyID: waiting.KeyID, Started: now.Unix(),
		Expires: now.Add(s.rules.PhoneKept).Unix()}); err != nil {
		return answer{Status: http.StatusInternalServerError, Why: "the key was not kept as the phone's: " + err.Error(), cause: err}
	}
	return answer{Status: http.StatusOK, Key: hex.EncodeToString(waiting.KeyID)}
}

// 「[Opus 5.5] signedBy takes what a phone said only where its key signed exactly that, at a count above the last.」
func (s *service) signedBy(ctx context.Context, phone string, said []byte, signature string) *answer {
	if phone == "" {
		no := refuse(http.StatusBadRequest, "a phone says which it is, and this does not")
		return &no
	}
	if signature == "" {
		no := refuse(http.StatusForbidden, "a phone speaks here by the key App Attest made for it, and this carries no signature of it")
		return &no
	}
	object, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		no := refuse(http.StatusForbidden, "the signature is no base64: %v", err)
		no.cause = err
		return &no
	}
	var counted uint32
	if _, no := s.change(ctx, keyID(phone), func(k *activity) (*activity, *answer) {
		if k == nil {
			no := refuse(http.StatusForbidden, "%s has no key vouched for: activity trust vouches for the one it attested", phone)
			return nil, &no
		}
		count, err := s.attests.asserted(k.Key, said, object)
		if err != nil {
			no := refuse(http.StatusForbidden, "%v", err)
			no.cause = err
			return nil, &no
		}
		if count <= k.Counter {
			no := refuse(http.StatusForbidden, "the signature counts %d, and %s's key has signed at %d already", count, phone, k.Counter)
			return nil, &no
		}
		counted = count
		k.Counter, k.Expires = count, s.now().Add(s.rules.PhoneKept).Unix()
		return k, nil
	}); no != nil {
		return no
	}
	if counted == 0 {
		no := refuse(http.StatusForbidden, "%s's key signed nothing taken", phone)
		return &no
	}
	return nil
}

func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return sacred.WithStack(err)
		}
	}
	return nil
}
