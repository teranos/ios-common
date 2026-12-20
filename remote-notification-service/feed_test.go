package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAnActivityPastItsHoursTakesNoUpdate(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	s.ask(context.Background(), "caller", start("garden"))
	clock.t = clock.t.Add(5 * time.Hour)
	said := s.ask(context.Background(), "caller", update("garden"))
	if said.Status != http.StatusConflict || len(a.told) != 1 {
		t.Fatalf("answered %+v, Apple told %d times", said, len(a.told))
	}
}

func TestPriorityTenIsCountedAnHourAndFiveIsNot(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	s.ask(context.Background(), "caller", start("garden"))
	quiet := update("garden")
	for range 10 {
		if said := s.ask(context.Background(), "caller", quiet); said.Status != http.StatusOK {
			t.Fatalf("priority 5 answered %+v", said)
		}
	}
	loud := update("garden")
	loud.Priority = 10
	for i := range 3 {
		if said := s.ask(context.Background(), "caller", loud); said.Status != http.StatusOK {
			t.Fatalf("priority 10 number %d answered %+v", i+2, said)
		}
	}
	if said := s.ask(context.Background(), "caller", loud); said.Status != http.StatusTooManyRequests {
		t.Fatalf("a fifth priority 10 in the hour answered %+v", said)
	}
	clock.t = clock.t.Add(time.Hour + time.Second)
	if said := s.ask(context.Background(), "caller", loud); said.Status != http.StatusOK {
		t.Fatalf("priority 10 an hour later answered %+v", said)
	}
}

func TestTooMuchIsRefusedBeforeApple(t *testing.T) {
	s, _, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	big := start("garden")
	big.State = json.RawMessage(`{"say":"` + strings.Repeat("x", atMost) + `"}`)
	if said := s.ask(context.Background(), "caller", big); said.Status != http.StatusRequestEntityTooLarge || len(a.told) != 0 {
		t.Fatalf("answered %+v, Apple told %d times", said, len(a.told))
	}
}

func TestAnUpdateInFlightNeverWritesOverAPress(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	named := "caller/Perf#" + k["caller/Perf"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Feed: "f", State: []byte(`{"waits":"proposes"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the feed was answered %+v", said)
	}
	press := pressOn("yes", "p1")
	// 「[Opus 5.5] The press is kept while Apple is told the approval.」
	a.seen = func() {
		if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: press}); said.Status != http.StatusOK {
			t.Fatalf("the press was answered %+v", said)
		}
	}
	said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Asks: true, Of: "f", Proposal: "p1", State: []byte(`{"waits":2}`), Priority: 5})
	if said.Status != http.StatusOK || said.APNsID == "" {
		t.Fatalf("the update the press came during was answered %+v", said)
	}
	if got := k["caller/Perf"]; string(got.Answer) != string(press) || got.Ended || string(got.State) != `{"waits":2}` {
		t.Fatalf("the press or the update was lost: %+v", got)
	}
}

func TestAnUpdateOfAnEarlierStartNeverWritesOverTheNext(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	start := asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	first := "caller/Perf#" + k["caller/Perf"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: first, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	// 「[Opus 5.5] While Apple is told the update of the first start, it is ended and the next one made.」
	var next string
	a.seen = func() {
		a.seen = nil
		k["caller/Perf"].Ended = true
		if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
			t.Fatalf("the next start was answered %+v", said)
		}
		next = k["caller/Perf"].Start
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, State: []byte(`{"waits":2}`), Priority: 5}); said.Status != http.StatusConflict {
		t.Fatalf("the update of the earlier start was answered %+v", said)
	}
	if got := k["caller/Perf"]; got.Start != next || got.Ended {
		t.Fatalf("the next start was written over: %+v", got)
	}
}

func TestAnUpdateInFlightNeverUndoesAnEnd(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	start := asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/Perf#" + k["caller/Perf"].Start, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	// 「[Opus 5.5] While Apple is told the update, the start is ended.」
	a.seen = func() {
		a.seen = nil
		ended := *k["caller/Perf"]
		ended.Ended = true
		k["caller/Perf"] = &ended
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, State: []byte(`{"waits":2}`), Priority: 5}); said.Status != http.StatusConflict {
		t.Fatalf("the update the end overtook was answered %+v", said)
	}
	if !k["caller/Perf"].Ended {
		t.Fatalf("the end was undone: %+v", k["caller/Perf"])
	}
}

func TestAnUpdateInFlightKeepsATokenThePhoneGaveMeanwhile(t *testing.T) {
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
	// 「[Opus 5.5] While Apple is told the update, the phone gives a newer token.」
	a.seen = func() {
		a.seen = nil
		if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "newer"}); said.Status != http.StatusOK {
			t.Fatalf("the newer token was answered %+v", said)
		}
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, State: []byte(`{"waits":2}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the update was answered %+v", said)
	}
	if got := k["caller/Perf"]; got.Token != "newer" || string(got.State) != `{"waits":2}` {
		t.Fatalf("the newer token or the update was lost: %+v", got)
	}
}

func TestATokenTheCallerGivesNeverReplacesOneThePhoneGaveMeanwhile(t *testing.T) {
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
	update := asked{Activity: "Perf", Event: eventUpdate, Token: "the-callers", State: []byte(`{"waits":2}`), Priority: 5}
	if said := s.ask(ctx, "caller", update); said.Status != http.StatusOK || k["caller/Perf"].Token != "the-callers" {
		t.Fatalf("the caller's token was answered %+v, and the token is %q", said, k["caller/Perf"].Token)
	}
	// 「[Opus 5.5] While Apple is told the next update with the caller's token, the phone gives a newer one.」
	a.seen = func() {
		a.seen = nil
		if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "newer"}); said.Status != http.StatusOK {
			t.Fatalf("the newer token was answered %+v", said)
		}
	}
	update.Token, update.State = "the-callers-again", []byte(`{"waits":3}`)
	if said := s.ask(ctx, "caller", update); said.Status != http.StatusOK {
		t.Fatalf("the update was answered %+v", said)
	}
	if got := k["caller/Perf"]; got.Token != "newer" || string(got.State) != `{"waits":3}` {
		t.Fatalf("the phone's newer token or the update was lost: %+v", got)
	}
}

