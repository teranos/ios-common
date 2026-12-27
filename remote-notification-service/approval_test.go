package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Opus 5.6] approving is a caller, a phone that holds a face, and that phone pressing once it was asked: looked is what」
// 「[Opus 5.6] happens each time the held call looks again.」
type approving struct {
	*testing.T
	s      *service
	k      kept
	apple  *apple
	clock  *at
	calls  rnsv1connect.ApprovalServiceClient
	face   *ecdsa.PrivateKey
	did    string
	looked func()
}

func approvingAt(t *testing.T) *approving {
	t.Helper()
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	s.phones = "master"
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	one := &approving{T: t, s: s, k: k, apple: a, clock: clock, did: didOf(public)}
	s.callers = []string{one.did}
	served := httptest.NewServer(s.calls())
	t.Cleanup(served.Close)
	signed := &http.Client{Transport: signs{key: private, did: one.did, now: clock.now, next: http.DefaultTransport}}
	one.calls = rnsv1connect.NewApprovalServiceClient(connect.NewClient(connecthttp.NewTransport(signed, served.URL, connecthttp.WithProtoJSON())))
	key, face := aFace(t)
	one.face = key
	if _, err := (phoneCalls{s}).RegisterPhone(holdingThePhonesKey(s), &rnsv1.RegisterPhoneRequest{Phone: "phone", Token: "token", Face: face}); err != nil {
		t.Fatal(err)
	}
	passes := s.wait
	s.wait = func(ctx context.Context, d time.Duration) error {
		if a := one.kept("yes?"); a != nil && a.Sent && !a.Ended && a.Token == "" && !one.apple.silent {
			phoneSays(t, s, a.ID+"#"+a.Start, a.Start+"-token")
		}
		if one.looked != nil {
			one.looked()
		}
		return passes(ctx, d)
	}
	return one
}

func (one *approving) kept(name string) *activity { return one.k[approvalID(one.did, name)] }

func (one *approving) start() string {
	a := one.kept("yes?")
	return a.ID + "#" + a.Start
}

func (one *approving) ask(change ...func(*rnsv1.ApprovalServiceAskRequest)) (*rnsv1.ApprovalServiceAskResponse, error) {
	said := &rnsv1.ApprovalServiceAskRequest{Approval: "yes?", Phone: "phone", Word: "garden", Question: "Water the garden?"}
	for _, changes := range change {
		changes(said)
	}
	return one.calls.Ask(context.Background(), said)
}

func (one *approving) press(answer rnsv1.Approval, signature []byte) error {
	_, err := phoneCalls{one.s}.Press(holdingThePhonesKey(one.s), &rnsv1.PressRequest{Phone: "phone", Start: one.start(), Answer: answer, Signature: signature})
	return err
}

func (one *approving) presses(answer rnsv1.Approval) {
	one.looked = func() {
		one.looked = nil
		var signature []byte
		if answer == rnsv1.Approval_APPROVAL_APPROVED {
			signature = signedByFace(one.T, one.face, one.start())
		}
		if err := one.press(answer, signature); err != nil {
			one.Fatalf("the press was refused: %v", err)
		}
	}
}

// "so an approval is its own thing, and should be an rns thing, and should require face id"
func TestAnApprovalIsAskedAndAnsweredInOneCall(t *testing.T) {
	for _, answer := range []rnsv1.Approval{rnsv1.Approval_APPROVAL_APPROVED, rnsv1.Approval_APPROVAL_DENIED} {
		t.Run(answer.String(), func(t *testing.T) {
			one := approvingAt(t)
			one.presses(answer)
			said, err := one.ask()
			if err != nil || said.GetAnswer() != answer {
				t.Fatalf("answered %v, %v", said, err)
			}
			if len(one.apple.told) != 1 {
				t.Fatalf("Apple was told %+v", one.apple.told)
			}
			told := one.apple.told[0]
			if told.Event != eventStart || told.Title != "garden" || told.Body != "Water the garden?" || string(told.State) != `{"a2ui":[],"approval":{"question":"Water the garden?","word":"garden"}}` {
				t.Fatalf("Apple was told %q %q %s", told.Title, told.Body, told.State)
			}
			var attributes map[string]string
			if err := json.Unmarshal(told.Attributes, &attributes); err != nil || attributes["activity"] != one.start() || attributes["kind"] != "approval" {
				t.Fatalf("the island is given %v, %v", attributes, err)
			}
			// 「[Opus 5.6] Read again after it left the phone, the answer is the same one.」
			one.clock.t = one.clock.t.Add(time.Minute)
			if err := one.s.endOverdue(context.Background()); err != nil {
				t.Fatal(err)
			}
			if !one.kept("yes?").Ended {
				t.Fatal("it stands on the phone a minute after its answer")
			}
			if again, err := one.ask(); err != nil || again.GetAnswer() != answer || !again.GetAt().AsTime().Equal(said.GetAt().AsTime()) {
				t.Fatalf("answered %v, %v", again, err)
			}
		})
	}
}

