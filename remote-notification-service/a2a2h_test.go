package main

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/structpb"
)

// 「[Opus 5.6] One caller on both services, as laye will be.」
func speaking(t *testing.T, s *service, clock *at) (rnsv1connect.A2A2HServiceClient, rnsv1connect.ActivityServiceClient, string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	did := didOf(public)
	s.callers = []string{did}
	served := httptest.NewServer(s.calls())
	t.Cleanup(served.Close)
	signed := &http.Client{Transport: signs{key: private, did: did, now: clock.now, next: http.DefaultTransport}}
	client := connect.NewClient(connecthttp.NewTransport(signed, served.URL, connecthttp.WithProtoJSON()))
	registered(t, s, "phone")
	passes := s.wait
	s.wait = func(ctx context.Context, d time.Duration) error {
		said := false
		for id, a := range s.store.(kept) {
			if strings.HasPrefix(id, a2a2hKept) && a.Sent && !a.Ended && a.Token == "" && !s.apple.(*apple).silent {
				phoneSays(t, s, id+"#"+a.Start, a.Start+"-token")
				said = true
			}
		}
		if said {
			return nil
		}
		return passes(ctx, d)
	}
	return rnsv1connect.NewA2A2HServiceClient(client), rnsv1connect.NewActivityServiceClient(client), did
}

func wantsToSpeak(t *testing.T, name, to, says string) *rnsv1.A2A2HServiceStartRequest {
	t.Helper()
	surface, err := structpb.NewStruct(map[string]any{"says": says})
	if err != nil {
		t.Fatal(err)
	}
	return &rnsv1.A2A2HServiceStartRequest{Activity: name, To: to, Phone: "phone", Title: name + " wants to speak to " + to, A2Ui: []*structpb.Struct{surface}}
}

func phoneSays(t *testing.T, s *service, start, token string) {
	t.Helper()
	if said := s.hear(context.Background(), heard{Phone: "phone", Activity: start, Token: token}); said.Status != http.StatusOK {
		t.Fatalf("the phone was answered %+v", said)
	}
}

func TestAnAgentThatWantsToSpeakToAnotherIsOnThePhoneWithBothNames(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatalf("it was refused: %v", err)
	}
	kept := k[a2a2hID(caller, "Rose")]
	if kept == nil || !kept.Sent || started.GetStart() != kept.ID+"#"+kept.Start || !started.GetAt().AsTime().Equal(clock.t) {
		t.Fatalf("answered %v, kept %+v", started, kept)
	}
	var attributes map[string]string
	if err := json.Unmarshal(a.told[0].Attributes, &attributes); err != nil {
		t.Fatal(err)
	}
	if _, worded := attributes["word"]; attributes["activity"] != started.GetStart() || worded {
		t.Fatalf("the island is given %v", attributes)
	}
	told := a.told[0]
	if len(a.told) != 1 || told.Event != eventStart || told.Title != "Rose wants to speak to Tulip" || string(told.State) != `{"a2ui":[{"says":"one"}],"head":["Rose","to Tulip"]}` {
		t.Fatalf("Apple was told %q to display %s", told.Title, told.State)
	}
}

func TestAStartOfOneGoingEndsItFirstAndAlertsAgain(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	first, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, first.GetStart(), "first-token")
	clock.t = clock.t.Add(time.Minute)
	second, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one and two"))
	if err != nil {
		t.Fatalf("it did not come up again: %v", err)
	}
	if len(a.told) != 3 || a.told[1].Event != eventEnd || a.told[1].Token != "first-token" || a.told[1].Dismissal != clock.t.Unix() || a.told[2].Event != eventStart || a.told[2].Title == "" {
		t.Fatalf("Apple was told %+v", a.told)
	}
	if kept := k[a2a2hID(caller, "Rose")]; kept.Ended || kept.ID+"#"+kept.Start != second.GetStart() || first.GetStart() == second.GetStart() {
		t.Fatalf("kept %+v", kept)
	}
}

