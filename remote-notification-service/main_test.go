package main

import (
	"bytes"
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	sacred "github.com/teranos/sacred-error"
)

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
