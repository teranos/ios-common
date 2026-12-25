package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

func feeding(t *testing.T, name, fed string) *rnsv1.FeedRequest {
	t.Helper()
	says, err := structpb.NewStruct(map[string]any{"createSurface": map[string]any{"surfaceId": "main", "says": fed}})
	if err != nil {
		t.Fatal(err)
	}
	return &rnsv1.FeedRequest{Activity: name, Name: fed, A2Ui: []*structpb.Struct{says}}
}

// 「[Opus 5.5] says is what Apple was told to display, as the feed named it.」
func says(t *testing.T, state json.RawMessage) string {
	t.Helper()
	var shown struct {
		A2UI []map[string]map[string]any `json:"a2ui"`
	}
	if err := json.Unmarshal(state, &shown); err != nil || len(shown.A2UI) == 0 {
		t.Fatalf("what was displayed is %s: %v", state, err)
	}
	said, _ := shown.A2UI[0]["createSurface"]["says"].(string)
	return said
}

// "you need to give it at least 6 seconds, before you decide to start the 1st feed"
func TestTheFirstFeedIsDisplayedSixSecondsAfterTheStart(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	clock.t = clock.t.Add(time.Second)
	var told time.Time
	a.seen = func() { told = clock.t }
	said, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Unix(1_800_000_006, 0); told != want || !said.GetAt().AsTime().Equal(want) {
		t.Fatalf("Apple was told at %s, and it answered %s", told, said.GetAt().AsTime())
	}
	last := a.told[len(a.told)-1]
	if last.Event != eventUpdate || last.Token != "its-own" || says(t, last.State) != "building" {
		t.Fatalf("Apple was told %+v", last)
	}
	if k[id].Put != told.UnixMilli() || says(t, k[id].State) != "building" || k[id].Queued != "" || k[id].Sending != "" {
		t.Fatalf("kept %+v", k[id])
	}
}

// "and another 6 sec before you put something else on it,"
func TestAFeedIsDisplayedSixSecondsAfterTheFeedBefore(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	clock.t = clock.t.Add(10 * time.Second)
	var told []time.Time
	a.seen = func() { told = append(told, clock.t) }
	for _, fed := range []string{"building", "testing"} {
		if _, err := calls.Feed(context.Background(), feeding(t, "garden", fed)); err != nil {
			t.Fatal(err)
		}
	}
	if len(told) != 2 || told[0] != time.Unix(1_800_000_010, 0) || told[1] != time.Unix(1_800_000_016, 0) {
		t.Fatalf("Apple was told at %v", told)
	}
}

// "and a feed has a queue of 1"
// 「[Fable 5.2] A feed that comes early waits; a newer feed takes its place.」
func TestANewerFeedTakesTheWaitingFeedsPlace(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	told := len(a.told)
	waits := s.wait
	var newer error
	s.wait = func(ctx context.Context, d time.Duration) error {
		s.wait = waits
		_, newer = calls.Feed(context.Background(), feeding(t, "garden", "testing"))
		return waits(ctx, d)
	}
	_, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	refusedWith(t, err, connect.CodeAborted, rnsv1.Reason_REASON_REPLACED)
	if newer != nil {
		t.Fatalf("the newer feed was not displayed: %v", newer)
	}
	if len(a.told) != told+1 || says(t, a.told[told].State) != "testing" || k[caller+"/garden"].Queued != "" {
		t.Fatalf("Apple was told %d times, the last %+v; kept %+v", len(a.told)-told, a.told[len(a.told)-1], k[caller+"/garden"])
	}
}

// 「[Fable 5.2] The call is held until the feed is displayed or will never be.」
func TestAFeedWaitingWhileTheActivityEndsIsNeverDisplayed(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	told := len(a.told)
	waits := s.wait
	s.wait = func(ctx context.Context, d time.Duration) error {
		s.wait = waits
		if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
			t.Fatalf("it was not ended: %v", err)
		}
		return waits(ctx, d)
	}
	_, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
	if len(a.told) != told+1 || a.told[told].Event != eventEnd || k[caller+"/garden"].Queued != "" {
		t.Fatalf("Apple was told %+v; kept %+v", a.told[told:], k[caller+"/garden"])
	}
}

// 「[Opus 5.5] A feed whose call runs out while it waits leaves the queue: it is never displayed after.」
func TestAFeedWhoseCallRunsOutLeavesTheQueue(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	told := len(a.told)
	s.wait = func(context.Context, time.Duration) error { return context.DeadlineExceeded }
	_, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	if len(a.told) != told || k[caller+"/garden"].Queued != "" {
		t.Fatalf("Apple was told %d times; kept %+v", len(a.told)-told, k[caller+"/garden"])
	}
}

