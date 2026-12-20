package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestATokenAppleSaysIsGoneEndsTheActivity(t *testing.T) {
	s, k, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.ask(context.Background(), "caller", start("garden"))
	a.no = &refused{Status: http.StatusGone, Reason: "Unregistered", Gone: true}
	said := s.ask(context.Background(), "caller", update("garden"))
	if said.Status != http.StatusBadGateway || said.Apple == nil || !k["caller/garden"].Ended {
		t.Fatalf("answered %+v, kept %+v", said, k["caller/garden"])
	}
}

func TestTheMinuteEndsWhatIsPastItsHours(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	s.ask(context.Background(), "caller", start("reached"))
	s.ask(context.Background(), "caller", update("reached"))
	s.ask(context.Background(), "caller", start("unreached"))
	clock.t = clock.t.Add(4 * time.Hour)
	s.ask(context.Background(), "caller", start("young"))
	clock.t = clock.t.Add(time.Hour)
	a.told = nil
	if err := s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.told) != 1 || a.told[0].Event != eventEnd || a.told[0].Token != "its-own" || a.told[0].Dismissal != clock.t.Unix() {
		t.Fatalf("Apple was told %+v", a.told)
	}
	if !k["caller/reached"].Ended || !k["caller/unreached"].Ended || k["caller/young"].Ended {
		t.Fatalf("kept %+v %+v %+v", k["caller/reached"], k["caller/unreached"], k["caller/young"])
	}
}