// 「[Opus 5.6] Swiped off, its token is gone at Apple: it comes up again all the same.」
func TestOneSwipedOffThePhoneComesUpAgain(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	first, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, first.GetStart(), "first-token")
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	a.seen = func() {
		if len(a.told) == 3 {
			a.no = nil
		}
	}
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "two")); err != nil {
		t.Fatalf("it did not come up again: %v", err)
	}
	if len(a.told) != 3 || k[a2a2hID(caller, "Rose")].Ended {
		t.Fatalf("Apple was told %+v", a.told)
	}
}

func TestOneWhoseTokenComesAfterItWasReplacedIsEndedThen(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	a.silent = true
	_, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT)
	first := a2a2hID(caller, "Rose") + "#" + k[a2a2hID(caller, "Rose")].Start
	a.silent = false
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "two")); err != nil {
		t.Fatalf("it waited for a token the phone had not said: %v", err)
	}
	phoneSays(t, s, first, "late-token")
	if err := s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.told) != 3 || a.told[2].Event != eventEnd || a.told[2].Token != "late-token" {
		t.Fatalf("Apple was told %+v", a.told)
	}
}

func TestAStartThePhoneIsSilentAboutIsNotSaidToBeOnIt(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	a.silent = true
	began := clock.t
	_, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	made := refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT)
	if waited := clock.t.Sub(began); waited != phoneSaysWithin || !strings.Contains(made.Why(), "Apple took the start") {
		t.Fatalf("after %s it says %q", waited, made.Why())
	}
	// 「[Opus 5.6] It may still come up, and is then the one going: it can be changed and ended.」
	phoneSays(t, s, a2a2hID(caller, "Rose")+"#"+k[a2a2hID(caller, "Rose")].Start, "late-token")
	if _, err := calls.Feed(context.Background(), feedsOf(t, "Rose", "two", "")); err != nil {
		t.Fatalf("it came up late, and was not changed: %v", err)
	}
	if last := a.told[len(a.told)-1]; last.Event != eventUpdate || last.Token != "late-token" {
		t.Fatalf("Apple was told %+v", last)
	}
}

func presses(t *testing.T, s *service, start, option string) {
	t.Helper()
	if said := s.pressed(context.Background(), pressing(start, "", option)); said.Status != http.StatusOK {
		t.Fatalf("the press %q was answered %+v", option, said)
	}
}

func optionsRead(t *testing.T, calls rnsv1connect.A2A2HServiceClient, after int64) ([]string, *rnsv1.A2A2HServiceAnswerResponse) {
	t.Helper()
	read, err := calls.Answer(context.Background(), &rnsv1.A2A2HServiceAnswerRequest{Activity: "Rose", After: after})
	if err != nil {
		t.Fatalf("what was pressed was not read: %v", err)
	}
	options := []string{}
	for _, p := range read.GetPresses() {
		options = append(options, p.GetOption())
	}
	return options, read
}

func TestEveryPressIsReadInOrderAndTheMessageStays(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	if options, _ := optionsRead(t, calls, 0); len(options) != 0 {
		t.Fatalf("read %v before a press", options)
	}
	// 「[Opus 5.6] In one same millisecond, and the same option twice: each is its own press.」
	for _, option := range []string{"later", "1d", "1d"} {
		presses(t, s, started.GetStart(), option)
	}
	options, read := optionsRead(t, calls, 0)
	if !slices.Equal(options, []string{"later", "1d", "1d"}) || read.GetStart() != started.GetStart() {
		t.Fatalf("read %v of %s", options, read.GetStart())
	}
	first := read.GetPresses()[0]
	if first.GetAction().AsMap()["action"].(map[string]any)["name"] != "decided" || !first.GetAt().AsTime().Equal(clock.t) {
		t.Fatalf("the press reads %v", first)
	}
	if options, _ := optionsRead(t, calls, first.GetNumber()); !slices.Equal(options, []string{"1d", "1d"}) {
		t.Fatalf("after the first, read %v", options)
	}
	if len(a.told) != 1 || k[a2a2hID(caller, "Rose")].Ended {
		t.Fatalf("a press ended it, or told Apple something: %d", len(a.told))
	}
}

