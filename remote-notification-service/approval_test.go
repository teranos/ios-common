package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAProposalFollowingAnAnswerBreaksTheFiveMinutesSixTimesAtMost(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	start := asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	named := "caller/Perf#" + k["caller/Perf"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	press := func(option, proposal string) answer {
		return s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn(option, proposal)})
	}
	proposes(t, s, "Perf", "p0")
	if said := press("no", "p0"); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	// 「[Opus 5.5] An update that asks nothing lets the answer stand.」
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Feed: "f", State: []byte(`{"waits":"fed"}`), Priority: 5}); said.Status != http.StatusOK || k["caller/Perf"].Chose != "no" {
		t.Fatalf("a feed after the answer was answered %+v, and the answer is %q", said, k["caller/Perf"].Chose)
	}
	for n := 1; n <= followUps; n++ {
		now = now.Add(4 * time.Minute)
		closes := k["caller/Perf"].Closes
		if n > 1 {
			if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Feed: "f", State: []byte(`{"waits":"proposes"}`), Priority: 5}); said.Status != http.StatusOK {
				t.Fatalf("the proposal before follow-up %d was answered %+v", n, said)
			}
		}
		proposal, before := "p"+string(rune('0'+n)), "p"+string(rune('0'+n-1))
		if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Asks: true, Of: "f", Proposal: proposal, State: []byte(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusOK {
			t.Fatalf("follow-up %d was answered %+v", n, said)
		}
		if got := k["caller/Perf"]; got.Proposal != proposal || got.Answered != before || got.Stalls != n || got.Closes != closes {
			t.Fatalf("follow-up %d is not the one asked, or moved its five minutes: %+v", n, got)
		}
		if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventAnswer}); said.Proposal != before {
			t.Fatalf("the answer read during follow-up %d is to %q", n, said.Proposal)
		}
		option := []string{"yes", "no"}[n%2]
		if said := press(option, proposal); said.Status != http.StatusOK || k["caller/Perf"].Chose != option || k["caller/Perf"].Closes != now.Add(stays).Unix() {
			t.Fatalf("the answer to follow-up %d was answered %+v, and the start is %+v", n, said, k["caller/Perf"])
		}
	}
	now = now.Add(time.Minute)
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Feed: "f", State: []byte(`{"waits":"proposes"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the proposal before a seventh follow-up was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Asks: true, Of: "f", Proposal: "p7", State: []byte(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusTooManyRequests {
		t.Fatalf("a seventh follow-up was answered %+v", said)
	}
}

func TestAFollowUpUnansweredClosesWithTheFiveMinutesItWasAskedIn(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	start := asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	named := "caller/Perf#" + k["caller/Perf"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	proposes(t, s, "Perf", "p0")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("no", "p0")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	now = now.Add(time.Minute)
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Feed: "f", State: []byte(`{"waits":"proposes"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the proposal was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Asks: true, Of: "f", Proposal: "p1", State: []byte(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the follow-up was answered %+v", said)
	}
	now = now.Add(4 * time.Minute)
	if err := s.endOverdue(ctx); err != nil || !k["caller/Perf"].Ended {
		t.Fatalf("the unanswered follow-up was not closed with its five minutes: %v, %+v", err, k["caller/Perf"])
	}
}

func TestAnApprovalAsksOfAFeedDisplayed(t *testing.T) {
	s, _, _, named := paced(t)
	ctx := context.Background()
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "p1"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusPreconditionFailed {
		t.Fatalf("an approval with no feed before it was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK {
		t.Fatalf("the approval was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusLocked {
		t.Fatalf("a feed over the approval asked was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("no", "p1")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	asks.Proposal = "p2"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusPreconditionFailed {
		t.Fatalf("a follow-up with no feed after the answer was answered %+v", said)
	}
}

// "like a deny can be followed up by a different proposal"
func TestAPressOnAProposalBeforeIsNeverTheAnswerToTheOneAskedNow(t *testing.T) {
	s, k, _, named := paced(t)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("no", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press on A was answered %+v", said)
	}
	proposes(t, s, "garden", "B")
	// 「[Opus 5.5] A press on A said again, late, and another option on A: neither is B's answer.」
	for _, late := range []json.RawMessage{pressOn("yes", "A"), pressOn("no", "A")} {
		if s.hear(ctx, heard{Phone: "phone", Activity: named, Action: late}); k["caller/garden"].Answered != "A" || k["caller/garden"].Chose != "no" {
			t.Fatalf("a late press on A was kept for B: %+v", k["caller/garden"])
		}
	}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventAnswer}); said.Proposal != "A" {
		t.Fatalf("the answer read while B is asked is to %q", said.Proposal)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "B")}); said.Status != http.StatusOK || k["caller/garden"].Answered != "B" {
		t.Fatalf("the press on B was answered %+v: %+v", said, k["caller/garden"])
	}
}

