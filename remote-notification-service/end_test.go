package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	sacred "github.com/teranos/sacred-error"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Opus 5.5] going is a start Apple took, with the activity's own token said by the phone: it can be ended.」
func going(t *testing.T, s *service, calls interface {
	Start(context.Context, *rnsv1.StartRequest) (*rnsv1.StartResponse, error)
}, name string) string {
	t.Helper()
	started, err := calls.Start(context.Background(), starting(t, name, "garden"))
	if err != nil {
		t.Fatalf("it was not started: %v", err)
	}
	if said := s.hear(context.Background(), heard{Phone: "phone", Activity: started.GetStart(), Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the phone was answered %+v", said)
	}
	return started.GetStart()
}

func ending(t *testing.T, name string) *rnsv1.EndRequest {
	t.Helper()
	last, err := structpb.NewStruct(map[string]any{"createSurface": map[string]any{"surfaceId": "last"}})
	if err != nil {
		t.Fatal(err)
	}
	return &rnsv1.EndRequest{Activity: name, A2Ui: []*structpb.Struct{last}}
}

// 「[Fable 5.2] End takes the activity off the phone.」
func TestAnEndTakesTheActivityOffThePhone(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	clock.t = clock.t.Add(time.Minute)
	ended, err := calls.End(context.Background(), ending(t, "garden"))
	if err != nil {
		t.Fatalf("it was refused: %v", err)
	}
	if !ended.GetAt().AsTime().Equal(clock.t) || !k[caller+"/garden"].Ended {
		t.Fatalf("answered %v, kept %+v", ended, k[caller+"/garden"])
	}
	told := a.told[len(a.told)-1]
	if len(a.told) != 2 || told.Event != eventEnd || told.Token != "its-own" || told.Dismissal != clock.t.Unix() {
		t.Fatalf("Apple was told %+v", a.told)
	}
	if string(told.State) != `{"a2ui":[{"createSurface":{"surfaceId":"last"}}],"head":["garden"]}` {
		t.Fatalf("it displays %s last", told.State)
	}
	// 「[Fable 5.2] From the end on, the name is free.」
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatalf("the name was not free after its end: %v", err)
	}
}

func TestAnEndOfWhatIsNotGoingSaysWhy(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")

	_, err := calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)

	going(t, s, calls, "garden")
	if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
		t.Fatal(err)
	}
	_, err = calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)

	going(t, s, calls, "orchard")
	clock.t = clock.t.Add(5 * time.Hour)
	_, err = calls.End(context.Background(), ending(t, "orchard"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME)

	if len(a.told) != 3 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

func TestAnEndAtTheTimeItsStartGaveIsPastItsTime(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	gave := starting(t, "garden", "garden")
	gave.Ends = timestamppb.New(clock.t.Add(time.Minute))
	started, err := calls.Start(context.Background(), gave)
	if err != nil {
		t.Fatal(err)
	}
	s.hear(context.Background(), heard{Phone: "phone", Activity: started.GetStart(), Token: "its-own"})
	clock.t = clock.t.Add(time.Minute)
	_, err = calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME)
}

// 「[Fable 5.2] Where this names a start, the activity is ended only while it is that start.」
func TestAnEndNamingAStartEndsThatStartOnly(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	first := going(t, s, calls, "garden")
	if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
		t.Fatal(err)
	}
	second := going(t, s, calls, "garden")
	named := ending(t, "garden")
	named.Start = first
	_, err := calls.End(context.Background(), named)
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW)
	if k[caller+"/garden"].Ended || len(a.told) != 3 {
		t.Fatalf("the start going was ended by an end of the one before: kept %+v, Apple told %d times", k[caller+"/garden"], len(a.told))
	}
	named.Start = "another/garden#0000000000000000"
	_, err = calls.End(context.Background(), named)
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	named.Start = second
	if _, err := calls.End(context.Background(), named); err != nil || !k[caller+"/garden"].Ended {
		t.Fatalf("the start named was not ended: %v", err)
	}
}

