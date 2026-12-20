package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestAStartIsSentToApple(t *testing.T) {
	s, k, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	said := s.ask(context.Background(), "caller", start("garden"))
	if said.Status != http.StatusOK || said.APNsID != "apns-1" {
		t.Fatalf("answered %+v", said)
	}
	if len(a.told) != 1 || a.told[0].Token != "push-to-start" || a.told[0].Priority != 10 {
		t.Fatalf("Apple was told %+v", a.told)
	}
	if k["caller/garden"] == nil || k["caller/garden"].Phone != "phone" {
		t.Fatalf("kept %+v", k)
	}
}

func TestAFourthActivityOnAPhoneIsTheCallersError(t *testing.T) {
	s, _, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	for _, name := range []string{"one", "two", "three"} {
		if said := s.ask(context.Background(), "caller", start(name)); said.Status != http.StatusOK {
			t.Fatalf("%s answered %+v", name, said)
		}
	}
	said := s.ask(context.Background(), "caller", start("four"))
	if said.Status != http.StatusTooManyRequests || len(a.told) != 3 {
		t.Fatalf("answered %+v, Apple told %d times", said, len(a.told))
	}
}

func TestOneCallersActivityIsNotAnothers(t *testing.T) {
	s, _, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.ask(context.Background(), "caller", start("garden"))
	if said := s.ask(context.Background(), "other", update("garden")); said.Status != http.StatusNotFound {
		t.Fatalf("answered %+v", said)
	}
}