func TestAnUpdateKeptAllButTheCallersTokenIsTakenAndSaysWhy(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	start := asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/Perf#" + k["caller/Perf"].Start, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, Token: "callers-own", State: []byte(`{"waits":2}`), Priority: 5})
	if said.Status != http.StatusOK || said.APNsID == "" || a.told[len(a.told)-1].Token != "callers-own" {
		t.Fatalf("an update with the caller's token was answered %+v, Apple told %+v", said, a.told[len(a.told)-1])
	}
	if got := k["caller/Perf"]; string(got.State) != `{"waits":2}` || got.Token != "callers-own" {
		t.Fatalf("the update was not kept as it was: %+v", got)
	}
}

func TestEveryPutWaitsSixSecondsAfterWhatWasDisplayed(t *testing.T) {
	s, _, clock, _ := paced(t)
	ctx := context.Background()
	began := clock.t
	for n := 1; n <= 2; n++ {
		if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK {
			t.Fatalf("feed %d was answered %+v", n, said)
		}
		if waited := clock.t.Sub(began); waited != between*time.Duration(n) {
			t.Fatalf("feed %d was put on %v after the start", n, waited)
		}
	}
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "p1"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusOK {
		t.Fatalf("the approval was answered %+v", said)
	}
	if waited := clock.t.Sub(began); waited != 3*between {
		t.Fatalf("the approval was asked %v after the start", waited)
	}
}

func TestAFeedHasAQueueOfOne(t *testing.T) {
	s, k, clock, _ := paced(t)
	ctx := context.Background()
	var newer answer
	once := false
	// 「[Opus 5.5] While the first feed waits its 6 seconds, a newer one comes, and waits in its place.」
	s.sleep = func(d time.Duration) {
		if !once {
			once = true
			newer = s.ask(ctx, "caller", update("garden"))
			return
		}
		clock.sleep(d)
	}
	older := s.ask(ctx, "caller", update("garden"))
	if older.Status != http.StatusTooManyRequests || newer.Status != http.StatusOK || k["caller/garden"].Queued != "" {
		t.Fatalf("the older feed was answered %+v, the newer %+v", older, newer)
	}
}

