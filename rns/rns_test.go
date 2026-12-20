package rns

import (
	"encoding/json"
	"reflect"
	"testing"

	errorv1 "github.com/teranos/ios-common/rns/sacred/error/v1"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	sacred "github.com/teranos/sacred-error"
	"google.golang.org/protobuf/encoding/protojson"
)

// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
// 「[Fable 5.2] The Error sacred-error makes is the contract's Error: put in an answer and read back, it is the same.」
func TestTheErrorCrossesIntoTheContractUnchanged(t *testing.T) {
	made := sacred.From("remote-notification-service").Make(sacred.What{
		Severity: sacred.Warn, Context: sacred.Context{Surface: "activity feed"},
		Title: "the feed of garden was not displayed", Why: "a newer feed took its place",
		Code: sacred.Code{Domain: "rns", Reason: "replaced"}, Raw: "",
	})
	whole, err := json.Marshal(made)
	if err != nil {
		t.Fatal(err)
	}
	var typed errorv1.Error
	if err := protojson.Unmarshal(whole, &typed); err != nil {
		t.Fatalf("the Error is not the contract's: %v\n%s", err, whole)
	}
	said, err := protojson.Marshal(&rnsv1.FeedResponse{Outcome: &rnsv1.FeedResponse_Replaced{Replaced: &rnsv1.Replaced{Error: &typed}}})
	if err != nil {
		t.Fatal(err)
	}
	var crossed struct {
		Replaced struct{ Error json.RawMessage } `json:"replaced"`
	}
	if err := json.Unmarshal(said, &crossed); err != nil {
		t.Fatal(err)
	}
	var before, after any
	if err := json.Unmarshal(whole, &before); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(crossed.Replaced.Error, &after); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("it changed on the way:\nmade    %s\ncrossed %s", whole, crossed.Replaced.Error)
	}
	var back sacred.Error
	if err := json.Unmarshal(crossed.Replaced.Error, &back); err != nil || back.ID() != made.ID() {
		t.Fatalf("the caller does not read it back: %v", err)
	}
}
