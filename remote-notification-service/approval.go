package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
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

type approvalCalls struct {
	rnsv1connect.UnimplementedApprovalServiceHandler
	s *service
}

const approvalKept = "approval:"

func approvalID(caller, name string) string { return approvalKept + caller + "/" + name }

// 「[Opus 5.6] An ask is held this long, counted from when it came: under the 18 seconds a call has (main.go, answering).」
const heldAtMost = 16 * time.Second

// "and the reverse for red, on red, we keep the tap, and the green becomes red, and a deny should leave faster than an approve."
// 「[Opus 5.6] The phone takes it off by itself. What it did not take off, the service ends once this is over.」
const leavesWithin = 5 * time.Second

// 「[Opus 5.6] neverUp is a that ended with the phone never having said it has it: the same asking may go out again. One its」
// 「[Opus 5.6] caller ended does not: Ending stays on it.」
func neverUp(a *activity) bool {
	return a == nil || (a.Ended && a.Token == "" && a.Answered == "" && a.Ending == 0)
}

func (c approvalCalls) Ask(ctx context.Context, said *rnsv1.ApprovalServiceAskRequest) (*rnsv1.ApprovalServiceAskResponse, error) {
	const surface = rnsv1connect.ApprovalServiceAskProcedure
	s := c.s
	caller, _ := ctx.Value(callerKey{}).(string)
	name, phone, question := said.GetApproval(), said.GetPhone(), said.GetQuestion()
	came := s.now()
	refuses := func(no *why) error {
		return refusal(no.code, origin.Make(not(surface, strconv.Quote(question)+" was not answered", no.reason, "%s", no.why)))
	}
	invalid := func(why string) error {
		return refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "%s", why))
	}
	longest := came.Add(time.Duration(s.rules.MaxHours) * time.Hour)
	ends := longest
	switch {
	case caller == "":
		return nil, refuses(because(connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked"))
	case name == "":
		return nil, invalid("an approval is named by the caller, and this names none")
	case phone == "":
		return nil, invalid("an approval is asked on a phone, and this names none")
	case strings.TrimSpace(question) == "":
		return nil, invalid("an approval asks a question, and this has none")
	case said.GetEnds() != nil:
		if ends = said.GetEnds().AsTime(); ends.After(longest) {
			return nil, refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "it ends at %s, and an approval stands %d hours at most", ends.UTC().Format(time.RFC3339), s.rules.MaxHours))
		}
	}
	if no := oneWord(said.GetWord()); no != nil {
		return nil, refuses(no)
	}
	state, err := json.Marshal(map[string]any{"a2ui": []any{}, "approval": map[string]string{"word": said.GetWord(), "question": question}})
	if err != nil {
		return nil, invalid("what it displays did not marshal: " + err.Error())
	}
	id := approvalID(caller, name)
	a, err := s.store.current(ctx, id)
	if err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the approval was not read: %v", err))
	}
	if neverUp(a) {
		if !ends.After(came) {
			return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s was to end at %s, and was not answered", name, ends.UTC().Format(time.RFC3339)))
		}
		if no := s.asksOnThePhone(ctx, &activity{ID: id, Caller: caller, Phone: phone, State: state, Ends: ends.Unix()}, said.GetWord(), question); no != nil {
			return nil, refuses(no)
		}
	}
	for {
		a, err := s.store.current(ctx, id)
		now := s.now()
		switch {
		case err != nil && ctx.Err() != nil:
			return &rnsv1.ApprovalServiceAskResponse{}, nil
		case err != nil:
			return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the approval was not read: %v", err))
		case a == nil:
			return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "%s was asked, and is not kept", name))
		// 「[Opus 5.6] An answer is to the question the person saw, so a name stands for that one question.」
		case a.Phone != phone || !bytes.Equal(a.State, state):
			return nil, refuses(because(connect.CodeAlreadyExists, rnsv1.Reason_REASON_NAME_TAKEN, "%s was asked already, with another word, another question or on another phone", name))
		case a.Answered != "":
			return &rnsv1.ApprovalServiceAskResponse{Answer: rnsv1.Approval(rnsv1.Approval_value[a.Answered]), At: timestamppb.New(time.Unix(a.Closes, 0).Add(-leavesWithin))}, nil
		case a.Ends <= now.Unix():
			return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s ended at %s, and was not answered", name, time.Unix(a.Ends, 0).UTC().Format(time.RFC3339)))
		case a.Ended:
			return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended, and was not answered", name))
		case a.Token == "" && !now.Before(time.Unix(a.Started, 0).Add(phoneSaysWithin)):
			was, err := s.store.over(context.WithoutCancel(ctx), id, a.Start, holding(""), nil)
			switch {
			case err != nil:
				return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "in %s the phone has not said it has it, and it was not kept as over: %v", phoneSaysWithin, err))
			case was:
				return nil, refuses(because(connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT, "Apple took it, and in %s the phone has not said it has it: asked again, it goes out again", phoneSaysWithin))
			}
			continue
		case !now.Before(came.Add(heldAtMost)):
			return &rnsv1.ApprovalServiceAskResponse{}, nil
		}
		if err := s.wait(ctx, looks); err != nil {
			return &rnsv1.ApprovalServiceAskResponse{}, nil
		}
	}
}

