package main

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"google.golang.org/protobuf/types/known/structpb"
)

func asking(t *testing.T, name, proposal, of string) *rnsv1.AskRequest {
	t.Helper()
	question, err := structpb.NewStruct(map[string]any{"createSurface": map[string]any{"surfaceId": "main", "says": proposal}})
	if err != nil {
		t.Fatal(err)
	}
	return &rnsv1.AskRequest{Activity: name, Proposal: proposal, Of: of, A2Ui: []*structpb.Struct{question}}
}

// 「[Opus 5.5] fedAt feeds the activity name what at the clock's time, at least 6 seconds after what it displayed.」
func fedAt(t *testing.T, calls interface {
	Feed(context.Context, *rnsv1.FeedRequest) (*rnsv1.FeedResponse, error)
}, name, what string) {
	t.Helper()
	if _, err := calls.Feed(context.Background(), feeding(t, name, what)); err != nil {
		t.Fatalf("%s was not fed: %v", what, err)
	}
}

// "same rule for approval, but for an approval a feed needs to have been displayed first."
func TestAProposalIsAskedOfTheFeedDisplayedSixSecondsAfterIt(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	clock.t = clock.t.Add(10 * time.Second)
	fedAt(t, calls, "garden", "K's QNTX exited twice today")
	var told time.Time
	a.seen = func() { told = clock.t }
	said, err := calls.Ask(context.Background(), asking(t, "garden", "Restart K's QNTX now?", "K's QNTX exited twice today"))
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Unix(1_800_000_016, 0); told != want || !said.GetAt().AsTime().Equal(want) {
		t.Fatalf("Apple was told at %s, and it answered %s", told, said.GetAt().AsTime())
	}
	last := a.told[len(a.told)-1]
	if last.Title != "garden asks" || last.Body != "Restart K's QNTX now?" || last.Priority != 10 || says(t, last.State) != "Restart K's QNTX now?" {
		t.Fatalf("Apple was told %+v", last)
	}
	if k[id].Asked != "Restart K's QNTX now?" || k[id].Answered != "" || k[id].Fed != "" || k[id].Sending != "" || k[id].Put != told.UnixMilli() {
		t.Fatalf("kept %+v", k[id])
	}
}

// 「[Fable 5.2] It asks of the feed displayed: a feed was displayed since the last proposal, and it is the one this names.」
func TestAProposalAsksOfTheFeedItNamesDisplayedSinceTheLast(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	told := len(a.told)
	_, err := calls.Ask(context.Background(), asking(t, "garden", "Restart?", "building"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FEED)
	fedAt(t, calls, "garden", "building")
	_, err = calls.Ask(context.Background(), asking(t, "garden", "Restart?", "testing"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANOTHER_FEED)
	if len(a.told) != told+1 || k[caller+"/garden"].Asked != "" {
		t.Fatalf("Apple was told %d times; kept %+v", len(a.told)-told, k[caller+"/garden"])
	}
}

// 「[Fable 5.2] One proposal is asked at a time. The same proposal asked again is the same asking: nothing is sent twice.」
func TestOneProposalIsAskedAtATimeAndAskedOnce(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	fedAt(t, calls, "garden", "building")
	first, err := calls.Ask(context.Background(), asking(t, "garden", "Restart?", "building"))
	if err != nil {
		t.Fatal(err)
	}
	told := len(a.told)
	clock.t = clock.t.Add(time.Minute)
	again, err := calls.Ask(context.Background(), asking(t, "garden", "Restart?", "building"))
	if err != nil || !again.GetAt().AsTime().Equal(first.GetAt().AsTime()) {
		t.Fatalf("asked again at %v, first at %v: %v", again.GetAt().AsTime(), first.GetAt().AsTime(), err)
	}
	_, err = calls.Ask(context.Background(), asking(t, "garden", "Wait instead?", "building"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ASKING)
	// 「[Opus 5.5] A feed would take the question away while it waits for its answer.」
	_, err = calls.Feed(context.Background(), feeding(t, "garden", "testing"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ASKING)
	if len(a.told) != told {
		t.Fatalf("Apple was told %d times more", len(a.told)-told)
	}
}

// "a deny can be followed up by a different proposal"
// "max 6x stall break"
func TestAnAnsweredProposalIsFollowedUpAsOftenAsTheSettingSays(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	s.rules.MaxFollowUps = 1
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	fedAt(t, calls, "garden", "building")
	if _, err := calls.Ask(context.Background(), asking(t, "garden", "Restart?", "building")); err != nil {
		t.Fatal(err)
	}
	k[id].Answered = "no"
	fedAt(t, calls, "garden", "the deploy is at 18:00")
	if _, err := calls.Ask(context.Background(), asking(t, "garden", "Wait instead?", "the deploy is at 18:00")); err != nil {
		t.Fatal(err)
	}
	if k[id].FollowUps != 1 || k[id].Asked != "Wait instead?" || k[id].Answered != "" {
		t.Fatalf("kept %+v", k[id])
	}
	k[id].Answered = "yes"
	fedAt(t, calls, "garden", "waiting")
	_, err := calls.Ask(context.Background(), asking(t, "garden", "And then?", "waiting"))
	refusedWith(t, err, connect.CodeResourceExhausted, rnsv1.Reason_REASON_FOLLOWED_UP)
}

// 「[Fable 5.2] A feed waiting or on its way is displayed first, and the ask waits for it.」
func TestAProposalWaitsForTheFeedOnItsWay(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	id := caller + "/garden"
	clock.t = clock.t.Add(10 * time.Second)
	k[id].Sending, k[id].SendingAt = "on-its-way", clock.t.UnixMilli()
	told := len(a.told)
	waits := s.wait
	s.wait = func(ctx context.Context, d time.Duration) error {
		if k[id].Sending != "" {
			k[id].Sending, k[id].Fed, k[id].Put = "", "building", clock.t.UnixMilli()
		}
		return waits(ctx, d)
	}
	if _, err := calls.Ask(context.Background(), asking(t, "garden", "Restart?", "building")); err != nil {
		t.Fatal(err)
	}
	if len(a.told) != told+1 || k[id].Asked != "Restart?" {
		t.Fatalf("Apple was told %d times; kept %+v", len(a.told)-told, k[id])
	}
}
