package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"github.com/aws/aws-lambda-go/events"
	sacred "github.com/teranos/sacred-error"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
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

func TestOneCallersActivityIsNotAnothers(t *testing.T) {
	s, _, _ := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.ask(context.Background(), "caller", start("garden"))
	if said := s.ask(context.Background(), "other", update("garden")); said.Status != http.StatusNotFound {
		t.Fatalf("answered %+v", said)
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

func TestAppleIsToldInItsOwnShape(t *testing.T) {
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(signer)
	p8 := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	var headers http.Header
	var body map[string]map[string]any
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		if r.URL.Path != "/3/device/push-to-start" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("apns-id", "from-apple")
	}))
	defer at.Close()
	sender, err := newAPNs("nl.example.app", at.URL, appleKey{P8: p8, KeyID: "KEY", TeamID: "TEAM"}, func() time.Time { return time.Unix(1_800_000_000, 0) })
	if err != nil {
		t.Fatal(err)
	}
	a := start("garden")
	id, err := sender.send(context.Background(), told{Token: a.Token, Event: a.Event, Type: a.Type, Attributes: a.Attributes, State: a.State, Title: a.Title, Priority: 5})
	if err != nil || id != "from-apple" {
		t.Fatalf("answered %q, %v", id, err)
	}
	for name, want := range map[string]string{"apns-push-type": "liveactivity", "apns-topic": "nl.example.app.push-type.liveactivity", "apns-priority": "5"} {
		if got := headers.Get(name); got != want {
			t.Errorf("%s is %q, not %q", name, got, want)
		}
	}
	if !strings.HasPrefix(headers.Get("authorization"), "bearer ") {
		t.Errorf("authorization is %q", headers.Get("authorization"))
	}
	if aps := body["aps"]; aps["event"] != "start" || aps["attributes-type"] != "Usage" || aps["input-push-token"] != 1.0 {
		t.Errorf("Apple was told %v", body)
	}
}