func TestAnAskWithNoAnswerYetSaysSoAndAskedAgainSendsNothing(t *testing.T) {
	one := approvingAt(t)
	came := one.clock.t
	said, err := one.ask()
	if err != nil || said.GetAnswer() != rnsv1.Approval_APPROVAL_UNSPECIFIED || said.GetAt() != nil {
		t.Fatalf("answered %v, %v", said, err)
	}
	if held := one.clock.t.Sub(came); held < heldAtMost || held > heldAtMost+looks {
		t.Fatalf("held %s", held)
	}
	one.presses(rnsv1.Approval_APPROVAL_DENIED)
	if said, err = one.ask(); err != nil || said.GetAnswer() != rnsv1.Approval_APPROVAL_DENIED {
		t.Fatalf("answered %v, %v", said, err)
	}
	if len(one.apple.told) != 1 {
		t.Fatalf("Apple was told %+v", one.apple.told)
	}
}

// 「[Opus 5.6] A yes is to the question the person saw.」
func TestANameStandsForTheOneQuestionItWasAskedWith(t *testing.T) {
	one := approvingAt(t)
	one.presses(rnsv1.Approval_APPROVAL_APPROVED)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	for why, change := range map[string]func(*rnsv1.ApprovalServiceAskRequest){
		"question": func(said *rnsv1.ApprovalServiceAskRequest) { said.Question = "Drain the garden?" },
		"word":     func(said *rnsv1.ApprovalServiceAskRequest) { said.Word = "pond" },
	} {
		t.Run(why, func(t *testing.T) {
			_, err := one.ask(change)
			refusedWith(t, err, connect.CodeAlreadyExists, rnsv1.Reason_REASON_NAME_TAKEN)
		})
	}
}

// "no, i also dont see simple questions bypassing face id"
func TestAnApprovalIsNotAnsweredByAnOptionPressed(t *testing.T) {
	one := approvingAt(t)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	approved := rnsv1.Approval_APPROVAL_APPROVED.String()
	_, err := phoneCalls{one.s}.Press(holdingThePhonesKey(one.s), &rnsv1.PressRequest{Phone: "phone", Start: one.start(), Proposal: one.kept("yes?").ID, Option: approved})
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE)
	action, _ := json.Marshal(map[string]any{"action": map[string]any{"context": map[string]any{"proposal": one.kept("yes?").ID, "stands": map[string]string{"option": approved}}}})
	if said := one.s.pressed(context.Background(), heard{Phone: "phone", Activity: one.start(), Action: action}); said.Status == http.StatusOK {
		t.Fatalf("it was taken: %+v", said)
	}
	refusedWith(t, one.press(rnsv1.Approval_APPROVAL_APPROVED, nil), connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE)
	if answered := one.kept("yes?").Answered; answered != "" {
		t.Fatalf("answered %q", answered)
	}
}

func TestTheFirstPressOnAnApprovalIsItsAnswer(t *testing.T) {
	one := approvingAt(t)
	one.presses(rnsv1.Approval_APPROVAL_APPROVED)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	if err := one.press(rnsv1.Approval_APPROVAL_APPROVED, signedByFace(t, one.face, one.start())); err != nil {
		t.Fatalf("the same press again: %v", err)
	}
	refusedWith(t, one.press(rnsv1.Approval_APPROVAL_DENIED, nil), connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED_ALREADY)
}

