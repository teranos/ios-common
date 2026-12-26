package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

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

func (k kept) begin(_ context.Context, a *activity, untold int64) (bool, error) {
	if was, ok := k[a.ID]; ok && !was.Ended && (was.Sent || was.Started > untold) {
		return false, nil
	} else if ok && was.Pressed != a.Pressed {
		return false, nil
	}
	copied := *a
	k[a.ID] = &copied
	return true, nil
}

func (k kept) asks(_ context.Context, a *activity) (bool, error) {
	if was, ok := k[a.ID]; ok && (!was.Ended || was.Token != "" || was.Answered != "" || was.Ending != 0) {
		return false, nil
	}
	copied := *a
	k[a.ID] = &copied
	return true, nil
}

func (k kept) register(_ context.Context, id, token string, face []byte, until int64) error {
	said := &activity{ID: id, Token: token, Face: face, Ended: true, Expires: until}
	if was, ok := k[id]; ok && len(face) == 0 {
		said.Face = was.Face
	}
	k[id] = said
	return nil
}

func (k kept) spend(_ context.Context, id string, until int64) (bool, error) {
	if _, taken := k[id]; taken {
		return false, nil
	}
	k[id] = &activity{ID: id, Ended: true, Expires: until}
	return true, nil
}

func (k kept) keepToken(_ context.Context, id, phone, start, token string) (bool, error) {
	a, ok := k[id]
	if !ok || a.Phone != phone || a.Start != start || a.Ended {
		return false, nil
	}
	a.Token = token
	a.Sent = true
	return true, nil
}

func (k kept) markSent(_ context.Context, id, start string) error {
	if a, ok := k[id]; ok && a.Start == start {
		a.Sent = true
	}
	return nil
}

func (k kept) over(_ context.Context, id, start string, token *string, state json.RawMessage) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || (token != nil && a.Token != *token) {
		return false, nil
	}
	a.Ended = true
	if state != nil {
		a.State = state
	}
	return true, nil
}

func (k kept) current(ctx context.Context, id string) (*activity, error) {
	return k.get(ctx, id)
}

func (k kept) queue(_ context.Context, id, start, ticket string) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended {
		return false, nil
	}
	a.Queued = ticket
	return true, nil
}

func (k kept) unqueue(_ context.Context, id, ticket string) error {
	if a, ok := k[id]; ok && a.Queued == ticket {
		a.Queued = ""
	}
	return nil
}

func (k kept) reserve(_ context.Context, id, start, ticket string, latest, stale, now int64) (*activity, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Queued != ticket || (a.Sending != "" && a.SendingAt > stale) || a.Put > latest || a.Started > latest/1000 {
		return nil, nil
	}
	a.Queued, a.Sending, a.SendingAt = "", ticket, now
	copied := *a
	return &copied, nil
}

func (k kept) unput(_ context.Context, id, ticket string) error {
	if a, ok := k[id]; ok && a.Sending == ticket {
		a.Sending = ""
	}
	return nil
}

func (k kept) fed(_ context.Context, id, start, ticket, name string, state json.RawMessage, at int64) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Sending != ticket {
		return false, nil
	}
	a.State, a.Put, a.Sending, a.Fed = state, at, "", name
	return true, nil
}

func (k kept) reserveAsk(_ context.Context, id, start, ticket, of string, read *activity, latest, stale, now int64) (*activity, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Fed != of || a.Fed == "" || a.Queued != "" || (a.Sending != "" && a.SendingAt > stale) ||
		a.Put > latest || a.Started > latest/1000 || a.Asked != read.Asked || a.Answered != read.Answered {
		return nil, nil
	}
	a.Sending, a.SendingAt = ticket, now
	copied := *a
	return &copied, nil
}

func (k kept) asked(_ context.Context, id, start, ticket, proposal string, state json.RawMessage, at int64, followUp bool) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Sending != ticket {
		return false, nil
	}
	a.State, a.Put, a.Asked, a.AskedAt, a.Answered, a.Fed, a.Sending = state, at, proposal, at, "", "", ""
	if followUp {
		a.FollowUps++
	}
	return true, nil
}

func (k kept) keep(_ context.Context, a *activity, read string, sends int64) (bool, error) {
	if was, ok := k[a.ID]; !ok || was.Start != a.Start || was.Ended || was.Token != read || was.Sends != sends {
		return false, nil
	}
	was := k[a.ID]
	was.State, was.Ended, was.Token, was.Urgent, was.Sends = a.State, a.Ended, a.Token, a.Urgent, a.Sends
	return true, nil
}

func (k kept) urgent(_ context.Context, id, start string, had int, sends, at int64) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Sends != sends {
		return false, nil
	}
	a.Urgent = append(a.Urgent, at)
	a.Sends++
	return true, nil
}

func (k kept) unurgent(_ context.Context, id, start string, at int64) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start {
		return false, nil
	}
	for i := len(a.Urgent) - 1; i >= 0; i-- {
		if a.Urgent[i] == at {
			a.Urgent = append(a.Urgent[:i:i], a.Urgent[i+1:]...)
			a.Sends++
			return true, nil
		}
	}
	return false, nil
}

func (k kept) active(_ context.Context, phone string, since, untold int64) ([]*activity, error) {
	var going []*activity
	for _, a := range k {
		if a.Phone == phone && !a.Ended && a.Started > since && (a.Sent || a.Started > untold) {
			copied := *a
			going = append(going, &copied)
		}
	}
	return going, nil
}

func (k kept) overdue(_ context.Context, before, now int64) ([]*activity, error) {
	var over []*activity
	for _, a := range k {
		if !a.Ended && ((a.Started <= before && !strings.HasPrefix(a.ID, a2a2hKept)) || (a.Ends > 0 && a.Ends <= now) || (a.Closes > 0 && a.Closes <= now)) {
			copied := *a
			over = append(over, &copied)
		}
	}
	return over, nil
}