func TestAPressNobodyReadYetIsReadAfterAnotherStartAndAfterTheEnd(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	first, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	presses(t, s, first.GetStart(), "send now")
	second, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one and two"))
	if err != nil {
		t.Fatal(err)
	}
	if said := s.pressed(context.Background(), pressing(first.GetStart(), "", "cancel")); said.Status != http.StatusNotFound {
		t.Fatalf("a press on the start before was answered %+v", said)
	}
	presses(t, s, second.GetStart(), "cancel")
	options, read := optionsRead(t, calls, 0)
	if !slices.Equal(options, []string{"send now", "cancel"}) || read.GetStart() != second.GetStart() {
		t.Fatalf("read %v of %s", options, read.GetStart())
	}
	if _, err := calls.End(context.Background(), &rnsv1.A2A2HServiceEndRequest{Activity: "Rose"}); err != nil {
		t.Fatal(err)
	}
	if said := s.pressed(context.Background(), pressing(second.GetStart(), "", "send now")); said.Status != http.StatusNotFound {
		t.Fatalf("a press after the end was answered %+v", said)
	}
	if options, _ := optionsRead(t, calls, read.GetPresses()[0].GetNumber()); !slices.Equal(options, []string{"cancel"}) {
		t.Fatalf("after the end, read %v", options)
	}
	_, err = calls.Answer(context.Background(), &rnsv1.A2A2HServiceAnswerRequest{Activity: "Rose", After: read.GetPresses()[1].GetNumber()})
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)

	clock.t = clock.t.Add(messageKept + time.Second)
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "a day later")); err != nil {
		t.Fatal(err)
	}
	if options, _ := optionsRead(t, calls, 0); len(options) != 0 {
		t.Fatalf("a day later, read %v", options)
	}
}

func TestAStartThatReadOlderPressesThanAreKeptIsNotKept(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	id := a2a2hID(caller, "Rose")
	k[id] = &activity{ID: id, Caller: caller, Phone: "phone", Start: "one", Sent: true, Ended: true}
	s.store = &pressedMeanwhile{kept: k, id: id}
	_, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	if options, _ := optionsRead(t, calls, 0); !slices.Equal(options, []string{"send now"}) {
		t.Fatalf("read %v", options)
	}
}

// 「[Opus 5.6] Another start of the same name comes, is pressed and is ended, just before this one is kept.」
type pressedMeanwhile struct {
	kept
	id string
}

func (p *pressedMeanwhile) begin(ctx context.Context, a *activity, untold int64) (bool, error) {
	p.kept[p.id].Presses, p.kept[p.id].Pressed = []press{{Number: 7, Option: "send now", Action: []byte(`{}`)}}, 7
	return p.kept.begin(ctx, a, untold)
}

func TestALatePressIsKeptItsOwnDay(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	clock.t = clock.t.Add(20 * time.Hour)
	presses(t, s, started.GetStart(), "send now")
	if kept := k[a2a2hID(caller, "Rose")]; kept.Expires != clock.t.Add(messageKept).Unix() {
		t.Fatalf("pressed at %d, and kept until %d", clock.t.Unix(), kept.Expires)
	}
}

func TestAPressThatCouldNotBeReadIsNotTaken(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	unread := pressing(started.GetStart(), "", "send now")
	unread.Action = []byte(strings.Replace(string(unread.Action), `"decided"`, `"\ud800"`, 1))
	if said := s.pressed(context.Background(), unread); said.Status != http.StatusBadRequest {
		t.Fatalf("it was answered %+v", said)
	}
	presses(t, s, started.GetStart(), "cancel")
	if options, _ := optionsRead(t, calls, 0); !slices.Equal(options, []string{"cancel"}) {
		t.Fatalf("read %v", options)
	}
}

