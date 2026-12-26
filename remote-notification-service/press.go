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
	_, no := s.press(ctx, h.Phone, h.Activity, stands.Action.Context.Proposal, stands.Action.Context.Stands.Option, h.Action)
	if no != nil {
		return refuse(statusOf(no.code), "%s", no.why)
	}
	return answer{Status: http.StatusOK}
}

// 「[Opus 5.5] statusOf is the HTTP status legacyPhone gives a refusal the contract names by its code.」
func statusOf(code connect.Code) int {
	switch code {
	case connect.CodeInvalidArgument:
		return http.StatusBadRequest
	case connect.CodeNotFound:
		return http.StatusNotFound
	case connect.CodeFailedPrecondition:
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

// 「[Opus 5.5] press keeps option, pressed on phone on the start named named, as the answer to proposal: when the」
// 「[Opus 5.5] activity closes, or why it was not taken.」
func (s *service) press(ctx context.Context, phone, named, proposal, chose string, action json.RawMessage) (int64, *why) {
	at := strings.LastIndex(named, "#")
	switch {
	case phone == "":
		return 0, because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a phone says which it is, and this does not")
	case at < 0 || at == len(named)-1:
		return 0, because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "%q is no name the service gave a start", named)
	// "no, i also dont see simple questions bypassing face id"
	case strings.HasPrefix(named, approvalKept):
		return 0, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FACE, "%s is an approval, and an option pressed is no answer to it", named)
	case strings.HasPrefix(named, a2a2hKept):
		return 0, s.pressOnMessage(ctx, phone, named[:at], named[at+1:], chose, action)
	case proposal == "" || chose == "":
		return 0, because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a press says the proposal it answers and the option pressed, and this lacks one")
	case !json.Valid(action):
		return 0, because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a press is A2UI's action, and this is no JSON")
	}
	id, start := named[:at], named[at+1:]
	k, err := s.store.current(ctx, id)
	if err != nil {
		return 0, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err)
	}
	now := s.now()
	switch {
	case k == nil || k.Phone != phone || k.Start != start:
		return 0, because(connect.CodeNotFound, rnsv1.Reason_REASON_NOT_GOING, "%s is not the start going on %s here", named, phone)
	// 「[Opus 5.5] The same option said again, its answer lost on the way back: still the answer it gave.」
	case k.Asked == proposal && k.Answered == chose:
		return k.Closes, nil
	case k.Asked == proposal && k.Answered != "":
		return 0, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANSWERED_ALREADY, "%s was answered %q already; %q is not taken", named, k.Answered, chose)
	case k.Asked != proposal:
		return 0, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ASKING, "%s asks another proposal now; this press was on one before it, and is not taken", named)
	case k.Ended:
		return 0, because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended; the press came after, and is not taken", named)
	case (k.Ends != 0 && k.Ends <= now.Unix()) || (k.Closes != 0 && k.Closes <= now.Unix()):
		return 0, because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s is past its time; the press came after, and is not taken", named)
	}
	// 「[Opus 5.5] Its 5 minutes from the answer, never past the time its start gave.」
	closes := now.Add(stays).Unix()
	if k.Ends != 0 && k.Ends < closes {
		closes = k.Ends
	}
	took, err := s.store.answer(ctx, id, start, proposal, chose, action, closes, now.Add(-untold).Unix())
	switch {
	case err != nil:
		return 0, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the press was not kept: %v", err)
	case !took:
		return 0, because(connect.CodeAborted, rnsv1.Reason_REASON_AGAIN, "%s changed as it was pressed; the press is not taken", named)
	}
	return closes, nil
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
	// "From the end on, no press is taken." (rns.proto)
	// 「[Opus 5.5] Over and unanswered, nothing will answer it: the caller reading it is told so, and stops.」
	if k.Ended && k.Answered == "" {
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_ENDED, "%s was ended, and %q was not answered", id+"#"+k.Start, k.Asked)))
	}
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