func TestAnEndSaidUnansweredNeverHidesAnAnswer(t *testing.T) {
	s, k, _, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	told := len(a.told)
	end := asked{Activity: "garden", Event: eventEnd, Unanswered: true, Proposal: "A", State: json.RawMessage(`{"waits":"gone"}`), Priority: 10}
	// 「[Opus 5.5] Pressed before: nothing is ended, Apple is not told, and the answer comes back with the refusal.」
	if said := s.ask(ctx, "caller", end); said.Status != http.StatusConflict || said.Proposal != "A" || said.Answer == nil || len(a.told) != told || k["caller/garden"].Ended {
		t.Fatalf("the end said unanswered of an answered proposal was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventEnd, Asks: true, Of: "f", Proposal: "A", State: json.RawMessage(`{"waits":"gone"}`), Priority: 10}); said.Status != http.StatusBadRequest {
		t.Fatalf("an end that asks was answered %+v", said)
	}
}

func TestAnEndSaidUnansweredOfAProposalBeforeEndsNothing(t *testing.T) {
	s, k, _, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventEnd, State: json.RawMessage(`{"waits":"gone"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the end was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusOK {
		t.Fatalf("the start anew was answered %+v", said)
	}
	named = "caller/garden#" + k["caller/garden"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	proposes(t, s, "garden", "B")
	told := len(a.told)
	late := asked{Activity: "garden", Event: eventEnd, Unanswered: true, Proposal: "A", State: json.RawMessage(`{"waits":"gone"}`), Priority: 5}
	if said := s.ask(ctx, "caller", late); said.Status != http.StatusConflict || len(a.told) != told || k["caller/garden"].Ended || k["caller/garden"].Closing != "" {
		t.Fatalf("a late end of A was answered %+v, and left %+v", said, k["caller/garden"])
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "B")}); said.Status != http.StatusOK {
		t.Fatalf("the press on B after it was answered %+v", said)
	}
}

func TestAnEndOverItsUrgentSendsClosesNothing(t *testing.T) {
	s, k, _, named := paced(t)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	now := s.now().Unix()
	k["caller/garden"].Urgent = []int64{now, now, now, now}
	closes := k["caller/garden"].Closes
	end := asked{Activity: "garden", Event: eventEnd, Unanswered: true, Proposal: "A", State: json.RawMessage(`{"waits":"gone"}`), Priority: 10}
	if said := s.ask(ctx, "caller", end); said.Status != http.StatusTooManyRequests || k["caller/garden"].Closes != closes || k["caller/garden"].Closing != "" {
		t.Fatalf("an end over its urgent sends was answered %+v, and left %+v", said, k["caller/garden"])
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press after the refused end was answered %+v", said)
	}
}

func TestTheScheduleNeverEndsWhatAPressGaveMoreTime(t *testing.T) {
	s, k, clock, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	stale := *k["caller/garden"]
	stale.Closes = clock.t.Unix() - 1
	told := len(a.told)
	if closed, err := s.close(ctx, &stale, clock.t); closed || err != nil || len(a.told) != told || k["caller/garden"].Ended {
		t.Fatalf("closed %v, %v, as read before the press: %+v", closed, err, k["caller/garden"])
	}
}

// 「[Opus 5.5] The schedule never ends an activity over an update on its way: it ends it once that is displayed.」
func TestTheScheduleWaitsForAnUpdateOnItsWay(t *testing.T) {
	s, k, clock, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	var during error
	var ending answer
	clock.sleep(stays - time.Second)
	a.seen = func() {
		a.seen = nil
		clock.sleep(2 * time.Second)
		during = s.endOverdue(ctx)
		ending = s.ask(ctx, "caller", asked{Activity: "garden", Event: eventEnd, State: json.RawMessage(`{"waits":"gone"}`), Priority: 5})
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK || during != nil || ending.Status != http.StatusConflict || k["caller/garden"].Ended {
		t.Fatalf("the feed was answered %+v; while it was on its way the schedule said %v and an end %+v: %+v", said, during, ending, k["caller/garden"])
	}
	if err := s.endOverdue(ctx); err != nil || !k["caller/garden"].Ended {
		t.Fatalf("once displayed, the schedule said %v: %+v", err, k["caller/garden"])
	}
}

// 「[Opus 5.5] An end said while an update is on its way follows it, never overtakes it.」
func TestAnEndFollowsAnUpdateOnItsWay(t *testing.T) {
	s, k, _, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	end := asked{Activity: "garden", Event: eventEnd, State: json.RawMessage(`{"waits":"gone"}`), Priority: 5}
	var ending answer
	told := 0
	a.seen = func() {
		a.seen = nil
		told = len(a.told)
		ending = s.ask(ctx, "caller", end)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK || ending.Status != http.StatusLocked || len(a.told) != told || k["caller/garden"].Ended {
		t.Fatalf("the feed was answered %+v, an end while it was on its way %+v: %+v", said, ending, k["caller/garden"])
	}
	if said := s.ask(ctx, "caller", end); said.Status != http.StatusOK || !k["caller/garden"].Ended {
		t.Fatalf("the end once the feed was displayed was answered %+v", said)
	}
}

// 「[Opus 5.5] An end read again after another ended the start and started anew ends nothing: it was of the start before.」
func TestAnEndNeverEndsTheStartThatReplacedTheOneItRead(t *testing.T) {
	s, k, _, _ := paced(t)
	ctx := context.Background()
	end := asked{Activity: "garden", Event: eventEnd, State: json.RawMessage(`{"waits":"gone"}`), Priority: 5}
	var meanwhile, again answer
	race := &racing{kept: k, when: func(a *activity) bool { return a.Closing == "end" }}
	race.before = func() {
		meanwhile = s.ask(ctx, "caller", end)
		again = s.ask(ctx, "caller", start("garden"))
	}
	s.store = race
	said := s.ask(ctx, "caller", end)
	if meanwhile.Status != http.StatusOK || again.Status != http.StatusOK {
		t.Fatalf("meanwhile the end was answered %+v and the start anew %+v", meanwhile, again)
	}
	if said.Status != http.StatusConflict || k["caller/garden"].Ended || k["caller/garden"].Closing != "" {
		t.Fatalf("the end read before was answered %+v: %+v", said, k["caller/garden"])
	}
}
