package main

import (
	"bytes"
	"compress/gzip"
	"connectrpc.com/connect/v2/connecthttp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/aws/aws-lambda-go/events"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/structpb"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
)

func pressing(start, proposal, option string) heard {
	return heard{Phone: "phone", Activity: start, Action: []byte(fmt.Sprintf(
		`{"action":{"name":"decided","context":{"stands":{"option":%q},"proposal":%q}}}`, option, proposal))}
}

// 「[Opus 5.5] askedOf starts name, feeds it and asks proposal of that feed: the start, as the service named it.」
func askedOf(t *testing.T, s *service, calls interface {
	Start(context.Context, *rnsv1.StartRequest) (*rnsv1.StartResponse, error)
	Feed(context.Context, *rnsv1.FeedRequest) (*rnsv1.FeedResponse, error)
	Ask(context.Context, *rnsv1.AskRequest) (*rnsv1.AskResponse, error)
}, name, proposal string) string {
	t.Helper()
	start := going(t, s, calls, name)
	fedAt(t, calls, name, "building")
	if _, err := calls.Ask(context.Background(), asking(t, name, proposal, "building")); err != nil {
		t.Fatal(err)
	}
	return start
}

// 「[Fable 5.2] Press is the person's answer. The first press on the proposal asked is its answer.」
// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
func TestAPressIsTheAnswerTheCallerReadsAndItStaysFiveMinutes(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	read, err := calls.Answer(context.Background(), &rnsv1.AnswerRequest{Activity: "garden"})
	if err != nil || read.GetProposal() != "Restart?" || read.GetAnswer() != nil {
		t.Fatalf("read %v before the press: %v", read, err)
	}
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	read, err = calls.Answer(context.Background(), &rnsv1.AnswerRequest{Activity: "garden"})
	if err != nil || read.GetAnswer().GetOption() != "yes" || read.GetStart() != start {
		t.Fatalf("read %v: %v", read, err)
	}
	if want := clock.t.Add(5 * time.Minute); !read.GetAnswer().GetCloses().AsTime().Equal(want) {
		t.Fatalf("it closes %s, and 5 minutes on is %s", read.GetAnswer().GetCloses().AsTime(), want)
	}
	// "feed after approval is allowed to happen immediately after. and continues with 6s cadence"
	fedAt(t, calls, "garden", "restarting")
	clock.t = time.Unix(k[caller+"/garden"].Closes, 0)
	_, err = calls.Feed(context.Background(), feeding(t, "garden", "restarted"))
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME)
	over, err := s.store.overdue(context.Background(), clock.t.Add(-time.Hour).Unix(), clock.t.Unix())
	if err != nil || len(over) != 1 {
		t.Fatalf("the sweep finds %d past their time: %v", len(over), err)
	}
}

// 「[Fable 5.2] The same option pressed again is the same answer.」
func TestTheSameOptionPressedAgainIsTheSameAnswerAndAnotherIsNotTaken(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "no")); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	closes := k[caller+"/garden"].Closes
	clock.t = clock.t.Add(time.Minute)
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "no")); said.Status != http.StatusOK {
		t.Fatalf("the same press again was answered %+v", said)
	}
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusConflict {
		t.Fatalf("another option was answered %+v", said)
	}
	if k[caller+"/garden"].Answered != "no" || k[caller+"/garden"].Closes != closes {
		t.Fatalf("kept %+v", k[caller+"/garden"])
	}
}

// "a deny can be followed up by a different proposal"
// 「[Fable 5.2] The answer to a follow-up starts that time anew.」
func TestAFollowUpsAnswerStartsTheFiveMinutesAnewAndAPressBeforeIsNotTaken(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "no")); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	clock.t = clock.t.Add(2 * time.Minute)
	fedAt(t, calls, "garden", "the deploy is at 18:00")
	if _, err := calls.Ask(context.Background(), asking(t, "garden", "Wait instead?", "the deploy is at 18:00")); err != nil {
		t.Fatal(err)
	}
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusConflict {
		t.Fatalf("a press on the proposal before was answered %+v", said)
	}
	if said := s.pressed(context.Background(), pressing(start, "Wait instead?", "yes")); said.Status != http.StatusOK {
		t.Fatalf("the follow-up's press was answered %+v", said)
	}
	if want := clock.t.Add(5 * time.Minute).Unix(); k[caller+"/garden"].Closes != want {
		t.Fatalf("it closes at %d, and 5 minutes from the follow-up's answer is %d", k[caller+"/garden"].Closes, want)
	}
}

