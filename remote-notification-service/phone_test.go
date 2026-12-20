package main

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

func TestAPhonesSecretSpeaksForThatPhoneOnly(t *testing.T) {
	if PhoneSecret("door", "operator") == PhoneSecret("door", "other") || PhoneSecret("door", "operator") != PhoneSecret("door", "operator") {
		t.Fatal("a phone's secret is not its own")
	}
}

func TestAPressIsTheAnswerTheCallerReads(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	now := time.Unix(1800000000, 0)
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return now }, sleep: func(d time.Duration) { now = now.Add(d) }}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventAnswer}); said.Status != http.StatusNotFound {
		t.Fatalf("the answer of a start never made was answered %+v", said)
	}
	start := asked{Activity: "Perf", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	if said := s.ask(ctx, "caller", start); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventAnswer}); said.Status != http.StatusOK || said.Answer != nil {
		t.Fatalf("before a press the caller read %+v", said)
	}
	named := "caller/Perf#" + k["caller/Perf"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	proposes(t, s, "Perf", "p1")
	press := pressOn("yes", "p1")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "p0")}); said.Status != http.StatusConflict || len(k["caller/Perf"].Answer) != 0 {
		t.Fatalf("a press on another proposal was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: json.RawMessage(`{"action":{"context":{"stands":{"option":"yes"}}}}`)}); said.Status != http.StatusBadRequest {
		t.Fatalf("a press naming no proposal was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "other", Activity: named, Action: press}); said.Status != http.StatusNotFound {
		t.Fatalf("another phone's press was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/Perf#0000000000000000", Action: press}); said.Status != http.StatusNotFound {
		t.Fatalf("a press on an earlier start was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: press}); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: press}); said.Status != http.StatusOK {
		t.Fatalf("the same press said again was answered %+v", said)
	}
	later := json.RawMessage(`{"version":"1.0","action":{"name":"decided","context":{"stands":{"option":"yes"},"proposal":"p1","at":2}}}`)
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: later}); said.Status != http.StatusOK || string(k["caller/Perf"].Answer) != string(press) {
		t.Fatalf("the same option pressed again later was answered %+v, and the answer is %s", said, k["caller/Perf"].Answer)
	}
	other := pressOn("no", "p1")
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: other}); said.Status != http.StatusConflict || string(k["caller/Perf"].Answer) != string(press) {
		t.Fatalf("another option pressed after the answer was answered %+v, and the answer is %s", said, k["caller/Perf"].Answer)
	}
	said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventAnswer})
	closes := now.Add(stays).Unix()
	if said.Status != http.StatusOK || string(said.Answer) != string(press) || said.Closes != closes || said.Proposal != "p1" || k["caller/Perf"].Ended {
		t.Fatalf("after the press the caller read %+v, and the start is %+v", said, k["caller/Perf"])
	}
	if said := s.ask(ctx, "other-caller", asked{Activity: "Perf", Event: eventAnswer}); said.Status != http.StatusNotFound {
		t.Fatalf("another caller read %+v", said)
	}
	// 「[Opus 5.5] Answered, it is fed on, so what follows is seen; five minutes on it is ended.」
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, State: []byte(`{"waits":"after"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("a feed after the answer was answered %+v", said)
	}
	now = now.Add(stays)
	if said := s.ask(ctx, "caller", asked{Activity: "Perf", Event: eventUpdate, State: []byte(`{"waits":"late"}`), Priority: 5}); said.Status != http.StatusConflict {
		t.Fatalf("a feed past its five minutes was answered %+v", said)
	}
	if err := s.endOverdue(ctx); err != nil || !k["caller/Perf"].Ended || a.told[len(a.told)-1].Event != eventEnd {
		t.Fatalf("five minutes on it was not ended: %v, %+v", err, k["caller/Perf"])
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: later}); said.Status != http.StatusOK {
		t.Fatalf("the same option said again once over was answered %+v", said)
	}
}

// 「[Opus 5.5] Pressed while Apple is told the end: the press is past its time, so the phone never shows ended」
// 「[Opus 5.5] what was taken as an answer.」
func TestAPressDuringAnEndSaidUnansweredIsNotTaken(t *testing.T) {
	s, k, _, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	var during answer
	a.seen = func() {
		a.seen = nil
		during = s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")})
	}
	end := asked{Activity: "garden", Event: eventEnd, Unanswered: true, Proposal: "A", State: json.RawMessage(`{"waits":"gone"}`), Priority: 10}
	said := s.ask(ctx, "caller", end)
	if said.Status != http.StatusOK || during.Status != http.StatusConflict || !k["caller/garden"].Ended || k["caller/garden"].Answered != "" {
		t.Fatalf("the end was answered %+v, the press during it %+v: %+v", said, during, k["caller/garden"])
	}
}

// 「[Opus 5.5] A press whose moment came before the end was said, written after it was closing: not taken.」
func TestAPressMadeBeforeAnEndIsNotTakenAfterIt(t *testing.T) {
	s, k, clock, _ := paced(t)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	_ = clock
	named := "caller/garden#" + k["caller/garden"].Start
	var ended answer
	end := asked{Activity: "garden", Event: eventEnd, Unanswered: true, Proposal: "A", State: json.RawMessage(`{"waits":"gone"}`), Priority: 5}
	race := &racing{kept: k, when: func(a *activity) bool { return a.Answered == "A" }}
	race.before = func() { ended = s.ask(ctx, "caller", end) }
	s.store = race
	pressed := s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")})
	if ended.Status != http.StatusOK || pressed.Status != http.StatusConflict || k["caller/garden"].Answered != "" || !k["caller/garden"].Ended {
		t.Fatalf("a press read before the end and written after it was answered %+v, the end %+v: %+v", pressed, ended, k["caller/garden"])
	}
}

// 「[Opus 5.5] A press while Apple is told an end, said or not said unanswered, is not taken.」
func TestAPressDuringAnEndIsNotTaken(t *testing.T) {
	s, k, _, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	var during answer
	a.seen = func() {
		a.seen = nil
		during = s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")})
	}
	if said := s.ask(ctx, "caller", asked{Activity: "garden", Event: eventEnd, State: json.RawMessage(`{"waits":"gone"}`), Priority: 5}); said.Status != http.StatusOK || during.Status != http.StatusConflict || k["caller/garden"].Answered != "" {
		t.Fatalf("the end was answered %+v, the press during it %+v: %+v", said, during, k["caller/garden"])
	}
}

// 「[Opus 5.5] A press while the schedule ends an activity for its hours, its five minutes not yet past: not taken.」
func TestAPressWhileTheScheduleEndsItForItsHoursIsNotTaken(t *testing.T) {
	s, k, clock, named := paced(t)
	a := s.apple.(*apple)
	ctx := context.Background()
	proposes(t, s, "garden", "A")
	clock.sleep(time.Duration(s.rules.MaxHours) * time.Hour)
	var during answer
	a.seen = func() {
		a.seen = nil
		during = s.hear(ctx, heard{Phone: "phone", Activity: named, Action: pressOn("yes", "A")})
	}
	if err := s.endOverdue(ctx); err != nil || during.Status != http.StatusConflict || k["caller/garden"].Answered != "" || !k["caller/garden"].Ended {
		t.Fatalf("the schedule said %v, the press during its end %+v: %+v", err, during, k["caller/garden"])
	}
}