func TestTheFeedAfterAnAnswerIsPutOnAtOnceThenSixSecondsApart(t *testing.T) {
	s, _, clock, named := paced(t)
	ctx := context.Background()
	asks := update("garden")
	asks.Asks, asks.Proposal = true, "p1"
	for _, a := range []asked{update("garden"), asks} {
		if said := s.ask(ctx, "caller", a); said.Status != http.StatusOK {
			t.Fatalf("answered %+v", said)
		}
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "p1")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	pressed := clock.t
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK || clock.t != pressed {
		t.Fatalf("the feed after the answer was answered %+v, %v after it", said, clock.t.Sub(pressed))
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK || clock.t.Sub(pressed) != between {
		t.Fatalf("the next feed was answered %+v, %v after it", said, clock.t.Sub(pressed))
	}
}

func TestAWaitingUpdateIsNeverPutOnAStartMadeWhileItWaited(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	s.sleep = func(d time.Duration) {
		s.sleep = clock.sleep
		// 「[Opus 5.5] A start written whole over it, as begin writes one: no place queued stays.」
		k["caller/garden"].Start, k["caller/garden"].Token = "another0another0", "anothers-own"
		k["caller/garden"].Queued, k["caller/garden"].QueuedAt = "", 0
	}
	told := len(a.told)
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusConflict || len(a.told) != told || k["caller/garden"].Queued != "" {
		t.Fatalf("an update waiting while it was started anew was answered %+v: %+v", said, k["caller/garden"])
	}
}

func TestAQueuedFeedRefusedLetsGoOfItsPlace(t *testing.T) {
	s, k, clock, _ := paced(t)
	ctx := context.Background()
	s.sleep = func(d time.Duration) {
		s.sleep = clock.sleep
		k["caller/garden"].Ended = true
	}
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusConflict || k["caller/garden"].Queued != "" {
		t.Fatalf("a queued feed refused was answered %+v, and %q is queued", said, k["caller/garden"].Queued)
	}
}

// 「[Opus 5.5] Feeds said before the phone said the activity's token keep the order they came in.」
func TestFeedsSaidBeforeThePhonesTokenKeepTheirOrder(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	named := "caller/garden#" + k["caller/garden"].Start
	first, second := update("garden"), update("garden")
	first.Token, second.Token = "", ""
	first.State, second.State = json.RawMessage(`{"waits":"first"}`), json.RawMessage(`{"waits":"second"}`)
	var newer answer
	s.sleep = func(d time.Duration) {
		s.sleep = clock.sleep
		if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
			t.Fatalf("the token was answered %+v", said)
		}
		newer = s.ask(ctx, "caller", second)
	}
	older := s.ask(ctx, "caller", first)
	told := a.told[len(a.told)-1]
	if older.Status != http.StatusTooManyRequests || newer.Status != http.StatusOK || string(told.State) != `{"waits":"second"}` || told.Token != "its-own" {
		t.Fatalf("the older feed was answered %+v, the newer %+v, and Apple was told %+v", older, newer, told)
	}
}

func TestAFeedWhoseSlotComesBeforeThePhonesTokenIsTooEarly(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	told := len(a.told)
	feed := update("garden")
	feed.Token = ""
	if said := s.ask(ctx, "caller", feed); said.Status != http.StatusTooEarly || len(a.told) != told || k["caller/garden"].Queued != "" {
		t.Fatalf("a feed with no token at its slot was answered %+v: %+v", said, k["caller/garden"])
	}
}

func TestOnlyOneFeedAfterAnAnswerIsPutOnAtOnce(t *testing.T) {
	s, _, clock, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	var waited time.Duration
	var second answer
	a.seen = func() {
		a.seen = nil
		before := clock.t
		second = s.ask(ctx, "caller", update("garden"))
		waited = clock.t.Sub(before)
	}
	pressed := clock.t
	if said := s.ask(ctx, "caller", update("garden")); said.Status != http.StatusOK || second.Status != http.StatusOK || waited < between {
		t.Fatalf("the first feed was answered %+v %v after the press, the second %+v after waiting %v", said, clock.t.Sub(pressed), second, waited)
	}
}

// 「[Opus 5.5] A feed Apple took after a newer one was put on never stands over it: an approval asks of the newer.」
func TestAFeedTakenLateNeverStandsOverTheOneAfterIt(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	b, c := update("garden"), update("garden")
	b.Feed, c.Feed = "B", "C"
	var later answer
	a.seen = func() {
		a.seen = nil
		clock.sleep(between)
		later = s.ask(ctx, "caller", c)
	}
	if said := s.ask(ctx, "caller", b); said.Status != http.StatusOK || later.Status != http.StatusOK || k["caller/garden"].Shown != "C" {
		t.Fatalf("B was answered %+v, C put on while B was on its way %+v: %+v", said, later, k["caller/garden"])
	}
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.Of = true, "P", "B"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusConflict || said.Shown != "C" {
		t.Fatalf("an approval of B after C was answered %+v", said)
	}
}