// 「[Fable 5.2] Until it is said, the activity cannot be fed, asked or ended.」
func TestAnActivityWhoseTokenThePhoneHasNotSaidIsEndedAgainLater(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	started, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	if k[caller+"/garden"].Ended || len(a.told) != 1 {
		t.Fatalf("kept %+v, Apple told %d times", k[caller+"/garden"], len(a.told))
	}
	s.hear(context.Background(), heard{Phone: "phone", Activity: started.GetStart(), Token: "its-own"})
	if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
		t.Fatalf("the same call made again was refused: %v", err)
	}
}

func TestAnEndAppleDoesNotTakeLeavesTheActivityGoing(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	a.no = &refused{Status: 400, Reason: "BadPriority"}
	urgent := len(k[caller+"/garden"].Urgent)
	_, err := calls.End(context.Background(), ending(t, "garden"))
	made := refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !strings.Contains(made.Why(), "400 BadPriority") || k[caller+"/garden"].Ended {
		t.Fatalf("it says %q, kept %+v", made.Why(), k[caller+"/garden"])
	}
	// 「[Opus 5.5] Its send at 10 is given back: what Apple did not take changed nothing.」
	if a.told[len(a.told)-1].Priority != 10 || len(k[caller+"/garden"].Urgent) != urgent {
		t.Fatalf("sent at %d, and %d sends at 10 are kept where %d were", a.told[len(a.told)-1].Priority, len(k[caller+"/garden"].Urgent), urgent)
	}
	// 「[Opus 5.5] A token Apple says is gone is on no phone: the activity is over.」
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	_, err = calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !k[caller+"/garden"].Ended {
		t.Fatalf("an activity whose token is gone is kept going: %+v", k[caller+"/garden"])
	}
}