func TestThePhoneIsToldNoTimeAMessageCloses(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	s.phones = "master"
	holds := context.WithValue(context.Background(), phoneKey{}, "Bearer "+PhoneSecret("master", "phone"))
	said, err := phoneCalls{s}.Press(holds, &rnsv1.PressRequest{Phone: "phone", Start: started.GetStart(), Option: "send now"})
	if err != nil || said.GetCloses() != nil {
		t.Fatalf("the phone was answered %v: %v", said, err)
	}
	if options, _ := optionsRead(t, calls, 0); !slices.Equal(options, []string{"send now"}) {
		t.Fatalf("read %v", options)
	}
}

func TestAPressWithNoOptionAndAnAnswerOfWhatNeverStartedAreRefused(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	_, err := calls.Answer(context.Background(), &rnsv1.A2A2HServiceAnswerRequest{Activity: "Rose"})
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	if said := s.pressed(context.Background(), pressing(started.GetStart(), "", "")); said.Status != http.StatusBadRequest {
		t.Fatalf("a press of nothing was answered %+v", said)
	}
}

type unreadable struct{ kept }

func (unreadable) current(ctx context.Context, _ string) (*activity, error) { return nil, ctx.Err() }

func TestACallWhoseTimeRunsOutAsThePhoneIsReadHasASilentPhone(t *testing.T) {
	s, k, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.store = unreadable{k}
	ctx, over := context.WithCancel(context.Background())
	over()
	if no := s.onThePhone(ctx, "Rose", "a2a2h:caller/Rose", "one"); no == nil || no.reason != rnsv1.Reason_REASON_PHONE_SILENT {
		t.Fatalf("it says %+v", no)
	}
}

func TestAStartEndedBeforeThePhoneSaidItHasItIsSaidToBeEnded(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	k["a2a2h:caller/Rose"] = &activity{ID: "a2a2h:caller/Rose", Start: "one", Sent: true, Ended: true, Started: clock.t.Unix()}
	if no := s.onThePhone(context.Background(), "Rose", "a2a2h:caller/Rose", "one"); no == nil || no.reason != rnsv1.Reason_REASON_ENDED {
		t.Fatalf("it says %+v", no)
	}
}

func TestWhatIsRefusedLeavesTheOneGoing(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	first, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, first.GetStart(), "first-token")
	for reason, wrong := range map[rnsv1.Reason]func(*rnsv1.A2A2HServiceStartRequest){
		rnsv1.Reason_REASON_INVALID:  func(r *rnsv1.A2A2HServiceStartRequest) { r.To = "" },
		rnsv1.Reason_REASON_MAX8CHAR: func(r *rnsv1.A2A2HServiceStartRequest) { r.Word = "eightchr" },
	} {
		said := wantsToSpeak(t, "Rose", "Tulip", "two")
		wrong(said)
		_, err := calls.Start(context.Background(), said)
		refusedWith(t, err, connect.CodeInvalidArgument, reason)
	}
	elsewhere := wantsToSpeak(t, "Rose", "Tulip", "two")
	elsewhere.Phone = "nobody's"
	_, err = calls.Start(context.Background(), elsewhere)
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_PHONE)
	a.no = &refused{Status: 400, Reason: "BadPriority"}
	_, err = calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "two"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if kept := k[a2a2hID(caller, "Rose")]; kept.Ended || kept.ID+"#"+kept.Start != first.GetStart() || len(kept.Urgent) != 1 {
		t.Fatalf("kept %+v", kept)
	}
}

func TestAStartAppleRefusesAfterTheOneBeforeWasEndedSaysBoth(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	first, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, first.GetStart(), "first-token")
	a.seen = func() {
		if len(a.told) == 3 {
			a.no = &refused{Status: 400, Reason: "BadDeviceToken"}
		}
	}
	_, err = calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "two"))
	made := refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !strings.Contains(made.Why(), "400 BadDeviceToken") || !strings.Contains(made.Why(), "that was going is ended") {
		t.Fatalf("it says %q", made.Why())
	}
}

