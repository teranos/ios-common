package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

// 「[Opus 5.6] scoreOf is the score Apple is given with one thing told, at the moment it is sent.」
func scoreOf(t *testing.T, one told, at time.Time) int64 {
	t.Helper()
	body, err := one.body(at.Unix())
	if err != nil {
		t.Fatal(err)
	}
	var said struct {
		APS struct {
			Score *int64 `json:"relevance-score"`
		} `json:"aps"`
	}
	if err := json.Unmarshal(body, &said); err != nil {
		t.Fatal(err)
	}
	if said.APS.Score == nil {
		t.Fatalf("Apple is given no score: %s", body)
	}
	return *said.APS.Score
}

// "for some reason the incoming one isnt placed on top or something like that."
func TestTheNewestMessageStaysInFrontOfAnOlderOneThatChanges(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _, _ := speaking(t, s, clock)
	for _, name := range []string{"Rose", "Tulip"} {
		started, err := calls.Start(context.Background(), wantsToSpeak(t, name, "Daisy", "one"))
		if err != nil {
			t.Fatal(err)
		}
		phoneSays(t, s, started.GetStart(), name+"-token")
		clock.t = clock.t.Add(time.Minute)
	}
	older, newer := scoreOf(t, a.told[0], clock.t), scoreOf(t, a.told[1], clock.t)
	if newer <= older {
		t.Fatalf("the newer has %d, and the older %d", newer, older)
	}
	if _, err := calls.Feed(context.Background(), feedsOf(t, "Rose", "two", "")); err != nil {
		t.Fatal(err)
	}
	if fed := a.told[len(a.told)-1]; fed.Token != "Rose-token" || scoreOf(t, fed, clock.t) != older {
		t.Fatalf("fed, the older has %d, and it had %d; the newer has %d", scoreOf(t, fed, clock.t), older, newer)
	}
}

func TestAnActivityFedAndAskedKeepsWhenItStarted(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	going(t, s, calls, "garden")
	started := scoreOf(t, a.told[0], clock.t)
	clock.t = clock.t.Add(10 * time.Minute)
	fedAt(t, calls, "garden", "K's QNTX exited twice today")
	if _, err := calls.Ask(context.Background(), asking(t, "garden", "Restart K's QNTX now?", "K's QNTX exited twice today")); err != nil {
		t.Fatal(err)
	}
	for _, one := range a.told {
		if got := scoreOf(t, one, clock.t); got != started {
			t.Errorf("%s %q has %d, and it started at %d", one.Event, one.Title, got, started)
		}
	}
}