func TestAnEndSaysWhatItDisplaysLast(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	_, err := calls.End(context.Background(), &rnsv1.EndRequest{Activity: "garden"})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	_, err = calls.End(context.Background(), &rnsv1.EndRequest{A2Ui: ending(t, "garden").GetA2Ui()})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	big, _ := structpb.NewStruct(map[string]any{"say": strings.Repeat("x", atMost)})
	_, err = calls.End(context.Background(), &rnsv1.EndRequest{Activity: "garden", A2Ui: []*structpb.Struct{big}})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	if len(a.told) != 1 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

func TestOneCallersActivityIsNotAnotherCallersToEnd(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	other, _ := calling(t, s, clock)
	_, err := other.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	if k[caller+"/garden"].Ended {
		t.Fatal("another caller ended it")
	}
}

func (b breaks) over(ctx context.Context, id, start string, token *string, state json.RawMessage) (bool, error) {
	if err := b.failing("over"); err != nil {
		return false, err
	}
	return b.kept.over(ctx, id, start, token, state)
}

// "if the service rejects, we need to see it as an error."
// "we need to use cloudwatch for this, and not QNTX errors"
func TestAnEndTheStoreFailsIsTheServicesFailureAndInCloudWatch(t *testing.T) {
	var lines bytes.Buffer
	written.SetOutput(&lines)
	defer written.SetOutput(os.Stderr)
	for _, call := range []string{"current", "urgent", "over"} {
		t.Run(call, func(t *testing.T) {
			clock := &at{time.Unix(1_800_000_000, 0)}
			s, k, _ := serviceAt(clock)
			calls, _ := calling(t, s, clock)
			registered(t, s, "phone")
			going(t, s, calls, "garden")
			s.store = breaks{kept: k, at: call}
			lines.Reset()
			_, err := calls.End(context.Background(), ending(t, "garden"))
			made := refusedWith(t, err, connect.CodeInternal, rnsv1.Reason_REASON_FAILED)
			if !strings.Contains(made.Why(), "the table did not answer") {
				t.Fatalf("it says %q", made.Why())
			}
			var was sacred.Error
			if err := json.Unmarshal(bytes.TrimSpace(lines.Bytes()), &was); err != nil || was.ID() != made.ID() {
				t.Fatalf("the caller was answered %s, and CloudWatch has %q: %v", made.ID(), lines.String(), err)
			}
		})
	}
}

// 「[Opus 5.5] A start cut off before Apple took it, once untold has passed, was never started: there is nothing to end.」
func TestAStartCutOffBeforeAppleTookItIsNeverStartedToEnd(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	k[caller+"/garden"] = &activity{ID: caller + "/garden", Caller: caller, Phone: "phone", Started: clock.t.Unix(), Start: "cut0ff00cut0ff00", Expires: clock.t.Add(24 * time.Hour).Unix()}
	_, err := calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	clock.t = clock.t.Add(untold)
	_, err = calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	if len(a.told) != 0 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

// 「[Opus 5.5] A token Apple says is gone ends the activity only while it is the activity's token still, and it」
// 「[Opus 5.5] stays with what it displayed: the end Apple did not take is not kept as displayed.」
func TestAGoneTokenEndsTheActivityOnlyWhileItIsItsTokenStill(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	started := going(t, s, calls, "garden")
	id := caller + "/garden"
	shown, urgent := string(k[id].State), len(k[id].Urgent)
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	a.seen = func() {
		a.seen = nil
		if said := s.hear(context.Background(), heard{Phone: "phone", Activity: started, Token: "its-next"}); said.Status != http.StatusOK {
			t.Fatalf("the phone was answered %+v", said)
		}
	}
	_, err := calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if k[id].Ended || k[id].Token != "its-next" {
		t.Fatalf("the token the phone said since was ended with the one gone: %+v", k[id])
	}
	if len(k[id].Urgent) != urgent {
		t.Fatalf("the send at 10 Apple did not take is kept: %v", k[id].Urgent)
	}
	_, err = calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !k[id].Ended || string(k[id].State) != shown {
		t.Fatalf("kept %+v, and it displayed %s", k[id], shown)
	}
}

// 「[Opus 5.5] An update read before the end, and kept after it, does not undo the end.」
func TestAnUpdateAppleWasToldWhileTheActivityEndedDoesNotUndoTheEnd(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	a.seen = func() {
		a.seen = nil
		if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
			t.Fatalf("it was not ended: %v", err)
		}
	}
	said := s.ask(context.Background(), caller, update("garden"))
	if said.Status != http.StatusConflict || said.APNsID == "" || !strings.Contains(said.Why, "was ended, started anew") {
		t.Fatalf("answered %+v", said)
	}
	if !k[id].Ended || !strings.Contains(string(k[id].State), "last") {
		t.Fatalf("the update undid the end: %+v", k[id])
	}
}

// 「[Opus 5.5] The minute ends the start it read, and not one started anew under the name while Apple was told.」
func TestTheMinuteDoesNotEndAStartMadeAnewWhileItEnded(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	clock.t = clock.t.Add(time.Duration(s.rules.MaxHours) * time.Hour)
	a.seen = func() {
		a.seen = nil
		anew := *k[id]
		anew.Start, anew.Started, anew.Token = "anew", clock.t.Unix(), ""
		k[id] = &anew
	}
	if err := s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if k[id].Start != "anew" || k[id].Ended {
		t.Fatalf("the start made anew was ended: %+v", k[id])
	}
}

// 「[Fable 5.2] When Apple took it.」
func TestAnEndSaysWhenAppleTookIt(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	asked := clock.t
	a.seen = func() { clock.t = clock.t.Add(time.Second) }
	ended, err := calls.End(context.Background(), ending(t, "garden"))
	if err != nil {
		t.Fatal(err)
	}
	if !ended.GetAt().AsTime().Equal(asked.Add(time.Second)) {
		t.Fatalf("Apple took it at %v, and the end says %v", asked.Add(time.Second), ended.GetAt().AsTime())
	}
}

// 「[Opus 5.5] An end goes at priority 10 while the hour's are not spent, and at 5 once they are: it still goes.」
func TestAnEndKeepsToTheHoursPriority(t *testing.T) {
	for _, spent := range []bool{false, true} {
		clock := &at{time.Unix(1_800_000_000, 0)}
		s, k, a := serviceAt(clock)
		calls, caller := calling(t, s, clock)
		registered(t, s, "phone")
		going(t, s, calls, "garden")
		if spent {
			for range s.rules.MaxUrgentPerHour {
				k[caller+"/garden"].Urgent = append(k[caller+"/garden"].Urgent, clock.t.Unix())
			}
		}
		if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
			t.Fatal(err)
		}
		want := 10
		if spent {
			want = 5
		}
		if got := a.told[len(a.told)-1].Priority; got != want {
			t.Fatalf("spent %v: the end went at %d", spent, got)
		}
	}
}