// 「[Opus 5.5] Two feeds after an answer that read it at the same moment: one goes at once, the other 6 seconds on.」
func TestTwoFeedsAfterAnAnswerReadAtOnceAreStillSixSecondsApart(t *testing.T) {
	s, k, clock, named := paced(t)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	var first answer
	race := &racing{kept: k, when: func(a *activity) bool { return a.Sending != 0 }}
	race.before = func() { first = s.ask(ctx, "caller", update("garden")) }
	s.store = race
	pressed := clock.t
	second := s.ask(ctx, "caller", update("garden"))
	if first.Status != http.StatusOK || second.Status != http.StatusOK || clock.t.Sub(pressed) < between {
		t.Fatalf("the first was answered %+v, the second %+v, %v after the press", first, second, clock.t.Sub(pressed))
	}
}

// 「[Opus 5.5] A feed displayed with no name stands over the named one before it: an approval of that one is of a」
// 「[Opus 5.5] feed no longer displayed.」
func TestAnUnnamedFeedStandsOverTheNamedOneBeforeIt(t *testing.T) {
	s, k, _, _ := paced(t)
	ctx := context.Background()
	named := update("garden")
	named.Feed = "first"
	if said := s.ask(ctx, "caller", named); said.Status != http.StatusOK {
		t.Fatalf("the named feed was answered %+v", said)
	}
	if k["caller/garden"].Shown != "first" {
		t.Fatalf("the named feed displayed is not the one kept: %+v", k["caller/garden"])
	}
	unnamed := update("garden")
	unnamed.Feed = ""
	if said := s.ask(ctx, "caller", unnamed); said.Status != http.StatusOK {
		t.Fatalf("the unnamed feed was answered %+v", said)
	}
	asks := update("garden")
	asks.Asks, asks.Proposal, asks.Of = true, "A", "first"
	if said := s.ask(ctx, "caller", asks); said.Status != http.StatusConflict || said.Shown != "" {
		t.Fatalf("an approval of the feed an unnamed one stood over was answered %+v", said)
	}
}

// 「[Opus 5.5] A token an update gave that Apple refused is not the one the next update is sent by.」
func TestATokenAppleRefusedIsNotKept(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	kept := k["caller/garden"].Token
	bad := update("garden")
	bad.Token = "refused"
	a.no = &refused{Status: 400, Reason: "BadDeviceToken"}
	if said := s.ask(ctx, "caller", bad); said.Status != http.StatusBadGateway {
		t.Fatalf("the update Apple refused was answered %+v", said)
	}
	a.no = nil
	clock.sleep(between)
	next := update("garden")
	next.Token = ""
	if said := s.ask(ctx, "caller", next); said.Status != http.StatusOK || a.told[len(a.told)-1].Token != kept {
		t.Fatalf("the next update was answered %+v, sent by %q and not %q", said, a.told[len(a.told)-1].Token, kept)
	}
}

// 「[Opus 5.5] A feed Apple took is what is displayed, though one put on after it, before it was kept, was given back.」
func TestAFeedTakenIsKeptThoughOnePutOnAfterItWasGivenBack(t *testing.T) {
	s, k, clock, _ := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	var after answer
	b := update("garden")
	b.Feed = "B"
	a.seen = func() {
		a.seen = nil
		clock.sleep(between)
		a.no = &refused{Status: 500, Reason: "InternalServerError"}
		c := update("garden")
		c.Feed = "C"
		after = s.ask(ctx, "caller", c)
		a.no = nil
	}
	said := s.ask(ctx, "caller", b)
	if after.Status != http.StatusBadGateway || said.Status != http.StatusOK {
		t.Fatalf("the feed put on after was answered %+v, the one before %+v", after, said)
	}
	if kept := k["caller/garden"]; kept.Shown != "B" || !kept.Fed || kept.Sending != 0 || kept.Put != clock.t.UnixMilli() {
		t.Fatalf("Apple took B and gave back C: %+v", kept)
	}
}