// 「[Opus 5.5] A press on another phone's start, or after its time, is not taken.」
func TestAPressNotOnTheStartGoingInItsTimeIsNotTaken(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	other := pressing(start, "Restart?", "yes")
	other.Phone = "another"
	if said := s.pressed(context.Background(), other); said.Status != http.StatusNotFound {
		t.Fatalf("another phone's press was answered %+v", said)
	}
	k[caller+"/garden"].Ends = clock.t.Unix()
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusNotFound {
		t.Fatalf("a press past its time was answered %+v", said)
	}
	if k[caller+"/garden"].Answered != "" {
		t.Fatalf("kept %+v", k[caller+"/garden"])
	}
}

// 「[Fable 5.2] PhoneService is what the phone says. A phone is known by the key it holds, which speaks for that」
// 「[Fable 5.2] phone only.」
func TestThePhoneSpeaksTheContractWithTheKeyItHolds(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	s.phones = "master"
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	server := connect.NewServer()
	rnsv1connect.RegisterPhoneServiceHandler(server, phoneCalls{s})
	mux := http.NewServeMux()
	connecthttp.Mount(mux, server)
	served := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), phoneKey{}, r.Header.Get("Authorization"))))
	}))
	defer served.Close()
	keyed := func(key string) rnsv1connect.PhoneServiceClient {
		holds := &http.Client{Transport: keyHolder{key}}
		return rnsv1connect.NewPhoneServiceClient(connect.NewClient(connecthttp.NewTransport(holds, served.URL, connecthttp.WithProtoJSON())))
	}
	action, _ := structpb.NewStruct(map[string]any{"action": map[string]any{"name": "decided"}})
	press := &rnsv1.PressRequest{Phone: "phone", Start: start, Proposal: "Restart?", Option: "yes", Action: action}
	_, err := keyed("another").Press(context.Background(), press)
	refusedWith(t, err, connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN)
	said, err := keyed(PhoneSecret("master", "phone")).Press(context.Background(), press)
	if err != nil || said.GetCloses().AsTime().Unix() != k[caller+"/garden"].Closes || k[caller+"/garden"].Answered != "yes" {
		t.Fatalf("pressed %v: %v; kept %+v", said, err, k[caller+"/garden"])
	}
	_, err = keyed(PhoneSecret("master", "phone")).Press(context.Background(), &rnsv1.PressRequest{Phone: "phone", Start: start, Proposal: "Restart?", Option: "no", Action: action})
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED_ALREADY)
	if _, err := keyed(PhoneSecret("master", "phone")).RegisterActivity(context.Background(), &rnsv1.RegisterActivityRequest{Phone: "phone", Start: start, Token: "newer"}); err != nil || k[caller+"/garden"].Token != "newer" {
		t.Fatalf("the activity's token: %v; kept %+v", err, k[caller+"/garden"])
	}
	if _, err := keyed(PhoneSecret("master", "phone")).RegisterPhone(context.Background(), &rnsv1.RegisterPhoneRequest{Phone: "phone", Token: "phone-newer"}); err != nil || k[phoneID("phone")].Token != "phone-newer" {
		t.Fatalf("the phone's token: %v; kept %+v", err, k[phoneID("phone")])
	}
}

// 「[Opus 5.5] keyHolder is a phone's transport: every call it makes carries the key it holds.」
type keyHolder struct{ key string }

func (h keyHolder) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+h.key)
	return http.DefaultTransport.RoundTrip(r)
}