func TestAFollowUpAppleRefusedLeavesTheAnswerBeforeIt(t *testing.T) {
	s, k, _, named := paced(t)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("no", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	was := *k["caller/garden"]
	s.apple.(*apple).no = &refused{Status: http.StatusBadRequest, Reason: "BadDeviceToken"}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventUpdate, Asks: true, Of: "f", Proposal: "B", State: json.RawMessage(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusBadGateway {
		t.Fatalf("the follow-up Apple refused was answered %+v", said)
	}
	got := k["caller/garden"]
	if got.Proposal != "A" || got.Answered != "A" || got.Chose != "no" || got.Stalls != was.Stalls || !got.Fed || got.Put != was.Put {
		t.Fatalf("the follow-up Apple refused changed what stood: %+v, was %+v", got, was)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventAnswer}); said.Proposal != "A" || said.Answer == nil {
		t.Fatalf("the answer before it was read as %+v", said)
	}
}

func TestOneApprovalIsAskedAtATimeAndAskedOnce(t *testing.T) {
	s, _, _, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	told := len(a.told)
	again := asked{Activity: "garden", Event: eventUpdate, Asks: true, Of: "f", Proposal: "A", State: json.RawMessage(`{"waits":"asks"}`), Priority: 5}
	if said := s.ask(ctx, "caller", again); said.Status != http.StatusOK || len(a.told) != told {
		t.Fatalf("A asked again was answered %+v, and Apple told %d more times", said, len(a.told)-told)
	}
	other := again
	other.Proposal = "B"
	if said := s.ask(ctx, "caller", other); said.Status != http.StatusConflict || len(a.told) != told {
		t.Fatalf("B asked while A is unanswered was answered %+v", said)
	}
}

func TestAnApprovalOverItsUrgentSendsLeavesNothingAsked(t *testing.T) {
	s, k, _, _ := paced(t)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	now := s.now().Unix()
	k["caller/garden"].Urgent = []int64{now, now, now, now}
	before := *k["caller/garden"]
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.Priority = true, "A", 10
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusTooManyRequests {
		t.Fatalf("an approval over its urgent sends was answered %+v", said)
	}
	if got := k["caller/garden"]; got.Proposal != before.Proposal || !got.Fed || got.Put != before.Put {
		t.Fatalf("an approval refused for its urgent sends left %+v", got)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("a feed after the refused approval was answered %+v", said)
	}
}

func TestAnApprovalWaitingPastItsTimeIsNotAsked(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	ctx := context.Background()
	first := start("garden")
	first.Ends = clock.t.Add(10 * time.Second).Unix()
	if said := s.ask(ctx, "caller", first); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/garden#" + k["caller/garden"].Start, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	told := len(a.told)
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "A"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusConflict || len(a.told) != told {
		t.Fatalf("an approval whose slot came past its time was answered %+v", said)
	}
}

func TestAnApprovalIsNotHeldByAQueuedPlaceLeftBehind(t *testing.T) {
	s, k, clock, _ := paced(t)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	k["caller/garden"].Queued, k["caller/garden"].QueuedAt = "left0behind00000", clock.t.Add(-queueLives).UnixMilli()
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "A"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK {
		t.Fatalf("an approval after a place left behind was answered %+v", said)
	}
}

func TestAnApprovalAsksOfTheFeedDisplayed(t *testing.T) {
	s, _, _, _ := paced(t)
	ctx := context.Background()
	shown := update("garden")
	shown.Feed = "second"
	if said := s.ask(ctx, "caller", shown); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.Of = true, "A", "first"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusConflict || said.Shown != "second" {
		t.Fatalf("an approval of a feed no longer displayed was answered %+v", said)
	}
	asks.Of = "second"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK {
		t.Fatalf("an approval of the feed displayed was answered %+v", said)
	}
}

func TestAFollowUpAnsweredOnThePhoneStandsWhateverAppleSaidBack(t *testing.T) {
	s, k, _, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("no", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press on A was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	a.no = &refused{Status: http.StatusInternalServerError, Reason: "InternalServerError"}
	a.seen = func() {
		a.seen = nil
		if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "B")}); said.Status != http.StatusOK {
			t.Errorf("the press on B as it was sent was answered %+v", said)
		}
	}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventUpdate, Asks: true, Of: "f", Proposal: "B", State: json.RawMessage(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusBadGateway {
		t.Fatalf("B, Apple's answer lost, was answered %+v", said)
	}
	a.no = nil
	if got := k["caller/garden"]; got.Proposal != "B" || got.Answered != "B" {
		t.Fatalf("B, answered on the phone, was given back: %+v", got)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventUpdate, Asks: true, Of: "f", Proposal: "B", State: json.RawMessage(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusOK || !strings.Contains(said.Why, "already") {
		t.Fatalf("B asked again, answered on the phone, was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed after B's answer was answered %+v", said)
	}
}

func TestAnApprovalNeverTakesTheSlotOfAFeedQueuedMeanwhile(t *testing.T) {
	s, k, clock, _ := paced(t)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	race := &racing{kept: k, when: func(a *activity) bool { return a.Proposal != "" && a.Sending != 0 }}
	race.before = func() {
		k.meanwhile("caller/garden", func(a *activity) { a.Queued, a.QueuedAt = "theirs", clock.t.UnixMilli() })
	}
	s.store = race
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "A"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusLocked || k["caller/garden"].Queued != "theirs" || k["caller/garden"].Proposal != "" {
		t.Fatalf("an approval as a feed queued meanwhile was answered %+v, and left %+v", said, k["caller/garden"])
	}
}

func TestAProposalOnItsWayIsNotSaidAskedUntilAppleTookIt(t *testing.T) {
	s, k, _, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "A"
	var retried answer
	a.no = &refused{Status: http.StatusInternalServerError, Reason: "InternalServerError"}
	a.seen = func() {
		a.seen = nil
		retried = s.ask(ctx, "caller", asks)
	}
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusBadGateway || retried.Status != http.StatusServiceUnavailable {
		t.Fatalf("A was answered %+v, its retry on its way %+v", said, retried)
	}
	a.no = nil
	told := len(a.told)
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK || len(a.told) != told+1 || k["caller/garden"].Proposal != "A" {
		t.Fatalf("A asked again once given back was answered %+v: %+v", said, k["caller/garden"])
	}
}

func TestAnApprovalNamesTheFeedItAsksOf(t *testing.T) {
	s, k, _, _ := paced(t)
	ctx := context.Background()
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.Of = true, "A", ""
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusBadRequest {
		t.Fatalf("an approval naming no feed was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the named feed was answered %+v", said)
	}
	unnamed := update("garden")
	unnamed.Feed = ""
	if said := s.ask(ctx, "caller", unnamed); said.Status != http.StatusOK || k["caller/garden"].Shown != "" {
		t.Fatalf("an unnamed feed after it was answered %+v, and left %+v", said, k["caller/garden"])
	}
	asks.Of = "f"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusConflict {
		t.Fatalf("an approval of the feed no longer displayed was answered %+v", said)
	}
}

func TestAnApprovalWaitsForTheFeedOnItsWay(t *testing.T) {
	s, k, _, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	first := update("garden")
	first.Feed = "A"
	if said := s.ask(ctx, "caller", first); said.Status != http.StatusOK {
		t.Fatalf("A was answered %+v", said)
	}
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.Of = true, "P", "A"
	var during answer
	a.seen = func() {
		a.seen = nil
		during = s.ask(ctx, "caller", asks)
	}
	second := update("garden")
	second.Feed = "B"
	if said := s.ask(ctx, "caller", second); said.Status != http.StatusOK || during.Status != http.StatusLocked || k["caller/garden"].Proposal != "" {
		t.Fatalf("B was answered %+v, an approval of A while B was on its way %+v: %+v", said, during, k["caller/garden"])
	}
}

// 「[Opus 5.5] An approval Apple took after the feed that followed its answer never undoes that feed.」
func TestAnApprovalTakenLateNeverUndoesTheFeedAfterItsAnswer(t *testing.T) {
	s, k, _, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	after := update("garden")
	after.Feed = "after"
	var fed answer
	a.seen = func() {
		a.seen = nil
		if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "P")}); said.Status != http.StatusOK {
			t.Errorf("the press as P was sent was answered %+v", said)
		}
		fed = s.ask(ctx, "caller", after)
	}
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "P"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK || fed.Status != http.StatusOK {
		t.Fatalf("P was answered %+v, the feed after its answer %+v", said, fed)
	}
	if got := k["caller/garden"]; got.Shown != "after" || !got.Fed || got.displaying(s.now(), queueLives) {
		t.Fatalf("P, taken after the feed that followed its answer, left %+v", got)
	}
}