func TestAnApprovalPastItsTimeIsNoYes(t *testing.T) {
	one := approvingAt(t)
	ends := func(said *rnsv1.ApprovalServiceAskRequest) {
		said.Ends = timestamppb.New(time.Unix(1_800_000_000, 0).Add(10 * time.Second))
	}
	_, err := one.ask(ends)
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME)
	refusedWith(t, one.press(rnsv1.Approval_APPROVAL_APPROVED, signedByFace(t, one.face, one.start())), connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME)
	if err := one.s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if last := one.apple.told[len(one.apple.told)-1]; last.Event != eventEnd || !one.kept("yes?").Ended {
		t.Fatalf("Apple was told %+v", last)
	}
	_, err = one.ask(ends)
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME)
	_, err = one.ask(func(said *rnsv1.ApprovalServiceAskRequest) {
		said.Approval, said.Ends = "too long", timestamppb.New(one.clock.t.Add(6*time.Hour))
	})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
}

func TestAnApprovalNoPhoneSaidItHasGoesOutAgainWhenAskedAgain(t *testing.T) {
	one := approvingAt(t)
	one.apple.silent = true
	_, err := one.ask()
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT)
	first := one.start()
	one.apple.silent = false
	one.presses(rnsv1.Approval_APPROVAL_APPROVED)
	said, err := one.ask()
	if err != nil || said.GetAnswer() != rnsv1.Approval_APPROVAL_APPROVED || len(one.apple.told) != 2 || one.start() == first {
		t.Fatalf("answered %v, %v; Apple was told %d", said, err, len(one.apple.told))
	}
}

func TestAnApprovalIsAskedOnlyOfAPhoneThatHoldsAFace(t *testing.T) {
	one := approvingAt(t)
	one.k[phoneID("phone")].Face = nil
	_, err := one.ask()
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE)
	_, err = one.ask(func(said *rnsv1.ApprovalServiceAskRequest) { said.Phone = "another" })
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_PHONE)
	if len(one.apple.told) != 0 {
		t.Fatalf("Apple was told %+v", one.apple.told)
	}
}

func TestAnApprovalAppleRefusedMayBeAskedAgain(t *testing.T) {
	one := approvingAt(t)
	one.apple.no = &refused{Status: http.StatusBadRequest, Reason: "BadDeviceToken"}
	_, err := one.ask()
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	one.apple.no, one.apple.lost = nil, errors.New("cut off")
	_, err = one.ask()
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	one.apple.lost = nil
	one.presses(rnsv1.Approval_APPROVAL_DENIED)
	if said, err := one.ask(); err != nil || said.GetAnswer() != rnsv1.Approval_APPROVAL_DENIED {
		t.Fatalf("answered %v, %v", said, err)
	}
}