// 「[Opus 5.5] PhoneService answers buffered: a refusal by the contract arrives there with its Error whole.」
func TestThePhonesDoorGivesTheContractsRefusalWithItsError(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	s.phones = "master"
	said, err := s.phoneService()(context.Background(), events.LambdaFunctionURLRequest{
		RawPath:        "/" + rnsv1connect.PhoneServicePressProcedure[1:],
		Headers:        map[string]string{"content-type": "application/json", "accept-encoding": "gzip"},
		Body:           `{"phone":"nobody","start":"x#y","proposal":"p","option":"yes"}`,
		RequestContext: events.LambdaFunctionURLRequestContext{HTTP: events.LambdaFunctionURLRequestContextHTTPDescription{Method: "POST", Path: rnsv1connect.PhoneServicePressProcedure}},
	})
	answered, buffered := said.(events.LambdaFunctionURLResponse)
	if err != nil || !buffered || !answered.IsBase64Encoded {
		t.Fatalf("PhoneService answered %#v: %v", said, err)
	}
	// 「[Opus 5.5] Read as the phone reads it: base64 off, then gzip off where the answer says it is gzipped.」
	raw, err := base64.StdEncoding.DecodeString(answered.Body)
	if err != nil {
		t.Fatalf("PhoneService's body is no base64: %v", err)
	}
	if answered.Headers["Content-Encoding"] == "gzip" {
		unzipped, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("PhoneService's body is no gzip: %v", err)
		}
		if raw, err = io.ReadAll(unzipped); err != nil {
			t.Fatalf("PhoneService's gzip did not read: %v", err)
		}
	}
	if answered.StatusCode != http.StatusUnauthorized || !strings.Contains(string(raw), "unauthenticated") || !strings.Contains(string(raw), "REASON_UNKNOWN") {
		t.Fatalf("PhoneService answered %d %v: %s", answered.StatusCode, answered.Headers, raw)
	}
}

// 「[Opus 5.5] A press through PhoneService, asked for gzip as the phone asks: its answer reads, and says when the」
// 「[Opus 5.5] activity closes, its 5 minutes on.」
func TestAPressThroughThePhonesDoorReadsAsThePhoneReadsIt(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	phones := &service{store: s.store, now: clock.now, phones: "master"}
	said, err := phones.phoneService()(context.Background(), events.LambdaFunctionURLRequest{
		RawPath:        "/" + rnsv1connect.PhoneServicePressProcedure[1:],
		Headers:        map[string]string{"content-type": "application/json", "accept-encoding": "gzip", "authorization": "Bearer " + PhoneSecret("master", "phone")},
		Body:           `{"phone":"phone","start":"` + start + `","proposal":"Restart?","option":"yes","action":{"action":{"name":"decided"}}}`,
		RequestContext: events.LambdaFunctionURLRequestContext{HTTP: events.LambdaFunctionURLRequestContextHTTPDescription{Method: "POST", Path: rnsv1connect.PhoneServicePressProcedure}},
	})
	answered, buffered := said.(events.LambdaFunctionURLResponse)
	if err != nil || !buffered || !answered.IsBase64Encoded || answered.StatusCode != http.StatusOK {
		t.Fatalf("PhoneService answered %#v: %v", said, err)
	}
	raw, err := base64.StdEncoding.DecodeString(answered.Body)
	if err != nil {
		t.Fatalf("PhoneService's body is no base64: %v", err)
	}
	if answered.Headers["Content-Encoding"] == "gzip" {
		unzipped, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("PhoneService's body is no gzip: %v", err)
		}
		if raw, err = io.ReadAll(unzipped); err != nil {
			t.Fatalf("PhoneService's gzip did not read: %v", err)
		}
	}
	var pressed struct {
		Closes time.Time `json:"closes"`
	}
	if err := json.Unmarshal(raw, &pressed); err != nil || !pressed.Closes.Equal(clock.now().Add(5*time.Minute)) || k[caller+"/garden"].Closes != pressed.Closes.Unix() {
		t.Fatalf("the press read %s (%v); kept %+v", raw, err, k[caller+"/garden"])
	}
}

// "A token that arrives for an activity already over ends it on the phone."
func TestATokenForAStartThatIsOverEndsItOnThePhone(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	going := *k[caller+"/garden"]
	earlier := caller + "/garden#0000000000000000"
	if said := s.hear(context.Background(), heard{Phone: "phone", Activity: earlier, Token: "the-earlier-starts"}); said.Status != http.StatusOK {
		t.Fatalf("the token of a start that is over was answered %+v", said)
	}
	told := len(a.told)
	if err := s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(a.told) != told+1 {
		t.Fatalf("Apple was told %+v", a.told[told:])
	}
	end := a.told[told]
	if end.Token != "the-earlier-starts" || end.Event != eventEnd || end.Dismissal != clock.now().Unix() || end.Priority != 10 || string(end.State) != `{"a2ui":[]}` {
		t.Fatalf("Apple was told %+v", end)
	}
	if !k[overID(earlier)].Ended {
		t.Fatalf("the start that is over was not kept ended: %+v", k[overID(earlier)])
	}
	if now := k[caller+"/garden"]; now.Ended || now.Token != going.Token || now.Start != going.Start || start == earlier {
		t.Fatalf("the start going was touched: %+v", now)
	}
	// 「[Opus 5.5] Ended once, it is not ended again on the next call.」
	if err := s.endOverdue(context.Background()); err != nil || len(a.told) != told+1 {
		t.Fatalf("ended again: %v, %+v", err, a.told[told:])
	}
}