func TestAStartThePhoneSaidIsUpIsStartedWhateverBecameOfApplesAnswer(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	a.lost = errors.New("the connection to Apple was lost")
	a.seen = func() { phoneSays(t, s, a2a2hID(caller, "Rose")+"#"+k[a2a2hID(caller, "Rose")].Start, "its-own") }
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one")); err != nil {
		t.Fatalf("it is on the phone, and was refused: %v", err)
	}
	a.lost, a.seen = nil, nil
	if _, err := calls.End(context.Background(), &rnsv1.A2A2HServiceEndRequest{Activity: "Rose"}); err != nil {
		t.Fatalf("it is on the phone, and could not be ended: %v", err)
	}
	if last := a.told[len(a.told)-1]; last.Event != eventEnd || last.Token != "its-own" {
		t.Fatalf("Apple was told %+v", last)
	}
}

func TestAStartLostOnItsWayToAppleIsOverAndMayBeMadeAgain(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	a.lost = errors.New("the connection to Apple was lost")
	_, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	if !k[a2a2hID(caller, "Rose")].Ended {
		t.Fatal("it is kept as going")
	}
	a.lost = nil
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one")); err != nil {
		t.Fatalf("made again, it was refused: %v", err)
	}
}

func TestAPhoneFullOfOthersIsFullAndTheOneReplacedIsNotCounted(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	for _, name := range []string{"Rose", "Tulip", "Daisy"} {
		if _, err := calls.Start(context.Background(), wantsToSpeak(t, name, "Lily", "one")); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Lily", "two")); err != nil {
		t.Fatalf("one going did not come up again on a full phone: %v", err)
	}
	if k[a2a2hID(caller, "Tulip")].Ended || k[a2a2hID(caller, "Daisy")].Ended {
		t.Fatal("another was ended for one that only took its own place")
	}
}

func TestAFourthMessageComesUpInThePlaceOfTheOldest(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	for _, name := range []string{"Rose", "Tulip", "Daisy"} {
		started, err := calls.Start(context.Background(), wantsToSpeak(t, name, "Lily", "one"))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		phoneSays(t, s, started.GetStart(), name+"-token")
		clock.t = clock.t.Add(time.Minute)
	}
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Iris", "Lily", "one")); err != nil {
		t.Fatalf("the fourth was refused: %v", err)
	}
	if !k[a2a2hID(caller, "Rose")].Ended || k[a2a2hID(caller, "Tulip")].Ended || k[a2a2hID(caller, "Daisy")].Ended || k[a2a2hID(caller, "Iris")].Ended {
		t.Fatalf("kept %+v", k)
	}
	if made := a.told[len(a.told)-2]; made.Event != eventEnd || made.Token != "Rose-token" {
		t.Fatalf("Apple was told %+v", made)
	}
}

func TestAMessageTakesNoOtherActivityOffThePhone(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, own, caller := speaking(t, s, clock)
	for _, name := range []string{"Rose", "Tulip", "Daisy"} {
		going(t, s, own, name)
	}
	told := len(a.told)
	_, err := calls.Start(context.Background(), wantsToSpeak(t, "Iris", "Lily", "one"))
	refusedWith(t, err, connect.CodeResourceExhausted, rnsv1.Reason_REASON_TOO_MANY)
	if len(a.told) != told || k[caller+"/Rose"].Ended {
		t.Fatal("something was ended for a start that was refused")
	}
}

func TestOneAgentHasBothItsOwnActivityAndItsMessageGoing(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, own, caller := speaking(t, s, clock)
	going(t, s, own, "Rose")
	if _, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one")); err != nil {
		t.Fatal(err)
	}
	if k[caller+"/Rose"].Ended || k[a2a2hID(caller, "Rose")].Ended || len(a.told) != 2 {
		t.Fatalf("kept %+v, Apple was told %d times", k, len(a.told))
	}
}