func (b breaks) urgent(ctx context.Context, id, start string, had int, sends, at int64) (bool, error) {
	if err := b.failing("urgent"); err != nil {
		return false, err
	}
	return b.kept.urgent(ctx, id, start, had, sends, at)
}

// 「[Opus 5.5] racing is the store as another call finds it: after reads the activity, the other call's write lands.」
type racing struct {
	kept
	after func()
}

func (r racing) current(ctx context.Context, id string) (*activity, error) {
	return r.get(ctx, id)
}

func (r racing) get(ctx context.Context, id string) (*activity, error) {
	got, err := r.kept.get(ctx, id)
	if got != nil {
		r.after()
	}
	return got, err
}

// 「[Opus 5.5] An End keeps its send at 10 before Apple is told; one that another End took the hour's last from」
// 「[Opus 5.5] meanwhile goes at 5.」
func TestAnEndKeepsItsSendAtTenBeforeAppleIsTold(t *testing.T) {
	for _, raced := range []bool{false, true} {
		clock := &at{time.Unix(1_800_000_000, 0)}
		s, k, a := serviceAt(clock)
		calls, caller := calling(t, s, clock)
		registered(t, s, "phone")
		going(t, s, calls, "garden")
		id := caller + "/garden"
		k[id].Urgent = nil
		for range s.rules.MaxUrgentPerHour - 1 {
			k[id].Urgent = append(k[id].Urgent, clock.t.Unix())
		}
		if raced {
			s.store = racing{kept: k, after: func() {
				k[id].Urgent = append(k[id].Urgent, clock.t.Unix())
				k[id].Sends++
			}}
		}
		a.seen = func() {
			a.seen = nil
			if got := len(k[id].Urgent); got != s.rules.MaxUrgentPerHour {
				t.Fatalf("raced %v: %d sends at 10 were kept as Apple was told", raced, got)
			}
		}
		if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
			t.Fatal(err)
		}
		want := 10
		if raced {
			want = 5
		}
		if got := a.told[len(a.told)-1].Priority; got != want {
			t.Fatalf("raced %v: the end went at %d", raced, got)
		}
	}
}

// 「[Opus 5.5] A token a caller gave, that Apple says is gone, is not the activity's: the activity goes on.」
func TestAGoneTokenACallerGaveDoesNotEndTheActivity(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	given := update("garden")
	given.Token = "a-callers-own"
	if said := s.ask(context.Background(), caller, given); said.Status != http.StatusBadGateway {
		t.Fatalf("answered %+v", said)
	}
	if k[id].Ended {
		t.Fatalf("the activity was ended on a token not its own: %+v", k[id])
	}
}

// 「[Opus 5.5] An update does not put back the token it read over one the phone gave while Apple was told.」
func TestAnUpdateKeepsTheTokenThePhoneGaveWhileAppleWasTold(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	started := going(t, s, calls, "garden")
	id := caller + "/garden"
	a.seen = func() {
		a.seen = nil
		if said := s.hear(context.Background(), heard{Phone: "phone", Activity: started, Token: "its-next"}); said.Status != http.StatusOK {
			t.Fatalf("the phone was answered %+v", said)
		}
	}
	said := s.ask(context.Background(), caller, update("garden"))
	if said.Status != http.StatusConflict || said.APNsID == "" || !strings.Contains(said.Why, "given another token") {
		t.Fatalf("answered %+v", said)
	}
	if k[id].Token != "its-next" {
		t.Fatalf("the token the phone gave was written over: %+v", k[id])
	}
}

// 「[Opus 5.5] A start Apple did not take gives its name back only while it is that start.」
func TestAStartAppleDidNotTakeDoesNotEndOneMadeAnewMeanwhile(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	id := caller + "/garden"
	a.no = &refused{Status: http.StatusBadRequest, Reason: "BadDeviceToken"}
	a.seen = func() {
		a.seen = nil
		k[id] = &activity{ID: id, Start: "anew", Sent: true, Token: "its-own"}
	}
	_, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if k[id].Start != "anew" || k[id].Ended {
		t.Fatalf("the start made anew was ended: %+v", k[id])
	}
}