// 「[Opus 5.6] asksOnThePhone alerts the phone with asking. Where another call of the same asking came first, it stands.」
func (s *service) asksOnThePhone(ctx context.Context, asking *activity, word, question string) *why {
	registered, err := s.store.get(ctx, phoneID(asking.Phone))
	switch {
	case err != nil:
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the phone's token was not read: %v", err)
	case registered == nil || registered.Token == "":
		return because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_PHONE, "%s has given no token here", asking.Phone)
	case len(registered.Face) == 0:
		return because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE, "%s has registered no face, and an approve is taken only with it", asking.Phone)
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the asking was not named: %v", err)
	}
	asking.Start = hex.EncodeToString(nonce[:])
	attributes, err := json.Marshal(map[string]string{"waits": asking.ID, "kind": "approval", "title": "", "activity": asking.ID + "#" + asking.Start})
	if err != nil {
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "its attributes did not marshal: %v", err)
	}
	t := told{Token: registered.Token, Event: eventStart, Type: attributesType, Attributes: attributes, State: asking.State, Title: word, Body: question, Priority: 10}
	now := s.now()
	if body, err := t.body(now.Unix()); err != nil {
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "what Apple is to be told did not marshal: %v", err)
	} else if len(body) > atMost {
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)
	}
	going, err := s.store.active(ctx, asking.Phone, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix(), now.Add(-untold).Unix())
	if err != nil {
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the phone's activities were not counted: %v", err)
	}
	others := slices.DeleteFunc(going, func(a *activity) bool { return a.ID == asking.ID })
	makeRoom, room := oldestMessages(others, asking.Caller, len(others)-s.rules.MaxActive+1)
	if !room {
		return because(connect.CodeResourceExhausted, rnsv1.Reason_REASON_TOO_MANY, "the phone has %d other Live Activities going, and %d is the most", len(others), s.rules.MaxActive)
	}
	ended := ""
	for _, a := range makeRoom {
		if no := s.replaced(ctx, a.ID, a); no != nil {
			return because(no.code, no.reason, "%s%s", no.why, ended)
		}
		ended += ", and " + a.ID + " is ended to make room"
	}
	now = s.now()
	asking.Started, asking.Urgent, asking.Expires, asking.Asked = now.Unix(), []int64{now.Unix()}, now.Add(messageKept).Unix(), asking.ID
	began, err := s.store.asks(ctx, asking)
	switch {
	case err != nil:
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "it was not kept, and Apple was not told: %v%s", err, ended)
	case !began:
		return nil
	}
	t.Since = asking.Started
	if _, err := s.apple.send(ctx, t); err != nil {
		var no *refused
		if errors.As(err, &no) {
			if _, err := s.store.over(context.WithoutCancel(ctx), asking.ID, asking.Start, nil, nil); err != nil {
				ended += ", and it was not kept as over: " + err.Error()
			}
			return because(connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", err, ended)
		}
		up, unread := s.upAnyway(context.WithoutCancel(ctx), asking.ID, asking.Start)
		if unread != nil {
			ended += ", and whether the phone has it was not learned: " + unread.Error()
		}
		if !up {
			return because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%v%s", err, ended)
		}
	}
	if err := s.store.markSent(context.WithoutCancel(ctx), asking.ID, asking.Start); err != nil {
		return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "Apple took it, and it was not marked sent: %v", err)
	}
	return nil
}