type apple struct {
	told []told
	no   *refused
	lost error
	// 「[Opus 5.6] silent is a phone that does not say it has what Apple took.」
	silent bool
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
	if a.lost != nil {
		return "", a.lost
	}
	return "apns-1", nil
}

type at struct{ t time.Time }

func (c *at) now() time.Time { return c.t }

func serviceAt(clock *at) (*service, kept, *apple) {
	k, a := kept{}, &apple{}
	return &service{rules: rules{MaxHours: 5, MaxActive: 3, MaxUrgentPerHour: 4, FeedEvery: 6 * time.Second, MaxFollowUps: 6}, store: k, apple: a, now: clock.now,
		wait: func(_ context.Context, d time.Duration) error { clock.t = clock.t.Add(d); return nil }}, k, a
}

func start(name string) asked {
	return asked{Activity: name, Phone: "phone", Event: eventStart, Token: "push-to-start", Type: "Usage",
		Attributes: json.RawMessage(`{}`), State: json.RawMessage(`{"repo":"garden"}`), Title: "garden hit its ceiling"}
}

func update(name string) asked {
	return asked{Activity: name, Event: eventUpdate, Token: "its-own", State: json.RawMessage(`{"repo":"garden"}`), Priority: 5}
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
	if len(a.told) != 1 || a.told[0].Token != "push-to-start" || string(a.told[0].Attributes) != `{"activity":"caller/garden#`+k["caller/garden"].Start+`"}` || len(k["caller/garden"].Start) != 16 {
		t.Fatalf("Apple was told %+v", a.told)
	}
	quiet := update("garden")
	quiet.Token = ""
	if said := s.ask(ctx, "caller", quiet); said.Status != http.StatusConflict || len(a.told) != 1 {
		t.Fatalf("before the phone said the activity's token: answered %+v", said)
	}
	// "A token that arrives for an activity already over ends it on the phone."
	if said := s.hear(ctx, heard{Phone: "other", Activity: "caller/garden#" + k["caller/garden"].Start, Token: "another-phones"}); said.Status != http.StatusOK || k["caller/garden"].Token != "" {
		t.Fatalf("another phone was answered %+v; kept %+v", said, k["caller/garden"])
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/garden#0000000000000000", Token: "an-earlier-starts"}); said.Status != http.StatusOK || k["caller/garden"].Token != "" {
		t.Fatalf("a token of an earlier start was answered %+v; kept %+v", said, k["caller/garden"])
	}
	if said := s.hear(ctx, heard{Phone: "phone", Activity: "caller/garden#" + k["caller/garden"].Start, Token: "its-own"}); said.Status != http.StatusOK {
		t.Fatalf("the phone was answered %+v", said)
	}
	if said := s.ask(ctx, "caller", quiet); said.Status != http.StatusOK || a.told[1].Token != "its-own" {
		t.Fatalf("answered %+v, Apple told %+v", said, a.told)
	}
	if going, _ := k.active(ctx, "phone", 0, 0); len(going) != 1 {
		t.Fatalf("the phone's own token is counted as an activity: %d", len(going))
	}
}

func TestAPhonesSecretSpeaksForThatPhoneOnly(t *testing.T) {
	if PhoneSecret("master", "operator") == PhoneSecret("master", "other") || PhoneSecret("master", "operator") != PhoneSecret("master", "operator") {
		t.Fatal("a phone's secret is not its own")
	}
}

func TestAStartIsKeptBeforeAppleIsTold(t *testing.T) {
	ctx := context.Background()
	k := kept{}
	a := &apple{}
	s := &service{store: k, apple: a, rules: rules{MaxHours: 8, MaxActive: 5, MaxUrgentPerHour: 3}, now: func() time.Time { return time.Unix(1800000000, 0) }}
	start := asked{Activity: "garden", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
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
	if said := s.ask(ctx, "caller", asked{Activity: "orchard", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}); said.Status != http.StatusBadGateway {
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
	s := &service{store: k, apple: &apple{}, rules: rules{MaxHours: 8, MaxActive: 1, MaxUrgentPerHour: 3}, now: func() time.Time { return now }}
	start := asked{Activity: "garden", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}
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
	if said := s.ask(ctx, "caller", asked{Activity: "orchard", Event: eventStart, Token: "push-to-start", Phone: "phone", Type: "WaitsAttributes", Attributes: []byte(`{}`), State: []byte(`{"waits":1}`), Title: "t", Priority: 5}); said.Status != http.StatusTooManyRequests {
		t.Fatalf("a start that was sent is not counted going: %+v", said)
	}
}

func (k kept) answer(_ context.Context, id, start, proposal, chose string, action json.RawMessage, closes, lapsed int64) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Asked != proposal || a.Answered != "" || a.Ending > lapsed {
		return false, nil
	}
	a.Answered, a.Answer, a.Closes = chose, action, closes
	return true, nil
}

func (k kept) addPress(_ context.Context, id, start string, p press, until int64) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Pressed >= p.Number {
		return false, nil
	}
	a.Presses, a.Pressed, a.Expires = append(slices.Clone(a.Presses), p), p.Number, until
	return true, nil
}

func (k kept) ending(_ context.Context, id, start string, at int64) (bool, error) {
	a, ok := k[id]
	if !ok || a.Start != start || a.Ended || a.Answered != "" {
		return false, nil
	}
	a.Ending = at
	return true, nil
}

func (k kept) unending(_ context.Context, id, start string) error {
	if a, ok := k[id]; ok && a.Start == start {
		a.Ending = 0
	}
	return nil
}
