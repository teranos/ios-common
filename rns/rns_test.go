package rns

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	errorv1 "github.com/teranos/ios-common/rns/sacred/error/v1"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	sacred "github.com/teranos/sacred-error"
	"google.golang.org/protobuf/encoding/protojson"
)

// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
// 「[Fable 5.2] The Error sacred-error makes is the contract's Error: put in an answer and read back, it is」
// 「[Fable 5.2] the same. Its time is the same moment, written with the digits the contract's JSON writes:」
// 「[Fable 5.2] sacred-error leaves a moment's last zeros out, and the contract's JSON writes 3, 6 or 9.」
func TestTheErrorCrossesIntoTheContractUnchanged(t *testing.T) {
	made := sacred.From("remote-notification-service").Make(sacred.What{
		Severity: sacred.Warn, Context: sacred.Context{Surface: "activity feed"},
		Title: "the feed of garden was not displayed", Why: "a newer feed took its place",
		Code: sacred.Code{Domain: "rns", Reason: "replaced"},
	})
	now, err := json.Marshal(made)
	if err != nil {
		t.Fatal(err)
	}
	for name, at := range map[string]string{
		"at the moment it was made":       "",
		"at a moment written in 8 digits": "2026-12-20T13:14:25.87621618Z",
		"at a moment written in none":     "2026-12-20T13:14:25Z",
	} {
		t.Run(name, func(t *testing.T) {
			whole := now
			if at != "" {
				whole = withTime(t, now, at)
			}
			var typed errorv1.Error
			if err := protojson.Unmarshal(whole, &typed); err != nil {
				t.Fatalf("the Error is not the contract's: %v\n%s", err, whole)
			}
			said, err := protojson.Marshal(&rnsv1.FeedResponse{Outcome: &rnsv1.FeedResponse_Replaced{Replaced: &rnsv1.Replaced{Error: &typed}}})
			if err != nil {
				t.Fatal(err)
			}
			var answered struct {
				Replaced struct{ Error json.RawMessage } `json:"replaced"`
			}
			if err := json.Unmarshal(said, &answered); err != nil {
				t.Fatal(err)
			}
			crossed := answered.Replaced.Error

			before, madeAt := apartFromItsTime(t, whole)
			after, crossedAt := apartFromItsTime(t, crossed)
			if !reflect.DeepEqual(before, after) {
				t.Fatalf("it changed on the way:\nmade    %s\ncrossed %s", whole, crossed)
			}
			if !madeAt.Equal(crossedAt) {
				t.Fatalf("its time changed on the way: made at %s, crossed at %s", madeAt, crossedAt)
			}
			var back sacred.Error
			if err := json.Unmarshal(crossed, &back); err != nil {
				t.Fatalf("the caller does not read it back: %v\n%s", err, crossed)
			}
			if back.ID() != made.ID() || back.Why() != made.Why() || back.Location() != made.Location() {
				t.Fatalf("the caller reads back another Error:\nmade    %s\ncrossed %s", whole, crossed)
			}
		})
	}
}

// 「[Fable 5.2] withTime is the Error whole, made at the moment at says.」
func withTime(t *testing.T, whole []byte, at string) []byte {
	t.Helper()
	var held map[string]any
	if err := json.Unmarshal(whole, &held); err != nil {
		t.Fatal(err)
	}
	held["at"] = at
	said, err := json.Marshal(held)
	if err != nil {
		t.Fatal(err)
	}
	return said
}

// 「[Fable 5.2] apartFromItsTime is everything the Error says but its time, and its time as the moment it is.」
func apartFromItsTime(t *testing.T, whole []byte) (map[string]any, time.Time) {
	t.Helper()
	var held map[string]any
	if err := json.Unmarshal(whole, &held); err != nil {
		t.Fatal(err)
	}
	said, is := held["at"].(string)
	if !is {
		t.Fatalf("the Error says no time: %s", whole)
	}
	at, err := time.Parse(time.RFC3339Nano, said)
	if err != nil {
		t.Fatalf("the Error's time is no time: %v", err)
	}
	delete(held, "at")
	return held, at
}
