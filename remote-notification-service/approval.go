package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
)

// "so an approval is its own thing, and should be an rns thing, and should require face id"
// "but a feed and a question in a feed does not."

// 「[Opus 5.6] byTheFace is why signature is not start signed by the face phone registered, nil where it is.」
func (s *service) byTheFace(ctx context.Context, phone, start string, signature []byte) *why {
	noFace := func(format string, args ...any) *why {
		return because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE, format, args...)
	}
	kept, err := s.store.current(ctx, phoneID(phone))
	switch {
	case err != nil:
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the face of %s was not read: %v", phone, err)
	case kept == nil || len(kept.Face) == 0:
		return noFace("%s has registered no face, and an approve is taken only with it", phone)
	case len(signature) == 0:
		return noFace("the approve of %s came without the face", start)
	}
	face, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), kept.Face)
	if err != nil {
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the face kept of %s is no key: %v", phone, err)
	}
	if sum := sha256.Sum256([]byte(start)); !ecdsa.VerifyASN1(face, sum[:], signature) {
		return noFace("the approve of %s is not signed by the face %s registered", start, phone)
	}
	return nil
}

func (s *service) pressOnApproval(ctx context.Context, said *rnsv1.PressRequest) *why {
	if said.GetAnswer() == rnsv1.Approval_APPROVAL_APPROVED {
		if no := s.byTheFace(ctx, said.GetPhone(), said.GetStart(), said.GetSignature()); no != nil {
			return no
		}
	}
	return because(connect.CodeNotFound, rnsv1.Reason_REASON_NOT_GOING, "%s is not an approval going on %s here", said.GetStart(), said.GetPhone())
}
