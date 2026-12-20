package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"
)

// 「[Opus 5.5] The rules the service runs with by default, as tofu/variables.tf gives them, for the tests to run under.」
const (
	between      = 6 * time.Second
	queueLives   = 20 * time.Second
	queuedAtMost = 8 * time.Second
	followUps    = 6
	stays        = 5 * time.Minute
	changes      = 20
	untold       = 30 * time.Second
)

func ruled(hours, active, urgent int) rules {
	return rules{MaxHours: hours, MaxActive: active, MaxUrgentPerHour: urgent,
		Between: between, QueueLives: queueLives, QueuedAtMost: queuedAtMost, FollowUps: followUps, Stays: stays,
		Changes: changes, Untold: untold, Kept: 24 * time.Hour, PhoneKept: 365 * 24 * time.Hour, Poll: 200 * time.Millisecond}
}

type kept map[string]*activity

func (k kept) get(_ context.Context, id string) (*activity, error) {
	if a, ok := k[id]; ok {
		copied := *a
		return &copied, nil
	}
	return nil, nil
}

func (k kept) put(_ context.Context, a *activity) error {
	copied := *a
	k[a.ID] = &copied
	return nil
}

func (k kept) spend(_ context.Context, id string, until int64) (bool, error) {
	if _, taken := k[id]; taken {
		return false, nil
	}
	k[id] = &activity{ID: id, Ended: true, Expires: until}
	return true, nil
}

func (k kept) swap(_ context.Context, a *activity, was int64) (bool, error) {
	var now int64
	if held, ok := k[a.ID]; ok {
		now = held.Version
	}
	if now != was {
		return false, nil
	}
	copied := *a
	k[a.ID] = &copied
	return true, nil
}

func (k kept) active(_ context.Context, phone string, since, untold int64) (int, error) {
	n := 0
	for _, a := range k {
		if a.Phone == phone && !a.Ended && a.Started > since && (a.Sent || a.Started > untold) {
			n++
		}
	}
	return n, nil
}

func (k kept) overdue(_ context.Context, before, now int64) ([]*activity, error) {
	var over []*activity
	for _, a := range k {
		if !a.Ended && (a.Started <= before || (a.Closes > 0 && a.Closes <= now)) {
			copied := *a
			over = append(over, &copied)
		}
	}
	return over, nil
}

type apple struct {
	told []told
	no   *refused
	// 「[Opus 5.5] seen runs as Apple is told, to look at what is kept at that moment.」
	seen func()
}

func (a *apple) send(_ context.Context, t told) (string, error) {
	a.told = append(a.told, t)
	if a.seen != nil {
		a.seen()
	}
	if a.no != nil {
		return "", a.no
	}
	return "apns-1", nil
}

type at struct{ t time.Time }

func (c *at) now() time.Time { return c.t }

func (c *at) sleep(d time.Duration) { c.t = c.t.Add(d) }

func serviceAt(clock *at) (*service, kept, *apple) {
	k, a := kept{}, &apple{}
	return &service{rules: ruled(5, 3, 4), store: k, apple: a, now: clock.now, sleep: clock.sleep}, k, a
}

func start(name string) asked {
	return asked{Activity: name, Phone: "phone", Event: eventStart, Token: "push-to-start", Type: "Usage",
		Attributes: json.RawMessage(`{"word":"garden"}`), State: json.RawMessage(`{"repo":"garden"}`), Title: "garden hit its ceiling"}
}

func update(name string) asked {
	return asked{Activity: name, Event: eventUpdate, Token: "its-own", Feed: "f", Of: "f", State: json.RawMessage(`{"repo":"garden"}`), Priority: 5}
}

// 「[Opus 5.5] A started activity with its phone's token, at a clock the requests' waits move.」
func paced(t *testing.T) (*service, kept, *at, string) {
	t.Helper()
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	ctx := context.Background()
	if said := s.ask(ctx, "caller", start("garden")); said.Status != http.StatusOK {
		t.Fatalf("the start was answered %+v", said)
	}
	named := "caller/garden#" + k["caller/garden"].Start
	if said := s.hear(ctx, heard{Phone: "phone", Activity: named, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the token was answered %+v", said)
	}
	return s, k, clock, named
}

// 「[Opus 5.5] pressOn is A2UI's action of option pressed on proposal, as the island says it.」
func pressOn(option, proposal string) json.RawMessage {
	return json.RawMessage(`{"version":"1.0","action":{"name":"decided","context":{"stands":{"option":"` + option + `"},"proposal":"` + proposal + `"}}}`)
}

// 「[Opus 5.5] proposes feeds name, then asks proposal of that feed.」
func proposes(t *testing.T, s *service, name, proposal string) {
	t.Helper()
	ctx := context.Background()
	if said := s.ask(ctx, "caller", asked{Activity: name, Event: eventUpdate, Feed: "f", State: json.RawMessage(`{"waits":"proposes"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("the feed before %s was answered %+v", proposal, said)
	}
	if said := s.ask(ctx, "caller", asked{Activity: name, Event: eventUpdate, Asks: true, Of: "f", Proposal: proposal, State: json.RawMessage(`{"waits":"asks"}`), Priority: 5}); said.Status != http.StatusOK {
		t.Fatalf("%s was answered %+v", proposal, said)
	}
}

// 「[Opus 5.5] stale answers its first read with what was kept before.」
type stale struct {
	kept
	was *activity
}

func (s *stale) get(ctx context.Context, id string) (*activity, error) {
	if s.was != nil {
		was := *s.was
		s.was = nil
		return &was, nil
	}
	return s.kept.get(ctx, id)
}

// 「[Opus 5.5] unsettled is a store whose settle fails, as a table gone away would.」
// 「[Opus 5.5] unsettled is a store whose writes fail once left have been made, as a table gone away would.」
type unsettled struct {
	kept
	left int
}

func (u *unsettled) swap(ctx context.Context, a *activity, was int64) (bool, error) {
	if u.left == 0 {
		return false, errors.New("the table went away")
	}
	u.left--
	return u.kept.swap(ctx, a, was)
}

// 「[Opus 5.5] racing runs before once, just before the first write that when picks: another write made between」
// 「[Opus 5.5] that write's read and the write itself.」
type racing struct {
	kept
	when   func(a *activity) bool
	before func()
}

func (r *racing) swap(ctx context.Context, a *activity, was int64) (bool, error) {
	if r.before != nil && r.when(a) {
		before := r.before
		r.before = nil
		before()
	}
	return r.kept.swap(ctx, a, was)
}

// 「[Opus 5.5] meanwhile changes the activity id as another write would: its version counts it.」
func (k kept) meanwhile(id string, f func(a *activity)) {
	f(k[id])
	k[id].Version++
}