// 「[Opus 5.5] An update read before an End kept its send at 10 does not write it away: the End's send stays kept.」
func TestAnUpdateDoesNotWriteAwayASendAtTenAnEndKeptMeanwhile(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	a.seen = func() {
		a.seen = nil
		if took, err := s.store.urgent(context.Background(), id, k[id].Start, len(k[id].Urgent), k[id].Sends, clock.t.Unix()+1); err != nil || !took {
			t.Fatalf("the End's send at 10 was not kept: %v %v", took, err)
		}
	}
	urgent := len(k[id].Urgent)
	said := s.ask(context.Background(), caller, update("garden"))
	if said.Status != http.StatusConflict || said.APNsID == "" || !strings.Contains(said.Why, "sent at 10 by an End") {
		t.Fatalf("answered %+v", said)
	}
	if len(k[id].Urgent) != urgent+1 {
		t.Fatalf("the End's send at 10 was written away: %v", k[id].Urgent)
	}
}

// 「[Opus 5.5] Where no token is kept, a Gone token a caller gave ends the activity only while the phone has given」
// 「[Opus 5.5] none: one the phone gave while Apple was told is the activity's, and it goes on.」
func TestAGoneTokenWithNoneKeptDoesNotEndATokenThePhoneGaveMeanwhile(t *testing.T) {
	s, k, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.ask(context.Background(), "caller", start("garden"))
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	a.seen = func() {
		a.seen = nil
		k["caller/garden"].Token = "the-phones"
	}
	said := s.ask(context.Background(), "caller", update("garden"))
	if said.Status != http.StatusBadGateway || k["caller/garden"].Ended || k["caller/garden"].Token != "the-phones" {
		t.Fatalf("answered %+v, kept %+v", said, k["caller/garden"])
	}
}

// 「[Opus 5.5] Two Ends keep a send at 10 each; the first is given back, and the second is still found and given」
// 「[Opus 5.5] back where it moved to.」
func TestASendAtTenIsGivenBackWhereverItMovedTo(t *testing.T) {
	k, ctx := kept{"c/g": &activity{ID: "c/g", Start: "s1"}}, context.Background()
	for i, at := range []int64{100, 101} {
		if took, err := k.urgent(ctx, "c/g", "s1", i, int64(i), at); err != nil || !took {
			t.Fatalf("send %d was not kept: %v %v", at, took, err)
		}
	}
	for _, at := range []int64{100, 101} {
		if given, err := k.unurgent(ctx, "c/g", "s1", at); err != nil || !given {
			t.Fatalf("send %d was not given back: %v %v, kept %v", at, given, err, k["c/g"].Urgent)
		}
	}
	if len(k["c/g"].Urgent) != 0 || k["c/g"].Sends != 4 {
		t.Fatalf("kept %v at %d", k["c/g"].Urgent, k["c/g"].Sends)
	}
}

// 「[Opus 5.5] An update that read the sends at 10 before one was kept and another given back, leaving as many as」
// 「[Opus 5.5] it read, does not write over them.」
func TestAnUpdateFindsSendsAtTenChangedThoughAsManyAsItRead(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	a.seen = func() {
		a.seen = nil
		ctx := context.Background()
		for _, at := range []int64{clock.t.Unix() + 1, clock.t.Unix() + 2} {
			if took, err := s.store.urgent(ctx, id, k[id].Start, len(k[id].Urgent), k[id].Sends, at); err != nil || !took {
				t.Fatalf("an End's send at 10 was not kept: %v %v", took, err)
			}
		}
		if given, err := s.store.unurgent(ctx, id, k[id].Start, clock.t.Unix()+1); err != nil || !given {
			t.Fatalf("the first End's send at 10 was not given back: %v %v", given, err)
		}
	}
	urgent := len(k[id].Urgent)
	said := s.ask(context.Background(), caller, update("garden"))
	if said.Status != http.StatusConflict || !strings.Contains(said.Why, "sent at 10 by an End") {
		t.Fatalf("answered %+v", said)
	}
	if len(k[id].Urgent) != urgent+1 || k[id].Urgent[len(k[id].Urgent)-1] != clock.t.Unix()+2 {
		t.Fatalf("the second End's send at 10 was written over: %v", k[id].Urgent)
	}
}