func TestItStaysUntilEndPastTheHoursOfEveryOther(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, started.GetStart(), "its-own")
	clock.t = clock.t.Add(7 * time.Hour)
	if err := s.endOverdue(context.Background()); err != nil || k[a2a2hID(caller, "Rose")].Ended {
		t.Fatalf("it was ended by its hours: %v", err)
	}
	ended, err := calls.End(context.Background(), &rnsv1.A2A2HServiceEndRequest{Activity: "Rose"})
	if err != nil {
		t.Fatalf("it was not ended: %v", err)
	}
	last := a.told[len(a.told)-1]
	if !ended.GetAt().AsTime().Equal(clock.t) || !k[a2a2hID(caller, "Rose")].Ended || last.Event != eventEnd || last.Token != "its-own" || last.Dismissal != clock.t.Unix() {
		t.Fatalf("answered %v, Apple was told %+v", ended, last)
	}
}

func feedsOf(t *testing.T, name, says, title string) *rnsv1.A2A2HServiceFeedRequest {
	t.Helper()
	return &rnsv1.A2A2HServiceFeedRequest{Activity: name, A2Ui: wantsToSpeak(t, name, "Tulip", says).GetA2Ui(), Title: title}
}

func TestAFeedChangesWhatIsShownAtOnceAndAlertsOnlyWithATitle(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, started.GetStart(), "its-own")
	began := clock.t
	for _, title := range []string{"", "Rose has more to say"} {
		if _, err := calls.Feed(context.Background(), feedsOf(t, "Rose", "one and two", title)); err != nil {
			t.Fatalf("it was refused: %v", err)
		}
		last := a.told[len(a.told)-1]
		if last.Event != eventUpdate || last.Token != "its-own" || last.Title != title || string(last.State) != `{"a2ui":[{"says":"one and two"}],"head":["Rose","to Tulip"]}` {
			t.Fatalf("Apple was told %+v, to display %s", last, last.State)
		}
	}
	if waited := clock.t.Sub(began); waited > 2*betweenFeeds {
		t.Fatalf("it waited %s", waited)
	}
	if kept := k[a2a2hID(caller, "Rose")]; kept.Sending != "" || kept.Queued != "" || string(kept.State) != string(a.told[2].State) {
		t.Fatalf("kept %+v", kept)
	}
}

func TestTwoFeedsAreNeverOfTheSameSecondToApple(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0).Add(900 * time.Millisecond)}
	s, _, _ := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, started.GetStart(), "its-own")
	last := clock.t.Unix()
	for _, says := range []string{"two", "three", "four"} {
		fed, err := calls.Feed(context.Background(), feedsOf(t, "Rose", says, ""))
		if err != nil {
			t.Fatalf("it was refused: %v", err)
		}
		if at := fed.GetAt().AsTime().Unix(); at <= last {
			t.Fatalf("%q went to Apple in second %d, and the one before it in %d", says, at, last)
		} else {
			last = at
		}
	}
}

func TestAFeedPastTheHoursOfEveryOtherIsShown(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, started.GetStart(), "its-own")
	clock.t = clock.t.Add(6 * time.Hour)
	if _, err := calls.Feed(context.Background(), feedsOf(t, "Rose", "two", "")); err != nil {
		t.Fatalf("it was refused: %v", err)
	}
}

func TestAFeedOfWhatIsNotOnThePhoneSaysWhy(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	_, err := calls.Feed(context.Background(), feedsOf(t, "Rose", "two", ""))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	started, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	if err != nil {
		t.Fatal(err)
	}
	phoneSays(t, s, started.GetStart(), "its-own")
	_, err = calls.Feed(context.Background(), &rnsv1.A2A2HServiceFeedRequest{Activity: "Rose", A2Ui: feedsOf(t, "Rose", "two", "").GetA2Ui(), Body: "alone"})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	a.no = &refused{Status: 410, Reason: "Unregistered", Gone: true}
	_, err = calls.Feed(context.Background(), feedsOf(t, "Rose", "two", ""))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !k[a2a2hID(caller, "Rose")].Ended {
		t.Fatal("it is on no phone, and is kept as going")
	}
	_, err = calls.Feed(context.Background(), feedsOf(t, "Rose", "two", ""))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
}