// 「[Opus 5.5] With the phone's own token kept here, a caller names the phone and holds no token of Apple's.」
func TestAStartReachesThePhoneByTheTokenItGaveHere(t *testing.T) {
	s, k, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	ctx := context.Background()
	asked := start("garden")
	asked.Token = ""
	if said := s.ask(ctx, "caller", asked); said.Status != http.StatusNotFound || len(a.told) != 0 {
		t.Fatalf("before the phone said its token: answered %+v, Apple told %d times", said, len(a.told))
	}
	if said := s.hear(ctx, heard{Phone: "phone", Token: "push-to-start"}); said.Status != http.StatusOK {
		t.Fatalf("the phone was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked); said.Status != http.StatusOK {
		t.Fatalf("answered %+v", said)
	}
	if len(a.told) != 1 || a.told[0].Token != "push-to-start" || string(a.told[0].Attributes) != `{"activity":"caller/garden#`+k["caller/garden"].Start+`","word":"garden"}` || len(k["caller/garden"].Start) != 16 {
		t.Fatalf("Apple was told %+v", a.told)
	}
	quiet := update("garden")
	quiet.Token = ""
	if said := s.ask(ctx, "caller", quiet); said.Status != http.StatusTooEarly || len(a.told) != 1 {
		t.Fatalf("before the phone said the activity's token: answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "other", Activity: "caller/garden#" + k["caller/garden"].Start, Token: "its-own"}); said.Status != http.StatusNotFound {
		t.Fatalf("another phone was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/garden#0000000000000000", Token: "its-own"}); said.Status != http.StatusNotFound {
		t.Fatalf("a token of an earlier start was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/garden#" + k["caller/garden"].Start, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the phone was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", quiet); said.Status != http.StatusOK || a.told[1].Token != "its-own" {
		t.Fatalf("answered %+v, Apple told %+v", said, a.told)
	}
	if n, _ := k.active(ctx, "phone", 0, 0); n != 1 {
		t.Fatalf("the phone's own token is counted as an activity: %d", n)
	}
}

func TestAStartIsKeptBeforeAppleIsTold(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return time.Unix(1800000000, 0) }}
	start := asked{Activity: "garden", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	a.seen = func() {
		got := k["caller/garden"]
		if got == nil || got.Ended || got.Start == "" || got.Phone != "phone" {
			t.Fatalf("as Apple was told, the start kept was %+v", got)
		}
		if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/garden#" + got.Start, Token: "its-own"}); said.Status != http.StatusOK {
			t.Fatalf("the phone's token for the start being told was answered %+v", said)
		}
	}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	if k["caller/garden"].Token != "its-own" {
		t.Fatalf("the token the phone gave during the start was not kept: %+v", k["caller/garden"])
	}
	a.seen = nil
	a.no = &refused{Status: 400, Reason: "BadDeviceToken"}
	if said := s.ask(ctx, "caller", asked{Activity: "orchard", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}); said.Status != http.StatusBadGateway {
		t.Fatalf("a start Apple refused was answered %+v", said)
	}
	if !k["caller/orchard"].Ended {
		t.Fatalf("a start Apple refused is kept going: %+v", k["caller/orchard"])
	}
}

func TestAStartNeverSentFreesItsNameOnceUntoldHasPassed(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: &apple{}, rules: ruled(8, 1, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	start := asked{Activity: "garden", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	// 「[Opus 5.5] As a run cut off between keeping the start and Apple's answer leaves it.」
	k["caller/garden"] = &activity{ID: "caller/garden", Caller: "caller", Phone: "phone", Started: now.Unix(), Start: "cut0ff00cut0ff00", Expires: now.Add(24 * time.Hour).Unix()}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusConflict {
		t.Fatalf("a start being sent was taken over: %+v", said)
	}
	now = now.Add(untold)
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("a start never sent still holds its name: %+v", said)
	}
	if got := k["caller/garden"]; !got.Sent || got.Start == "cut0ff00cut0ff00" {
		t.Fatalf("the new start is kept as %+v", got)
	}
	now = now.Add(untold)
	if said := s.ask(ctx, "caller", asked{Activity: "orchard", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}); said.Status != http.StatusTooManyRequests {
		t.Fatalf("a start that was sent is not counted going: %+v", said)
	}
}

func TestAStartAfterAnAnsweredActivityClosedEndsItFirst(t *testing.T) {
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
	proposes(t, s, "Perf", "p1")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("no", "p1")}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusConflict {
		t.Fatalf("a start within the five minutes was answered %+v", said)
	}
	// 「[Opus 5.5] Past its five minutes, before the schedule came by.」
	now = now.Add(stays)
	told := len(a.told)
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK || k["caller/Perf"].Start == named[len("caller/Perf#"):] {
		t.Fatalf("a start past the five minutes was answered %+v", said)
	}
	if a.told[told].Event != eventEnd || a.told[told].Token != "its-own" {
		t.Fatalf("the answered activity was not ended at Apple first: %+v", a.told[told:])
	}
}

// "but in reality the service should own this"
func TestAStartIsGivenOneWordOfLessThanEightCharacters(t *testing.T) {
	ctx := context.Background()
	for _, attributes := range []string{`{}`, `{"word":""}`, `{"word":"two words"}`, `{"word":"eightchr"}`} {
		s, _, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
		asked := start("garden")
		asked.Attributes = json.RawMessage(attributes)
		if said := s.ask(ctx, "caller", asked); said.Status != http.StatusBadRequest || len(a.told) != 0 {
			t.Fatalf("a start with %s was answered %+v, Apple told %d times", attributes, said, len(a.told))
		}
	}
	s, _, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	asked := start("garden")
	asked.Attributes = json.RawMessage(`{"word":"bouwen"}`)
	if said := s.ask(ctx, "caller", asked); said.Status != http.StatusOK {
		t.Fatalf("a start with a word was answered %+v", said)
	}
}

func TestAStartEndsWhenItsCallerSaid(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	ctx := context.Background()
	first := start("garden")
	first.Ends = clock.t.Unix() - 1
	if said := s.ask(ctx, "caller", first); said.Status != http.StatusBadRequest {
		t.Fatalf("a start ending before now was answered %+v", said)
	}
	first.Ends = clock.t.Add(25 * time.Minute).Unix()
	if said := s.ask(ctx, "caller", first); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	named := "caller/garden#" + k["caller/garden"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	proposes(t, s, "garden", "A")
	clock.t = time.Unix(first.Ends, 0)
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")}); said.Status != http.StatusConflict || k["caller/garden"].Answered != "" {
		t.Fatalf("a press past its time was answered %+v", said)
	}
	if err := s.endOverdue(ctx); err != nil || !k["caller/garden"].Ended {
		t.Fatalf("it was not ended at the time its caller said: %v, %+v", err, k["caller/garden"])
	}
}

func TestAStartNeverWritesOverAStartMadeMeanwhile(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	k := kept{}
	store := &stale{kept: k}
	s := &service{rules: ruled(5, 3, 4), store: store, apple: &apple{}, now: clock.now, sleep: clock.sleep}
	ctx := context.Background()
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusOK {
		t.Fatalf("the first start was answered %+v", said)
	}
	k["caller/garden"].Ended = true
	before := *k["caller/garden"]
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusOK {
		t.Fatalf("the second start was answered %+v", said)
	}
	second := k["caller/garden"].Start
	store.was = &before
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusConflict || k["caller/garden"].Start != second {
		t.Fatalf("a start that read the first, after the second, was answered %+v, and %s stands", said, k["caller/garden"].Start)
	}
}

func TestTheWordIsReadByTheKeyTheIslandReads(t *testing.T) {
	s, _, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	asked := start("garden")
	asked.Attributes = json.RawMessage(`{"Word":"build"}`)
	if said := s.ask(context.Background(), "caller", asked); said.Status != http.StatusBadRequest {
		t.Fatalf("a start with Word was answered %+v", said)
	}
}

func TestAStartAppleRefusedSaysItWasNotKeptEnded(t *testing.T) {
	s, k, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.store = &unsettled{kept: k, left: 1}
	a.no = &refused{Status: 400, Reason: "BadDeviceToken"}
	said := s.ask(context.Background(), "caller", start("garden"))
	if said.Status != http.StatusBadGateway || !strings.Contains(said.Why, "it was not kept ended: caller/garden was not written: the table went away") {
		t.Fatalf("a start Apple refused, not kept ended, was answered %+v", said)
	}
}

// 「[Opus 5.5] Starts by a token alone, each a phone's own, are each counted on their own phone.」
func TestStartsByTokensAloneAreCountedPerPhone(t *testing.T) {
	s, _, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	ctx := context.Background()
	for i, name := range []string{"one", "two", "three", "four"} {
		alone := start(name)
		alone.Phone, alone.Token = "", "token-of-phone-"+name
		if said := s.ask(ctx, "caller", alone); said.Status != http.StatusOK {
			t.Fatalf("start %d, by a token alone, was answered %+v", i+1, said)
		}
	}
}

// 「[Opus 5.5] The start and the answer read name the start, so a caller tells its own from one started anew.」
func TestTheStartAndTheAnswerNameTheStart(t *testing.T) {
	s, k, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	ctx := context.Background()
	said := s.ask(ctx, "caller", start("garden"))
	read := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventAnswer})
	if said.Start == "" || said.Start != k["caller/garden"].Start || read.Start != said.Start {
		t.Fatalf("the start was answered %+v, the answer read %+v", said, read)
	}
}