func TestAnAnswerAppleRefusesIsItsOwn(t *testing.T) {
	signer, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(signer)
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(`{"reason":"Unregistered"}`))
	}))
	defer at.Close()
	sender, _ := newAPNs("nl.example.app", at.URL, appleKey{P8: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), KeyID: "KEY", TeamID: "TEAM"}, time.Now)
	_, err := sender.send(context.Background(), told{Token: "t", Event: eventUpdate, State: json.RawMessage(`{}`), Priority: 5})
	no, ok := err.(*refused)
	if !ok || !no.Gone || no.Reason != "Unregistered" {
		t.Fatalf("answered %v", err)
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

func TestAPhonesSecretSpeaksForThatPhoneOnly(t *testing.T) {
	if PhoneSecret("door", "operator") == PhoneSecret("door", "other") || PhoneSecret("door", "operator") != PhoneSecret("door", "operator") {
		t.Fatal("a phone's secret is not its own")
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

func TestAStartAppleRefusedSaysItWasNotKeptEnded(t *testing.T) {
	s, k, a := serviceAt(&at{time.Unix(1_800_000_000, 0)})
	s.store = &unsettled{kept: k, left: 1}
	a.no = &refused{Status: 400, Reason: "BadDeviceToken"}
	said := s.ask(context.Background(), "caller", start("garden"))
	if said.Status != http.StatusBadGateway || !strings.Contains(said.Why, "it was not kept ended: caller/garden was not written: the table went away") {
		t.Fatalf("a start Apple refused, not kept ended, was answered %+v", said)
	}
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

// 「[Opus 5.5] Every rule is read, and one not set stops the program saying which: no rule runs as 0.」
func TestEveryRuleIsReadAndNoneIsLeftAtZero(t *testing.T) {
	set := map[string]string{"MAX_HOURS": "5", "MAX_ACTIVE": "3", "MAX_URGENT_PER_HOUR": "12", "BETWEEN": "6s", "QUEUE_LIVES": "20s",
		"QUEUED_AT_MOST": "8s", "FOLLOW_UPS": "6", "STAYS": "5m", "CHANGES": "20", "UNTOLD": "30s", "KEPT": "24h", "PHONE_KEPT": "8760h", "POLL": "200ms"}
	got, err := rulesFrom(func(name string) string { return set[name] })
	if err != nil || got != ruled(5, 3, 12) {
		t.Fatalf("every rule set was read as %+v, %v", got, err)
	}
	for name := range set {
		without := func(asked string) string {
			if asked == name {
				return ""
			}
			return set[asked]
		}
		if _, err := rulesFrom(without); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("without %s the rules were read, saying %v", name, err)
		}
	}
}

// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
// "it lands in front of the user, contextually at the exact point of interaction as it happens."
func TestEveryRefusalAndFailureIsAnsweredAsTheErrorItIs(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{no: &refused{Status: 400, Reason: "BadDeviceToken"}}
	s := &service{store: k, apple: a, rules: ruled(8, 5, 3), now: func() time.Time { return time.Unix(1800000000, 0) }}
	answered := func(in invoked) (int, map[string]json.RawMessage, sacred.Error) {
		t.Helper()
		out, err := s.handle(ctx, in)
		if err != nil {
			t.Fatalf("a caller's request was returned as %v", err)
		}
		r := out.(events.LambdaFunctionURLResponse)
		var body map[string]json.RawMessage
		if err := json.Unmarshal([]byte(r.Body), &body); err != nil {
			t.Fatalf("the answer %q is no JSON: %v", r.Body, err)
		}
		if _, said := body["why"]; said {
			t.Fatalf("a %d says its why beside its Error: %s", r.StatusCode, r.Body)
		}
		received := sacred.From("caller").Receive("remote-notification-service", string(body["error"]))
		if received.Source() != "remote-notification-service" {
			t.Fatalf("a %d was not answered with the service's Error: %s", r.StatusCode, r.Body)
		}
		return r.StatusCode, body, received
	}
	unsigned := invoked{RequestContext: &events.LambdaFunctionURLRequestContext{DomainName: "service"}, Body: `{}`}
	if status, _, e := answered(unsigned); status != http.StatusForbidden || e.Severity() != sacred.Warn || e.Why() == "" {
		t.Fatalf("an unsigned request was answered %d at %s: %q", status, e.Severity(), e.Why())
	}
	unread := invoked{RequestContext: unsigned.RequestContext, Body: "%", IsBase64: true}
	if status, _, e := answered(unread); status != http.StatusBadRequest || e.Title() != "the request was not read" {
		t.Fatalf("a body that does not decode was answered %d: %q", status, e.Title())
	}
	start := asked{Activity: "orchard", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{"word":"build"}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
	said := shownAs("activity start", "the start of orchard was not done", s.ask(ctx, "caller", start))
	if said.Status != http.StatusBadGateway || said.Error == nil || said.Error.Severity() != sacred.Err || said.Error.Why() == "" {
		t.Fatalf("a start Apple refused was answered %+v", said)
	}
	door := &service{store: k, apple: a, rules: s.rules, now: s.now, phones: "door"}
	s = door
	if status, _, e := answered(invoked{RequestContext: unsigned.RequestContext, Body: `{"phone":"operator","token":"t"}`}); status != http.StatusForbidden || e.Severity() != sacred.Warn {
		t.Fatalf("a phone without its secret was answered %d at %s", status, e.Severity())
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

// 「[Opus 5.5] An Error that went bad and did not leave is written whole to the log; one that left, and a refusal, are not.」
func TestAnErrorThatDidNotLeaveIsWrittenWholeToTheLog(t *testing.T) {
	var written bytes.Buffer
	log.SetOutput(&written)
	defer log.SetOutput(os.Stderr)
	defer func() { show, flush = sacred.Shown, sacred.Flush }()
	shows, flushes := true, false
	show = func(sacred.Error, error) bool { return shows }
	flush = func(time.Duration) bool { return flushes }
	unleftOf := func() unleft {
		var line unleft
		said := written.String()
		written.Reset()
		if at := strings.Index(said, "{"); at >= 0 {
			if err := json.Unmarshal([]byte(said[at:]), &line); err != nil {
				t.Fatalf("the line is not one Error: %v: %s", err, said)
			}
		}
		return line
	}
	made := failed("schedule", "the schedule failed", "the table was not read", nil)
	if line := unleftOf(); line.Error.ID() != made.ID() || !strings.Contains(line.Why, "ERRORS_FLUSH") {
		t.Fatalf("an Error that had not left was written %+v", line)
	}
	shows = false
	said := shownAs("call", "a call was not done", answer{Status: http.StatusBadGateway, Why: "Apple was not reached"})
	if line := unleftOf(); line.Error.ID() != said.Error.ID() || !strings.Contains(line.Why, "not reported") {
		t.Fatalf("an Error not reported was written %+v", line)
	}
	shows, flushes = true, true
	failed("schedule", "the schedule failed", "the table was not read", nil)
	shows = false
	shownAs("call", "a call was refused", answer{Status: http.StatusBadRequest, Why: "no activity named"})
	if left := written.String(); left != "" {
		t.Fatalf("an Error that left, or a refusal, was written: %s", left)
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