func TestAnEndOfWhatIsNotOnThePhoneSaysWhy(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	ends := func() error {
		_, err := calls.End(context.Background(), &rnsv1.A2A2HServiceEndRequest{Activity: "Rose"})
		return err
	}
	refusedWith(t, ends(), connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	a.silent = true
	_, err := calls.Start(context.Background(), wantsToSpeak(t, "Rose", "Tulip", "one"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT)
	refusedWith(t, ends(), connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	phoneSays(t, s, a2a2hID(caller, "Rose")+"#"+k[a2a2hID(caller, "Rose")].Start, "its-own")
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	refusedWith(t, ends(), connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !k[a2a2hID(caller, "Rose")].Ended {
		t.Fatal("one on no phone any more is kept going")
	}
	refusedWith(t, ends(), connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
}

func TestTheHoursOfA2A2HAreNotAskedOfDynamoDB(t *testing.T) {
	seen := &dynamoAsked{}
	d := dynamo{table: "activities", db: dynamodb.New(dynamodb.Options{
		Region: "eu-central-1", BaseEndpoint: aws.String("https://dynamodb.test"), HTTPClient: seen,
		Credentials: credentials.NewStaticCredentialsProvider("key", "secret", ""),
	})}
	if _, err := d.overdue(context.Background(), 1, 2); err != nil {
		t.Fatal(err)
	}
	if len(seen.calls) != 1 || !strings.Contains(seen.calls[0], "started <= :before AND NOT begins_with(id, :a2a2h)") || !strings.Contains(seen.calls[0], `":a2a2h":{"S":"a2a2h:"}`) {
		t.Fatalf("DynamoDB was asked %q", seen.calls)
	}
}

// 「[Fable 5.2] The caller of a message, as the service tells it of a press.」
type laye struct {
	heard []string
	down  error
}

func (l *laye) tell(_ context.Context, to, activity, start string) error {
	if l.down != nil {
		return l.down
	}
	l.heard = append(l.heard, to+" "+activity+" "+start)
	return nil
}

func toldAt(t *testing.T, s *service, clock *at, told *laye) (rnsv1connect.A2A2HServiceClient, *rnsv1.A2A2HServiceStartResponse) {
	t.Helper()
	s.tells = told
	calls, _, _ := speaking(t, s, clock)
	asked := wantsToSpeak(t, "Rose", "Tulip", "one")
	asked.Tell = "https://laye.example/laye/device/pressed"
	started, err := calls.Start(context.Background(), asked)
	if err != nil {
		t.Fatalf("it was refused: %v", err)
	}
	return calls, started
}

func TestAPressIsToldOnceToTheCallerOfItsMessageWhichThenReadsIt(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	told := &laye{}
	calls, started := toldAt(t, s, clock, told)
	if len(told.heard) != 0 {
		t.Fatalf("it was told %v before anything was pressed", told.heard)
	}
	presses(t, s, started.GetStart(), "send now")
	if want := "https://laye.example/laye/device/pressed Rose " + started.GetStart(); !slices.Equal(told.heard, []string{want}) {
		t.Fatalf("it was told %v, and not once %q", told.heard, want)
	}
	if options, _ := optionsRead(t, calls, 0); !slices.Equal(options, []string{"send now"}) {
		t.Fatalf("told, it read %v", options)
	}
}

func TestAPressItsCallerWasNotToldOfIsKeptAndThePhoneIsAnsweredWhy(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	told := &laye{down: errors.New("laye.example did not answer")}
	calls, started := toldAt(t, s, clock, told)
	said := s.pressed(context.Background(), pressing(started.GetStart(), "", "send now"))
	if said.Status == http.StatusOK || !strings.Contains(said.Why, "is kept") || !strings.Contains(said.Why, "laye.example did not answer") {
		t.Fatalf("the phone was answered %+v", said)
	}
	if options, _ := optionsRead(t, calls, 0); !slices.Equal(options, []string{"send now"}) {
		t.Fatalf("the press that was not told reads %v", options)
	}
	told.down = nil
	presses(t, s, started.GetStart(), "send now")
	if len(told.heard) != 1 {
		t.Fatalf("pressed again, it was told %v", told.heard)
	}
}

func TestAStartThatIsToldNowhereOverHTTPSIsRefused(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, _, caller := speaking(t, s, clock)
	asked := wantsToSpeak(t, "Rose", "Tulip", "one")
	asked.Tell = "http://laye.example/laye/device/pressed"
	_, err := calls.Start(context.Background(), asked)
	refused := refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	if why, _ := json.Marshal(refused); !strings.Contains(string(why), "http://laye.example/laye/device/pressed is none") {
		t.Fatalf("it was refused with %s", why)
	}
	if k[a2a2hID(caller, "Rose")] != nil || len(a.told) != 0 {
		t.Fatalf("it was kept, or Apple was told: %d", len(a.told))
	}
}

// 「[Fable 5.2] A caller's address over TLS, as the service tells it: what it was asked, and how it answers.」
func callerAt(t *testing.T, answers http.HandlerFunc) (tells, *httptest.Server) {
	t.Helper()
	at := httptest.NewTLSServer(answers)
	t.Cleanup(at.Close)
	return telling(at.Client()), at
}

func TestACallerIsToldTheActivityAndItsStartAndTookItByItsStatus(t *testing.T) {
	var got map[string]string
	to, at := callerAt(t, func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || r.Method != http.MethodPost {
			t.Errorf("it was asked %s, and what it was told read: %v", r.Method, err)
		}
		// 「[Fable 5.2] More is promised than is said: what it says beside a 2xx is not read.」
		w.Header().Set("content-length", "100")
		w.WriteHeader(http.StatusOK)
	})
	if err := to.tell(context.Background(), at.URL+"/laye/device/pressed/word", "Rose", "a2a2h:caller/Rose#start"); err != nil {
		t.Fatalf("it took it, and the telling says: %v", err)
	}
	if got["activity"] != "Rose" || got["start"] != "a2a2h:caller/Rose#start" {
		t.Fatalf("it was told %v", got)
	}
}

func TestACallerThatSendsTheTellingOnIsNotFollowed(t *testing.T) {
	followed := false
	elsewhere := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { followed = true }))
	t.Cleanup(elsewhere.Close)
	to, at := callerAt(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, elsewhere.URL, http.StatusTemporaryRedirect)
	})
	err := to.tell(context.Background(), at.URL+"/laye/device/pressed/word", "Rose", "start")
	if err == nil || !strings.Contains(err.Error(), "307") || followed {
		t.Fatalf("sent on, the telling says %v, and it was followed: %v", err, followed)
	}
}

func TestWhatACallerRefusesATellingWithIsSaidWithoutItsAddress(t *testing.T) {
	to, at := callerAt(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "the release was not done", http.StatusInternalServerError)
	})
	err := to.tell(context.Background(), at.URL+"/laye/device/pressed/word", "Rose", "start")
	if err == nil || !strings.Contains(err.Error(), "500: the release was not done") || strings.Contains(err.Error(), "word") {
		t.Fatalf("refused, the telling says %v", err)
	}
	at.Close()
	err = to.tell(context.Background(), at.URL+"/laye/device/pressed/word", "Rose", "start")
	if err == nil || strings.Contains(err.Error(), "word") {
		t.Fatalf("not reached, the telling says %v", err)
	}
}

func TestThePhoneIsNotAnsweredTheWordACallerIsToldBy(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	_, started := toldAt(t, s, clock, &laye{down: errors.New("it answered 500: no")})
	said := s.pressed(context.Background(), pressing(started.GetStart(), "", "send now"))
	if !strings.Contains(said.Why, "laye.example was not told of it") || strings.Contains(said.Why, "/laye/device/pressed") {
		t.Fatalf("the phone was answered %+v", said)
	}
}