// "An end can be said only while it is unanswered."
func TestAnEndOfWhatIsAnsweredIsRefusedAndTheServiceEndsItAfterItsTime(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusOK {
		t.Fatalf("the press was answered %+v", said)
	}
	told := len(a.told)
	_, err := calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED)
	if len(a.told) != told || k[caller+"/garden"].Ended {
		t.Fatalf("an end of what is answered reached Apple %+v, kept %+v", a.told[told:], k[caller+"/garden"])
	}
	// 「[Opus 5.5] It stays its 5 minutes, and the service ends it.」
	clock.t = clock.t.Add(stays + time.Second)
	if err := s.endOverdue(context.Background()); err != nil || !k[caller+"/garden"].Ended || len(a.told) != told+1 || a.told[told].Event != eventEnd {
		t.Fatalf("after its time it was not ended: %v, %+v", err, a.told[told:])
	}
}

// "From the end on, no press is taken." (rns.proto)
func TestAnAnswerOfWhatEndedUnansweredSaysItEnded(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	askedOf(t, s, calls, "garden", "Restart?")
	if read, err := calls.Answer(context.Background(), &rnsv1.AnswerRequest{Activity: "garden"}); err != nil || read.GetAnswer() != nil {
		t.Fatalf("while it is going and unanswered, Answer read %v, %v", read, err)
	}
	clock.t = clock.t.Add(time.Duration(s.rules.MaxHours)*time.Hour + time.Minute)
	if err := s.endOverdue(context.Background()); err != nil || !k[caller+"/garden"].Ended {
		t.Fatalf("it was not ended: %v", err)
	}
	_, err := calls.Answer(context.Background(), &rnsv1.AnswerRequest{Activity: "garden"})
	refusedWith(t, err, connect.CodeNotFound, rnsv1.Reason_REASON_ENDED)
}

// 「[Opus 5.5] pressedBeforeEnding is the store with a press landing just before the end is taken on its way.」
type pressedBeforeEnding struct {
	kept
	press func()
}

func (p pressedBeforeEnding) ending(ctx context.Context, id, start string, at int64) (bool, error) {
	p.press()
	return p.kept.ending(ctx, id, start, at)
}

// "An end can be said only while it is unanswered."
// 「[Opus 5.5] A press that lands after End read the activity, and before Apple is told, refuses the end.」
func TestAPressBetweenAnEndsReadAndItsSendRefusesTheEnd(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	s.store = pressedBeforeEnding{kept: k, press: func() {
		if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusOK {
			t.Fatalf("the press was answered %+v", said)
		}
	}}
	told := len(a.told)
	_, err := calls.End(context.Background(), ending(t, "garden"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED)
	if kept := k[caller+"/garden"]; len(a.told) != told || kept.Ended || kept.Answered != "yes" || kept.Ending != 0 {
		t.Fatalf("the end reached Apple %+v; kept %+v", a.told[told:], kept)
	}
}

// 「[Opus 5.5] While an end is on its way no press is taken; one Apple did not take is given back, and presses are again.」
func TestAnEndOnItsWayRefusesAPressAndOneAppleRefusedIsGivenBack(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	start := askedOf(t, s, calls, "garden", "Restart?")
	k[caller+"/garden"].Ending = clock.now().Unix()
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status == http.StatusOK {
		t.Fatalf("a press was taken while an end was on its way: %+v", said)
	}
	k[caller+"/garden"].Ending = 0
	a.no = &refused{Status: http.StatusBadRequest, Reason: "BadDeviceToken"}
	if _, err := calls.End(context.Background(), ending(t, "garden")); err == nil {
		t.Fatal("an end Apple refused was answered as done")
	}
	a.no = nil
	if kept := k[caller+"/garden"]; kept.Ended || kept.Ending != 0 {
		t.Fatalf("the end Apple refused was not given back: %+v", kept)
	}
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusOK {
		t.Fatalf("after the end was given back the press was answered %+v", said)
	}
}
