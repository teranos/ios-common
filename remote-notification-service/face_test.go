package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"slices"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
)

// 「[Opus 5.6] aFace is a key as the phone holds one behind the person's face, and what it registers of it.」
func aFace(t *testing.T) (*ecdsa.PrivateKey, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	face, err := key.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return key, face
}

func signedByFace(t *testing.T, key *ecdsa.PrivateKey, start string) []byte {
	t.Helper()
	sum := sha256.Sum256([]byte(start))
	signature, err := ecdsa.SignASN1(rand.Reader, key, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signature
}

func holdingThePhonesKey(s *service) context.Context {
	return context.WithValue(context.Background(), phoneKey{}, "Bearer "+PhoneSecret(s.phones, "phone"))
}

// "so an approval is its own thing, and should be an rns thing, and should require face id"
func TestAnApproveIsTakenOnlyWithTheFace(t *testing.T) {
	s, _, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.phones = "master"
	ctx, phone := holdingThePhonesKey(s), phoneCalls{s}
	key, face := aFace(t)
	another, _ := aFace(t)
	const start = "approval:did:key:z6Mk/garden#01"
	press := func(signature []byte) error {
		_, err := phone.Press(ctx, &rnsv1.PressRequest{Phone: "phone", Start: start, Answer: rnsv1.Approval_APPROVAL_APPROVED, Signature: signature})
		return err
	}
	if _, err := phone.RegisterPhone(ctx, &rnsv1.RegisterPhoneRequest{Phone: "phone", Token: "token"}); err != nil {
		t.Fatal(err)
	}
	refusedWith(t, press(signedByFace(t, key, start)), connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE)
	if _, err := phone.RegisterPhone(ctx, &rnsv1.RegisterPhoneRequest{Phone: "phone", Token: "token", Face: face}); err != nil {
		t.Fatal(err)
	}
	for why, signature := range map[string][]byte{
		"none": nil, "another face's": signedByFace(t, another, start), "of another start": signedByFace(t, key, start+"2"), "no signature at all": []byte("yes"),
	} {
		t.Run(why, func(t *testing.T) {
			refusedWith(t, press(signature), connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE)
		})
	}
	// 「[Opus 5.6] With the face it gets as far as the approval, and none is going here.」
	refusedWith(t, press(signedByFace(t, key, start)), connect.CodeNotFound, rnsv1.Reason_REASON_NOT_GOING)
	// 「[Opus 5.6] A deny needs no face.」
	_, err := phone.Press(ctx, &rnsv1.PressRequest{Phone: "phone", Start: start, Answer: rnsv1.Approval_APPROVAL_DENIED})
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NOT_GOING)
}

// 「[Opus 5.6] An island that says no face, as every one before this did, says a new token and leaves the face as it is.」
func TestATokenSaidWithoutAFaceLeavesTheFace(t *testing.T) {
	s, k, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.phones = "master"
	ctx, phone := holdingThePhonesKey(s), phoneCalls{s}
	_, face := aFace(t)
	for _, said := range []*rnsv1.RegisterPhoneRequest{
		{Phone: "phone", Token: "token", Face: face}, {Phone: "phone", Token: "newer"},
	} {
		if _, err := phone.RegisterPhone(ctx, said); err != nil {
			t.Fatal(err)
		}
	}
	if kept := k[phoneID("phone")]; kept.Token != "newer" || !slices.Equal(kept.Face, face) {
		t.Fatalf("kept %+v", kept)
	}
	if said := s.hear(context.Background(), heard{Phone: "phone", Token: "newest"}); said.Status != 200 {
		t.Fatalf("heard %+v", said)
	}
	if kept := k[phoneID("phone")]; kept.Token != "newest" || !slices.Equal(kept.Face, face) {
		t.Fatalf("kept %+v", kept)
	}
}

func TestAFaceThatIsNoKeyIsNotKept(t *testing.T) {
	s, k, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.phones = "master"
	_, err := phoneCalls{s}.RegisterPhone(holdingThePhonesKey(s), &rnsv1.RegisterPhoneRequest{Phone: "phone", Token: "token", Face: []byte("face")})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	if kept, was := k[phoneID("phone")]; was {
		t.Fatalf("kept %+v", kept)
	}
}
