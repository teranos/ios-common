package main

import (
	"context"
	"errors"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Fable 5.2] Ask displays a proposal the person answers with a press.」
// "same rule for approval, but for an approval a feed needs to have been displayed first."
// 「[Fable 5.2] It asks of the feed displayed: a feed was displayed since the last proposal, and it is the one this」
// 「[Fable 5.2] names. A feed waiting or on its way is displayed first, and the ask waits for it. One proposal is」
// 「[Fable 5.2] asked at a time.」
// "a deny can be followed up by a different proposal"
// 「[Fable 5.2] The same proposal asked again is the same asking: nothing is sent twice.」
func (s *service) Ask(ctx context.Context, said *rnsv1.AskRequest) (*rnsv1.AskResponse, error) {
	const surface = rnsv1connect.ActivityServiceAskProcedure
	caller, _ := ctx.Value(callerKey{}).(string)
	name, proposal, of := said.GetActivity(), said.GetProposal(), said.GetOf()
	title := name + " asked nothing"
	switch {
	case caller == "":
		return nil, refusal(connect.CodeUnauthenticated, origin.Make(not(surface, title, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked")))
	case name == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "an activity asked nothing", rnsv1.Reason_REASON_INVALID, "an activity is named by the caller, and this names none")))
	case proposal == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "a proposal is named, which a press answers, and this names none")))
	case of == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "an ask names the feed it asks of, and this names none")))
	case len(said.GetA2Ui()) == 0:
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "an ask says its question and options, and this has no a2ui")))
	}
	id := caller + "/" + name
	state, err := displayed(name, said.GetA2Ui())
	if err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "its a2ui did not marshal: %v", err)))
	}
	// 「[Opus 5.5] A proposal alerts: the locked phone wakes with the question.」
	t := told{Event: eventUpdate, State: state, Title: name + " asks", Body: proposal, Priority: 10}
	if body, err := t.body(s.now().Unix()); err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "what Apple is to be told did not marshal: %v", err)))
	} else if len(body) > atMost {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)))
	}
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err)))
	}
	if no := s.standing(name, id, "", kept, s.now()); no != nil && !tokenSoon(no, kept) {
		return nil, refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	start := kept.Start
	ticket, err := newTicket()
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the proposal was given no ticket: %v", err)))
	}
	taken, read, no := s.askTurn(ctx, name, id, start, ticket, proposal, of)
	switch {
	case no != nil:
		return nil, refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	case taken == nil:
		return &rnsv1.AskResponse{At: timestamppb.New(time.UnixMilli(read.AskedAt))}, nil
	}
	now := s.now()
	t.Token, t.Since = taken.Token, taken.Started
	if t.Priority, err = s.priority(ctx, id, taken, now); err != nil {
		why := "its send at priority 10 was not kept, and Apple was not told: " + err.Error()
		if err := s.store.unput(context.WithoutCancel(ctx), id, ticket); err != nil {
			why += ", and it was not taken off its way: " + err.Error()
		}
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "%s", why)))
	}
	if _, err := s.apple.send(ctx, t); err != nil {
		var no *refused
		errors.As(err, &no)
		// 「[Opus 5.5] What Apple did not take changed nothing: nothing is asked, and the feed asked of is still」
		// 「[Opus 5.5] the one displayed.」
		back := ""
		if t.Priority == 10 {
			back = s.giveBack(context.WithoutCancel(ctx), id, start, now)
		}
		if err := s.store.unput(context.WithoutCancel(ctx), id, ticket); err != nil {
			back += ", and it was not taken off its way: " + err.Error()
		}
		if no == nil {
			return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_AGAIN, "%v%s", err, back)))
		}
		if no.Gone {
			if _, err := s.store.over(context.WithoutCancel(ctx), id, start, holding(taken.Token), nil); err != nil {
				back += ", and it was not kept as over: " + err.Error()
			}
		}
		return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", no, back)))
	}
	// 「[Fable 5.2] When Apple took it.」
	took := s.now()
	written, err := s.store.asked(context.WithoutCancel(ctx), id, start, ticket, proposal, state, took.UnixMilli(), read.Asked != "")
	switch {
	case err != nil:
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, name+" asked, and it was not kept so", rnsv1.Reason_REASON_FAILED, "Apple took the proposal, and it was not kept: %v", err)))
	case !written:
		if err := s.store.unput(context.WithoutCancel(ctx), id, ticket); err != nil {
			return nil, refusal(connect.CodeInternal, origin.Make(not(surface, name+" asked, and it was not kept so", rnsv1.Reason_REASON_FAILED, "Apple took the proposal, %s was ended or started anew meanwhile, and it was not taken off its way: %v", name, err)))
		}
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_ENDED, "Apple took the proposal, and %s was ended or started anew as it did", name)))
	}
	return &rnsv1.AskResponse{At: timestamppb.New(took)}, nil
}

// 「[Opus 5.5] askTurn waits until the proposal may be asked, and takes it on its way to Apple: the activity as」
// 「[Opus 5.5] taken and as read, nil taken where the same proposal is asked already, or why it will never be.」
func (s *service) askTurn(ctx context.Context, name, id, start, ticket, proposal, of string) (*activity, *activity, *why) {
	for {
		a, err := s.store.current(ctx, id)
		now := s.now()
		switch {
		case err != nil:
			return nil, nil, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read while the proposal waited: %v", err)
		case a != nil && a.Start != start:
			return nil, nil, because(connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW, "%s was started anew while the proposal waited", name)
		}
		no := s.standing(name, id, "", a, now)
		token := tokenSoon(no, a)
		if no != nil && !token {
			return nil, nil, no
		}
		pause := looks
		onItsWay := a.Sending != "" && a.SendingAt > now.Add(-onItsWayAtMost).UnixMilli()
		due := time.UnixMilli(max(a.Put, a.Started*1000)).Add(s.rules.FeedEvery)
		switch {
		case a.Asked == proposal:
			return nil, a, nil
		case a.Asked != "" && a.Answered == "":
			return nil, nil, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ASKING, "%s asks %q, which has no answer yet", name, a.Asked)
		case a.Asked != "" && a.FollowUps >= s.rules.MaxFollowUps:
			return nil, nil, because(connect.CodeResourceExhausted, rnsv1.Reason_REASON_FOLLOWED_UP, "%s was followed up %d times, and %d is the most", name, a.FollowUps, s.rules.MaxFollowUps)
		// 「[Fable 5.2] A feed waiting or on its way is displayed first, and the ask waits for it.」
		case token || a.Queued != "" || onItsWay:
		case a.Fed == "":
			return nil, nil, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_FEED, "no feed of %s was displayed since the last proposal", name)
		case a.Fed != of:
			return nil, nil, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ANOTHER_FEED, "%s displays %q, and this asks of %q", name, a.Fed, of)
		case !now.Before(due):
			taken, err := s.store.reserveAsk(ctx, id, start, ticket, of, a, now.Add(-s.rules.FeedEvery).UnixMilli(), now.Add(-onItsWayAtMost).UnixMilli(), now.UnixMilli())
			switch {
			case err != nil:
				return nil, nil, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the proposal was not taken on its way: %v", err)
			case taken != nil:
				return taken, a, nil
			}
		case due.Sub(now) < pause:
			pause = due.Sub(now)
		}
		if err := s.wait(ctx, pause); err != nil {
			if token {
				return nil, nil, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%s, and the call's time ran out waiting for it: %v", no.why, err)
			}
			return nil, nil, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "the call's time ran out while the proposal waited its turn: %v", err)
		}
	}
}
