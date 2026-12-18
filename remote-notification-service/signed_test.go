package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"strings"
	"testing"
	"time"
)

// 「[Opus 5.5] didOf writes a did:key as dq's didOf does.」
func didOf(key ed25519.PublicKey) string {
	const b58 = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	n := new(big.Int).SetBytes(append([]byte{0xed, 0x01}, key...))
	var out []byte
	for n.Sign() > 0 {
		m := new(big.Int)
		n.DivMod(n, big.NewInt(58), m)
		out = append([]byte{b58[m.Int64()]}, out...)
	}
	return "did:key:z" + string(out)
}

// 「[Opus 5.5] signedBy writes the Authorization dq writes for one request.」
func signedBy(key ed25519.PrivateKey, did, origin string, exp int64, jti string) string {
	claims, _ := json.Marshal(signedClaims{Issuer: did, Subject: did, Audience: []string{origin}, Expires: exp, ID: jti})
	over := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"EdDSA","typ":"JWT"}`)) + "." + base64.RawURLEncoding.EncodeToString(claims)
	return signedScheme + over + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(over)))
}

func TestACallerIsKnownByWhatDqSigns(t *testing.T) {
	public, private, _ := ed25519.GenerateKey(nil)
	did := didOf(public)
	if got, err := keyOfDID(did); err != nil || !got.Equal(public) {
		t.Fatalf("%s read back as %x, %v", did, got, err)
	}
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	s.callers = []string{did}
	ctx := context.Background()
	const origin = "https://service.example"
	exp := clock.t.Unix() + 60
	jti := hex.EncodeToString(make([]byte, 16))

	if who, err := s.signer(ctx, signedBy(private, did, origin, exp, jti), origin); err != nil || who != did {
		t.Fatalf("a caller's own signature: %q, %v", who, err)
	}
	if _, err := s.signer(ctx, signedBy(private, did, origin, exp, jti), origin); err == nil || !strings.Contains(err.Error(), "presented already") {
		t.Fatalf("the same jti again: %v", err)
	}
	other := strings.Replace(jti, "00", "01", 1)
	if _, err := s.signer(ctx, signedBy(private, did, "https://elsewhere", exp, other), origin); err == nil || !strings.Contains(err.Error(), "is for") {
		t.Fatalf("for another audience: %v", err)
	}
	if _, err := s.signer(ctx, signedBy(private, did, origin, clock.t.Unix()-1, other), origin); err == nil || !strings.Contains(err.Error(), "ran out") {
		t.Fatalf("past its time: %v", err)
	}
	stranger, strangerKey, _ := ed25519.GenerateKey(nil)
	if _, err := s.signer(ctx, signedBy(strangerKey, didOf(stranger), origin, exp, other), origin); err == nil || !strings.Contains(err.Error(), "not one of") {
		t.Fatalf("a key that is no caller's: %v", err)
	}
	if _, err := s.signer(ctx, signedBy(strangerKey, did, origin, exp, other), origin); err == nil || !strings.Contains(err.Error(), "does not verify") {
		t.Fatalf("signed by another key than its issuer's: %v", err)
	}
	if _, err := s.signer(ctx, "", origin); err == nil {
		t.Fatal("no signature let in")
	}
}
