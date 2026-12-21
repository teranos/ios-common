package main

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Fable 5.2] Press is the person's answer. The first press on the proposal asked is its answer. The same option」
// 「[Fable 5.2] pressed again is the same answer.」
// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
func (s *service) pressed(ctx context.Context, h heard) answer {
	at := strings.LastIndex(h.Activity, "#")
	switch {
	case h.Phone == "":
		return refuse(http.StatusBadRequest, "a phone says which it is, and this does not")
	case at < 0 || at == len(h.Activity)-1:
		return refuse(http.StatusBadRequest, "%q is no name the service gave a start", h.Activity)
	case !json.Valid(h.Action):
		return refuse(http.StatusBadRequest, "a press is A2UI's action, and this is no JSON")
	}
	var stands struct {
		Action struct {
			Context struct {
				Stands struct {
					Option string `json:"option"`
				} `json:"stands"`
				// 「[Opus 5.5] The proposal the press was made on, as its caller named it on the surface.」
				Proposal string `json:"proposal"`
			} `json:"context"`
		} `json:"action"`
	}
	if err := json.Unmarshal(h.Action, &stands); err != nil {
		return refuse(http.StatusBadRequest, "a press is A2UI's action, and this is none: %v", err)
	}
	id, start, chose, proposal := h.Activity[:at], h.Activity[at+1:], stands.Action.Context.Stands.Option, stands.Action.Context.Proposal
	if proposal == "" || chose == "" {
		return refuse(http.StatusBadRequest, "a press says the proposal it answers and the option pressed, and this lacks one")
	}
	k, err := s.store.current(ctx, id)
	if err != nil {
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	}
	now := s.now()
	switch {
	case k == nil || k.Phone != h.Phone || k.Start != start:
		return refuse(http.StatusNotFound, "%s is not the start going on %s here", h.Activity, h.Phone)
	// 「[Opus 5.5] The same option said again, its answer lost on the way back: still the answer it gave.」
	case k.Asked == proposal && k.Answered == chose:
		return answer{Status: http.StatusOK}
	case k.Asked == proposal && k.Answered != "":
		return refuse(http.StatusConflict, "%s was answered %q already; %q is not taken", h.Activity, k.Answered, chose)
	case k.Asked != proposal:
		return refuse(http.StatusConflict, "%s asks another proposal now; this press was on one before it, and is not taken", h.Activity)
	case k.Ended || (k.Ends != 0 && k.Ends <= now.Unix()) || (k.Closes != 0 && k.Closes <= now.Unix()):
		return refuse(http.StatusConflict, "%s is over or past its time; the press came after, and is not taken", h.Activity)
	}
	// 「[Opus 5.5] Its 5 minutes from the answer, never past the time its start gave.」
	closes := now.Add(s.rules.Stays).Unix()
	if k.Ends != 0 && k.Ends < closes {
		closes = k.Ends
	}
	took, err := s.store.answer(ctx, id, start, proposal, chose, h.Action, closes)
	switch {
	case err != nil:
		return refuse(http.StatusInternalServerError, "the press was not kept: %v", err)
	case !took:
		return refuse(http.StatusConflict, "%s changed as it was pressed; the press is not taken", h.Activity)
	}
	return answer{Status: http.StatusOK}
}

// 「[Fable 5.2] Answer reads the answer to the proposal asked last.」
func (s *service) Answer(ctx context.Context, said *rnsv1.AnswerRequest) (*rnsv1.AnswerResponse, error) {
	const surface = rnsv1connect.ActivityServiceAnswerProcedure
	caller, _ := ctx.Value(callerKey{}).(string)
	name := said.GetActivity()
	title := name + "'s answer was not read"
	switch {
	case caller == "":
		return nil, refusal(connect.CodeUnauthenticated, origin.Make(not(surface, title, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked")))
	case name == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "no answer was read", rnsv1.Reason_REASON_INVALID, "an activity is named by the caller, and this names none")))
	}
	id := caller + "/" + name
	k, err := s.store.current(ctx, id)
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err)))
	}
	if k == nil {
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_NEVER_STARTED, "%s was never started", name)))
	}
	read := &rnsv1.AnswerResponse{Start: id + "#" + k.Start, Proposal: k.Asked}
	if k.Answered == "" {
		return read, nil
	}
	var action map[string]any
	if err := json.Unmarshal(k.Answer, &action); err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the press kept is no JSON object: %v", err)))
	}
	whole, err := structpb.NewStruct(action)
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the press kept did not read as a Struct: %v", err)))
	}
	read.Answer = &rnsv1.Answer{Option: k.Answered, Action: whole, Closes: timestamppb.New(time.Unix(k.Closes, 0))}
	return read, nil
}