func (c approvalCalls) End(ctx context.Context, said *rnsv1.ApprovalServiceEndRequest) (*rnsv1.ApprovalServiceEndResponse, error) {
	const surface = rnsv1connect.ApprovalServiceEndProcedure
	s := c.s
	caller, _ := ctx.Value(callerKey{}).(string)
	name := said.GetApproval()
	refuses := func(no *why) error {
		return refusal(no.code, origin.Make(not(surface, name+" was not ended", no.reason, "%s", no.why)))
	}
	switch {
	case caller == "":
		return nil, refuses(because(connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked"))
	case name == "":
		return nil, refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "an approval is named by the caller, and this names none"))
	}
	id := approvalID(caller, name)
	a, err := s.store.current(ctx, id)
	now := s.now()
	switch {
	case err != nil:
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the approval was not read: %v", err))
	case a == nil:
		return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED, "%s was never asked here", name))
	case a.Answered != "":
		return nil, refuses(because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED, "%s has its answer, and leaves by itself", name))
	case a.Ended:
		return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended", name))
	}
	// 「[Opus 5.6] From here no press is taken on it. One that came since it was read stands, and nothing is ended.」
	switch taken, err := s.store.ending(ctx, id, a.Start, now.Unix()); {
	case err != nil:
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the end was not kept, and Apple was not told: %v", err))
	case !taken:
		return nil, refuses(because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED, "%s was answered or ended as this came", name))
	}
	took, gone, off := now, false, false
	var no *why
	if a.Token == "" {
		no = s.replaced(ctx, id, a)
	} else {
		took, gone, no = s.offThePhone(ctx, id, a)
		off = !took.IsZero()
	}
	// 「[Opus 5.6] Apple took the end and only keeping it failed: it is off the phone, and no press on it is taken.」
	if no != nil && off {
		return nil, refuses(no)
	}
	if no != nil && !gone {
		if err := s.store.unending(context.WithoutCancel(ctx), id, a.Start); err != nil {
			return nil, refuses(because(no.code, no.reason, "%s, and no press is taken on it: %v", no.why, err))
		}
		return nil, refuses(no)
	}
	if gone {
		took = s.now()
	}
	return &rnsv1.ApprovalServiceEndResponse{At: timestamppb.New(took)}, nil
}

// 「[Opus 5.6] pressOnApproval keeps what was pressed as the answer: when the service ends it, or why it was not taken.」
func (s *service) pressOnApproval(ctx context.Context, said *rnsv1.PressRequest) (int64, *why) {
	named, phone, answered := said.GetStart(), said.GetPhone(), said.GetAnswer()
	at := strings.LastIndex(named, "#")
	switch {
	case answered != rnsv1.Approval_APPROVAL_APPROVED && answered != rnsv1.Approval_APPROVAL_DENIED:
		return 0, because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "an approval is approved or denied, and this is %s", answered)
	case at < 0 || at == len(named)-1 || !strings.HasPrefix(named, approvalKept):
		return 0, because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "%q is no approval the service named", named)
	}
	if answered == rnsv1.Approval_APPROVAL_APPROVED {
		if no := s.byTheFace(ctx, phone, named, said.GetSignature()); no != nil {
			return 0, no
		}
	}
	id, start := named[:at], named[at+1:]
	a, err := s.store.current(ctx, id)
	now := s.now()
	switch {
	case err != nil:
		return 0, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the approval was not read: %v", err)
	case a == nil || a.Phone != phone || a.Start != start:
		return 0, because(connect.CodeNotFound, rnsv1.Reason_REASON_NOT_GOING, "%s is not an approval going on %s here", named, phone)
	case a.Answered == answered.String():
		return a.Closes, nil
	case a.Answered != "":
		return 0, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED_ALREADY, "%s was answered already, the other way", named)
	case a.Ends <= now.Unix():
		return 0, because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s is past its time; the press came after, and is not taken", named)
	case a.Ended:
		return 0, because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended; the press came after, and is not taken", named)
	}
	closes := now.Add(leavesWithin).Unix()
	took, err := s.store.answer(ctx, id, start, id, answered.String(), json.RawMessage(`{}`), closes, now.Add(-untold).Unix())
	switch {
	case err != nil:
		return 0, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the press was not kept: %v", err)
	case !took:
		return 0, because(connect.CodeAborted, rnsv1.Reason_REASON_AGAIN, "%s changed as it was pressed; the press is not taken", named)
	}
	return closes, nil
}
