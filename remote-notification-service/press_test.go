package main

import (
	"context"
	"fmt"
	"net/http"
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
	if said := s.pressed(context.Background(), pressing(start, "Restart?", "yes")); said.Status != http.StatusConflict {
		t.Fatalf("a press past its time was answered %+v", said)
	}
	if k[caller+"/garden"].Answered != "" {
		t.Fatalf("kept %+v", k[caller+"/garden"])
	}
}