// 「[Opus 5.5] A send whose request is gone, Apple's answer never kept: once a request would be over, so is it, and」
// 「[Opus 5.5] its retry sends it again.」
func TestASendLeftOnItsWayIsOverOnceItsRequestWouldBe(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	k.meanwhile("caller/garden", func(r *activity) { r.Sending, r.AskedAt = r.Put+1, r.Put+1 })
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "A"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusServiceUnavailable {
		t.Fatalf("A, on its way, was answered %+v", said)
	}
	clock.sleep(queueLives)
	told := len(a.told)
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK || said.APNsID == "" || len(a.told) != told+1 {
		t.Fatalf("A, its request gone, was answered %+v and Apple told %d more", said, len(a.told)-told)
	}
}

// 「[Opus 5.5] A proposal left on its way by a request that is gone, Apple not known to have taken it, is sent again by」
// 「[Opus 5.5] its retry, and what it displays is kept; one Apple took is never sent twice.」
func TestAProposalLeftUnsettledIsSentAgainAndKept(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.State = true, "A", json.RawMessage(`{"waits":"asks"}`)
	told := len(a.told)
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK || len(a.told) != told {
		t.Fatalf("A, which Apple took, was answered %+v and Apple told %d more", said, len(a.told)-told)
	}
	clock.sleep(between)
	// 「[Opus 5.5] B reserved, and its request gone before what Apple said was kept.」
	k.meanwhile("caller/garden", func(r *activity) {
		r.Proposal, r.Sending, r.AskedAt, r.Put = "B", clock.t.UnixMilli(), clock.t.UnixMilli(), clock.t.UnixMilli()
	})
	retry := asks
	retry.Proposal, retry.State = "B", json.RawMessage(`{"waits":"asks B"}`)
	clock.sleep(queueLives)
	told = len(a.told)
	if said := s.ask(ctx, "caller", retry); said.Status != http.StatusOK || said.APNsID == "" || len(a.told) != told+1 {
		t.Fatalf("B, left unsettled, was answered %+v and Apple told %d more", said, len(a.told)-told)
	}
	if kept := k["caller/garden"]; string(kept.State) != `{"waits":"asks B"}` || kept.Sending != 0 || kept.Took != kept.AskedAt {
		t.Fatalf("B sent again was kept as %+v", kept)
	}
	told = len(a.told)
	if said := s.ask(ctx, "caller", retry); said.Status != http.StatusOK || len(a.told) != told {
		t.Fatalf("B, taken, was answered %+v and Apple told %d more", said, len(a.told)-told)
	}
}

// 「[Opus 5.5] A feed taken before an approval was asked, kept only after, does not stand as displayed since it was asked.」
func TestAFeedKeptAfterAnApprovalAskedIsNotFedSinceIt(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	b := update("garden")
	b.Feed = "B"
	var asked answer
	a.seen = func() {
		a.seen = nil
		clock.sleep(between)
		k.meanwhile("caller/garden", func(r *activity) { r.AskedAt = clock.t.UnixMilli() })
	}
	asked = s.ask(ctx, "caller", b)
	if kept := k["caller/garden"]; asked.Status != http.StatusOK || kept.Fed || kept.Shown == "B" || kept.Took == 0 {
		t.Fatalf("B, taken before an approval was asked and kept after, was answered %+v: %+v", asked, kept)
	}
}