// 「[Opus 5.5] A send at 10 that is not found to give back is said in the refusal, not let go.」
func TestASendAtTenNotFoundToGiveBackIsSaid(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	k[id].Urgent = nil
	a.no = &refused{Status: 400, Reason: "BadPriority"}
	a.seen = func() {
		a.seen = nil
		k[id].Urgent = nil
	}
	_, err := calls.End(context.Background(), ending(t, "garden"))
	made := refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !strings.Contains(made.Why(), "was not found to give back") {
		t.Fatalf("it says %q", made.Why())
	}
}

// 「[Opus 5.5] An update at 10 kept after an End read, taking the hour's last send at 10, leaves the End at 5.」
func TestAnEndAfterAnUpdateTookTheHoursLastSendAtTenGoesAtFive(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	k[id].Urgent = nil
	for range s.rules.MaxUrgentPerHour - 1 {
		k[id].Urgent = append(k[id].Urgent, clock.t.Unix())
	}
	once := true
	s.store = racing{kept: k, after: func() {
		if !once {
			return
		}
		once = false
		urgent := update("garden")
		urgent.Priority = 10
		if said := s.ask(context.Background(), caller, urgent); said.Status != http.StatusOK {
			t.Fatalf("the update at 10 was answered %+v", said)
		}
	}}
	if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
		t.Fatal(err)
	}
	if got := a.told[len(a.told)-1].Priority; got != 5 || len(k[id].Urgent) != s.rules.MaxUrgentPerHour {
		t.Fatalf("the end went at %d, with %d sends at 10 kept", got, len(k[id].Urgent))
	}
}

// 「[Opus 5.5] An update read before an End took the hour's last send at 10 is not sent at 10 after it.」
func TestAnUpdateAtTenAfterAnEndTookTheHoursLastIsNotSent(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	k[id].Urgent = nil
	for range s.rules.MaxUrgentPerHour - 1 {
		k[id].Urgent = append(k[id].Urgent, clock.t.Unix())
	}
	told := len(a.told)
	s.store = racing{kept: k, after: func() {
		k[id].Urgent = append(k[id].Urgent, clock.t.Unix())
		k[id].Sends++
	}}
	urgent := update("garden")
	urgent.Priority = 10
	said := s.ask(context.Background(), caller, urgent)
	if said.Status != http.StatusConflict || len(a.told) != told || len(k[id].Urgent) != s.rules.MaxUrgentPerHour {
		t.Fatalf("answered %+v, Apple told %d times, %d sends at 10 kept", said, len(a.told)-told, len(k[id].Urgent))
	}
}

// 「[Opus 5.5] An update at 10 Apple did not take gives its send at 10 back.」
func TestAnUpdateAtTenAppleDidNotTakeGivesItsSendBack(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	k[id].Urgent = nil
	a.no = &refused{Status: 400, Reason: "BadPriority"}
	urgent := update("garden")
	urgent.Priority = 10
	if said := s.ask(context.Background(), caller, urgent); said.Status != http.StatusBadGateway || len(k[id].Urgent) != 0 {
		t.Fatalf("answered %+v, %v sends at 10 kept", said, k[id].Urgent)
	}
}

// "A token that arrives for an activity already over ends it on the phone."
// 「[Opus 5.5] Over before the phone said its token, the start is over when the token comes: it is ended on the phone.」
func TestATokenThatComesAfterItsStartEndedEndsItOnThePhone(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	started, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	if err != nil {
		t.Fatalf("it was not started: %v", err)
	}
	clock.t = clock.t.Add(time.Duration(s.rules.MaxHours)*time.Hour + time.Minute)
	if err := s.endOverdue(context.Background()); err != nil || !k[caller+"/garden"].Ended || len(a.told) != 1 {
		t.Fatalf("past its hours it was not over: %v, %+v, Apple told %+v", err, k[caller+"/garden"], a.told)
	}
	if said := s.hear(context.Background(), heard{Phone: "phone", Activity: started.GetStart(), Token: "came-late"}); said.Status != http.StatusOK {
		t.Fatalf("the late token was answered %+v", said)
	}
	if kept := k[caller+"/garden"]; kept.Token == "came-late" {
		t.Fatalf("the late token was kept on the ended start: %+v", kept)
	}
	told := len(a.told)
	if err := s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.told) != told+1 || a.told[told].Token != "came-late" || a.told[told].Event != eventEnd || a.told[told].Dismissal != clock.now().Unix() {
		t.Fatalf("Apple was told %+v", a.told[told:])
	}
}