// 「[Opus 5.5] What Apple did not take changed nothing: the next feed counts its 6 seconds from what was displayed.」
func TestAFeedAppleDidNotTakeChangesNothing(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	k[id].Urgent = nil
	was := *k[id]
	clock.t = clock.t.Add(10 * time.Second)
	a.no = &refused{Status: 400, Reason: "BadPriority"}
	_, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if k[id].Put != was.Put || string(k[id].State) != string(was.State) || k[id].Sending != "" || k[id].Queued != "" || len(k[id].Urgent) != 0 {
		t.Fatalf("kept %+v", k[id])
	}
	a.no = nil
	var told time.Time
	a.seen = func() { told = clock.t }
	if _, err := calls.Feed(context.Background(), feeding(t, "garden", "testing")); err != nil || told != time.Unix(1_800_000_010, 0) {
		t.Fatalf("the next feed was told at %s: %v", told, err)
	}
}

// 「[Fable 5.2] End takes the activity off the phone. An update on its way is displayed first.」
func TestAnEndWaitsForAFeedOnItsWay(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	k[id].Sending, k[id].SendingAt = "on-its-way", clock.t.UnixMilli()
	told := len(a.told)
	waited := 0
	s.wait = func(context.Context, time.Duration) error {
		waited++
		if len(a.told) != told {
			t.Fatalf("Apple was told the end while a feed was on its way")
		}
		k[id].Sending = ""
		return nil
	}
	if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
		t.Fatal(err)
	}
	if waited != 1 || len(a.told) != told+1 || a.told[told].Event != eventEnd {
		t.Fatalf("waited %d times, and Apple was told %+v", waited, a.told[told:])
	}
}

// 「[Opus 5.5] A feed on its way longer than a call is held was cut off: nothing waits for it.」
func TestNothingWaitsForAFeedCutOffOnItsWay(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	clock.t = clock.t.Add(time.Minute)
	k[id].Sending, k[id].SendingAt = "cut-off", clock.t.Add(-onItsWayAtMost).UnixMilli()
	s.wait = func(context.Context, time.Duration) error {
		t.Fatalf("it waited for a feed cut off on its way")
		return nil
	}
	if _, err := calls.Feed(context.Background(), feeding(t, "garden", "building")); err != nil {
		t.Fatal(err)
	}
	if _, err := calls.End(context.Background(), ending(t, "garden")); err != nil {
		t.Fatal(err)
	}
	if a.told[len(a.told)-1].Event != eventEnd {
		t.Fatalf("Apple was told %+v", a.told)
	}
}

// 「[Fable 5.2] Until it is said, the activity cannot be fed, asked or ended.」
func TestAFeedIsRefusedWhatItIsNotGiven(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	_, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED)
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatal(err)
	}
	waits := s.wait
	runsOut(s, 40)
	_, err = calls.Feed(context.Background(), feeding(t, "garden", "building"))
	refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	s.wait = waits
	unnamed := feeding(t, "garden", "building")
	unnamed.Name = ""
	_, err = calls.Feed(context.Background(), unnamed)
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	_, err = calls.Feed(context.Background(), &rnsv1.FeedRequest{Activity: "garden", Name: "building"})
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	if len(a.told) != 1 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

// 「[Opus 5.5] Fed right after the start, before the phone said the activity's own token: the token comes in the」
// 「[Opus 5.5] first feed's 6 seconds, and the feed waits for it.」
func TestAFeedRightAfterTheStartWaitsForTheActivitysToken(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	started, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	if err != nil {
		t.Fatal(err)
	}
	waits := s.wait
	s.wait = func(ctx context.Context, d time.Duration) error {
		if clock.t.After(time.Unix(1_800_000_002, 0)) && k[caller+"/garden"].Token == "" {
			if said := s.hear(ctx, heard{Phone: "phone", Activity: started.GetStart(), Token: "its-own"}); said.Status != http.StatusOK {
				t.Fatalf("the phone was answered %+v", said)
			}
		}
		return waits(ctx, d)
	}
	var told time.Time
	a.seen = func() { told = clock.t }
	if _, err := calls.Feed(context.Background(), feeding(t, "garden", "building")); err != nil {
		t.Fatal(err)
	}
	if want := time.Unix(1_800_000_006, 0); told != want || a.told[len(a.told)-1].Token != "its-own" {
		t.Fatalf("Apple was told at %s, with %+v", told, a.told[len(a.told)-1])
	}
}

// 「[Opus 5.5] A token never said within the call's time: the feed is refused as again, saying the token is why.」
func TestAFeedWhoseTokenNeverCameSaysSo(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatal(err)
	}
	runsOut(s, 40)
	_, err := calls.Feed(context.Background(), feeding(t, "garden", "building"))
	made := refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN)
	if whole, _ := json.Marshal(made); !strings.Contains(string(whole), "has not said the activity's own token yet, and the call's time ran out waiting for it") {
		t.Fatalf("refused %s", whole)
	}
}

// 「[Opus 5.5] runsOut ends the call's time on the service's side after waits waits, as the Lambda's timeout would.」
func runsOut(s *service, waits int) {
	wait, n := s.wait, 0
	s.wait = func(ctx context.Context, d time.Duration) error {
		if n++; n > waits {
			return context.DeadlineExceeded
		}
		return wait(ctx, d)
	}
}
