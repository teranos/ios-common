package main

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"slices"
	"strings"
	"time"

	sacred "github.com/teranos/sacred-error"
)

// 「[Opus 5.5] A caller is known by the key it signs with, as dq signs every request it makes (teranos/dq, source/dq/sign.d,」
// 「[Opus 5.5] checked the way QNTX checks it in server/auth/signed.go): Authorization: Signed <JWT>, EdDSA, its issuer the」
// 「[Opus 5.5] signer's did:key, its audience this service's origin, and its jti spent once.」
const signedScheme = "Signed "

// 「[Opus 5.5] dq's signatures last a minute; one that says it lasts longer than this is refused.」
const signedMaxLife = 5 * time.Minute

type signedClaims struct {
	Issuer   string   `json:"iss"`
	Subject  string   `json:"sub"`
	Audience []string `json:"aud"`
	Expires  int64    `json:"exp"`
	ID       string   `json:"jti"`
}

// 「[Opus 5.5] signer is the did:key that signed authorization for origin, or why the request is no caller's.」
func (s *service) signer(ctx context.Context, authorization, origin string) (string, error) {
	signed, ok := strings.CutPrefix(authorization, signedScheme)
	if !ok || strings.TrimSpace(signed) == "" {
		return "", sacred.New("a caller is known by the signature dq puts on its request, and this has none")
	}
	parts := strings.Split(strings.TrimSpace(signed), ".")
	if len(parts) != 3 {
		return "", sacred.New("the signature is no JWT of three parts")
	}
	header, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return "", sacred.Wrapf(err, "the signature's header does not decode")
	}
	var alg struct {
		Alg string `json:"alg"`
	}
	if json.Unmarshal(header, &alg) != nil || alg.Alg != "EdDSA" {
		return "", sacred.Newf("the signature is %q, and only EdDSA is taken", alg.Alg)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return "", sacred.Wrapf(err, "the signature's claims do not decode")
	}
	var claims signedClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return "", sacred.Wrapf(err, "the signature's claims do not read")
	}
	key, err := keyOfDID(claims.Issuer)
	if err != nil {
		return "", err
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !ed25519.Verify(key, []byte(parts[0]+"."+parts[1]), sig) {
		return "", sacred.Newf("the signature does not verify as %s's", claims.Issuer)
	}
	now := s.now()
	switch {
	case !slices.Contains(s.callers, claims.Issuer):
		return "", sacred.Newf("%s signed it, and is not one of this service's callers", claims.Issuer)
	case claims.Subject != claims.Issuer:
		return "", sacred.Newf("%s signed for %s, and a caller signs for itself", claims.Issuer, claims.Subject)
	case !slices.Contains(claims.Audience, origin):
		return "", sacred.Newf("the signature is for %v, and this is %s", claims.Audience, origin)
	case claims.Expires <= now.Unix():
		return "", sacred.Newf("the signature ran out at %s", time.Unix(claims.Expires, 0).UTC().Format(time.RFC3339))
	case time.Unix(claims.Expires, 0).After(now.Add(signedMaxLife)):
		return "", sacred.Newf("the signature lasts until %s, past the %s one may", time.Unix(claims.Expires, 0).UTC().Format(time.RFC3339), signedMaxLife)
	}
	if id, err := hex.DecodeString(claims.ID); err != nil || len(id) != 16 {
		return "", sacred.Newf("the signature's jti %q is not 16 random bytes in hex", claims.ID)
	}
	fresh, err := s.store.spend(ctx, "jti:"+claims.ID, claims.Expires)
	switch {
	case err != nil:
		return "", sacred.Wrapf(err, "the signature's jti was not kept")
	case !fresh:
		return "", sacred.Newf("the signature %s was presented already", claims.ID)
	}
	return claims.Issuer, nil
}

// 「[Opus 5.5] keyOfDID is the Ed25519 key a did:key names: base58btc after z, of 0xed 0x01 and the 32 bytes of the key.」
func keyOfDID(did string) (ed25519.PublicKey, error) {
	encoded, ok := strings.CutPrefix(did, "did:key:z")
	if !ok {
		return nil, sacred.Newf("the signature's issuer %q is no did:key", did)
	}
	const b58 = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	n := new(big.Int)
	for _, c := range encoded {
		i := strings.IndexRune(b58, c)
		if i < 0 {
			return nil, sacred.Newf("the signature's issuer %q is not base58", did)
		}
		n.Mul(n, big.NewInt(58)).Add(n, big.NewInt(int64(i)))
	}
	raw := n.Bytes()
	if len(raw) != 34 || raw[0] != 0xed || raw[1] != 0x01 {
		return nil, sacred.Newf("the signature's issuer %q names no Ed25519 key", did)
	}
	return ed25519.PublicKey(raw[2:]), nil
}