func TestAnApprovalEndedTakesNoPressAndAnAnsweredOneIsNotEnded(t *testing.T) {
	one := approvingAt(t)
	end := func() error {
		_, err := one.calls.End(context.Background(), &rnsv1.ApprovalServiceEndRequest{Approval: "yes?"})
		return err
	}
	refusedWith(t, end(), connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	// 「[Opus 5.6] Pressed as Apple is told of the end: not taken.」
	one.apple.seen = func() {
		one.apple.seen = nil
		refusedWith(t, one.press(rnsv1.Approval_APPROVAL_DENIED, nil), connect.CodeAborted, rnsv1.Reason_REASON_AGAIN)
	}
	if err := end(); err != nil {
		t.Fatal(err)
	}
	if last := one.apple.told[len(one.apple.told)-1]; last.Event != eventEnd || last.Dismissal != one.clock.t.Unix() {
		t.Fatalf("Apple was told %+v", last)
	}
	refusedWith(t, one.press(rnsv1.Approval_APPROVAL_DENIED, nil), connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
	refusedWith(t, end(), connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
	_, err := one.ask()
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)

	answered := approvingAt(t)
	answered.presses(rnsv1.Approval_APPROVAL_APPROVED)
	if _, err := answered.ask(); err != nil {
		t.Fatal(err)
	}
	_, err = answered.calls.End(context.Background(), &rnsv1.ApprovalServiceEndRequest{Approval: "yes?"})
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED)
}

func TestAnEndAppleDidNotTakeLeavesTheApprovalToPress(t *testing.T) {
	one := approvingAt(t)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	one.apple.no = &refused{Status: http.StatusServiceUnavailable, Reason: "Shutdown"}
	_, err := one.calls.End(context.Background(), &rnsv1.ApprovalServiceEndRequest{Approval: "yes?"})
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if err := one.press(rnsv1.Approval_APPROVAL_DENIED, nil); err != nil {
		t.Fatalf("the press was refused: %v", err)
	}
}

// 「[Opus 5.6] Taken back before the phone said it has it, it stays taken back.」
func TestAnApprovalEndedBeforeThePhoneSaidItHasItIsNotAskedAnew(t *testing.T) {
	one := approvingAt(t)
	one.apple.silent = true
	one.looked = func() {
		one.looked = nil
		if _, err := one.calls.End(context.Background(), &rnsv1.ApprovalServiceEndRequest{Approval: "yes?"}); err != nil {
			t.Errorf("it was not ended: %v", err)
		}
	}
	for range 2 {
		_, err := one.ask()
		refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
	}
	if len(one.apple.told) != 1 {
		t.Fatalf("Apple was told %+v", one.apple.told)
	}
}

// 「[Opus 5.6] readLate is the store as one ask read it before another of the same name was kept: nothing is there yet.」
type readLate struct {
	kept
	late bool
}

func (r *readLate) current(ctx context.Context, id string) (*activity, error) {
	if r.late && id != phoneID("phone") {
		r.late = false
		return nil, nil
	}
	return r.kept.current(ctx, id)
}

func TestAnAskThatReadBeforeAnotherWasAnsweredReturnsThatAnswer(t *testing.T) {
	one := approvingAt(t)
	one.presses(rnsv1.Approval_APPROVAL_APPROVED)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	one.clock.t = one.clock.t.Add(time.Minute)
	if err := one.s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	told := len(one.apple.told)
	one.s.store = &readLate{kept: one.k, late: true}
	if said, err := one.ask(); err != nil || said.GetAnswer() != rnsv1.Approval_APPROVAL_APPROVED {
		t.Fatalf("answered %v, %v", said, err)
	}
	if len(one.apple.told) != told {
		t.Fatalf("it was asked again: Apple was told %+v", one.apple.told[told:])
	}
}

// 「[Opus 5.6] unkept is the store that fails to keep an activity as over.」
type unkept struct{ kept }

func (unkept) over(context.Context, string, string, *string, json.RawMessage) (bool, error) {
	return false, errors.New("cut off")
}

func TestAnEndAppleTookTakesNoPressWhereItWasNotKept(t *testing.T) {
	one := approvingAt(t)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	end := func() error {
		_, err := one.calls.End(context.Background(), &rnsv1.ApprovalServiceEndRequest{Approval: "yes?"})
		return err
	}
	one.s.store = unkept{one.k}
	refusedWith(t, end(), connect.CodeInternal, rnsv1.Reason_REASON_FAILED)
	one.s.store = one.k
	refusedWith(t, one.press(rnsv1.Approval_APPROVAL_DENIED, nil), connect.CodeAborted, rnsv1.Reason_REASON_AGAIN)
	if err := end(); err != nil || !one.kept("yes?").Ended {
		t.Fatalf("ended again: %v", err)
	}
}

// 「[Opus 5.6] The service was stopped between taking the end and telling Apple: the question still stands on the phone.」
func TestAnEndThatNeverCameBackLeavesTheApprovalToPress(t *testing.T) {
	one := approvingAt(t)
	if _, err := one.ask(); err != nil {
		t.Fatal(err)
	}
	one.k[one.kept("yes?").ID].Ending = one.clock.t.Unix()
	refusedWith(t, one.press(rnsv1.Approval_APPROVAL_DENIED, nil), connect.CodeAborted, rnsv1.Reason_REASON_AGAIN)
	one.clock.t = one.clock.t.Add(untold)
	if err := one.press(rnsv1.Approval_APPROVAL_DENIED, nil); err != nil {
		t.Fatalf("the press was refused: %v", err)
	}
}
