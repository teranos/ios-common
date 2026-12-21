package main

import (
	"context"
	"errors"
	"log"
	"strings"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Fable 5.2] End takes the activity off the phone. From the end on, no press is taken.」
// 「[Opus 5.5] Apple is told first, and the end is kept after: what Apple did not take changed nothing, and the」
// 「[Opus 5.5] same call may be made again.」
func (s *service) End(ctx context.Context, said *rnsv1.EndRequest) (*rnsv1.EndResponse, error) {
	const surface = rnsv1connect.ActivityServiceEndProcedure
	caller, _ := ctx.Value(callerKey{}).(string)
	name := said.GetActivity()
	title := name + " was not ended"
	now := s.now()
	switch {
	case caller == "":
		return nil, refusal(connect.CodeUnauthenticated, origin.Make(not(surface, title, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked")))
	case name == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "an activity was not ended", rnsv1.Reason_REASON_INVALID, "an activity is named by the caller, and this names none")))
	case len(said.GetA2Ui()) == 0:
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "an end says what it displays last, and this has no a2ui")))
	}
	id := caller + "/" + name
	if named := said.GetStart(); named != "" && !strings.HasPrefix(named, id+"#") {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "%s is no start of %s", named, name)))
	}
	kept, no := s.settled(ctx, id)
	if no != nil {
		return nil, refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	now = s.now()
	state, err := displayed(name, said.GetA2Ui())
	if err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "its a2ui did not marshal: %v", err)))
	}
	t := told{Event: eventEnd, State: state, Dismissal: now.Unix(), Priority: 10}
	if body, err := t.body(now.Unix()); err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "what Apple is to be told did not marshal: %v", err)))
	} else if len(body) > atMost {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)))
	}
	if no := s.standing(name, id, said.GetStart(), kept, now); no != nil {
		return nil, refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	// "An end can be said only while it is unanswered."
	if kept.Answered != "" {
		return nil, refusal(connect.CodeFailedPrecondition, origin.Make(not(surface, title, rnsv1.Reason_REASON_ANSWERED, "%q was answered %q: it stays its time, and the service ends it", kept.Asked, kept.Answered)))
	}
	// 「[Opus 5.5] The end is taken on its way before Apple is told, only while nothing answered it: a press that」
	// 「[Opus 5.5] came since refuses it, and none is taken while it stands. Apple not told or not taking it, it is」
	// 「[Opus 5.5] given back.」
	switch taken, err := s.store.ending(ctx, id, kept.Start, now.Unix()); {
	case err != nil:
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the end was not taken on its way, and Apple was not told: %v", err)))
	case !taken:
		return nil, refusal(connect.CodeFailedPrecondition, origin.Make(not(surface, title, rnsv1.Reason_REASON_ANSWERED, "%q was answered, or the start is over, since it was read: it stays its time, and the service ends it", kept.Asked)))
	}
	toldApple := false
	defer func() {
		if !toldApple {
			if err := s.store.unending(context.WithoutCancel(ctx), id, kept.Start); err != nil {
				log.Printf("the end of %s#%s Apple did not take was not given back: %v", id, kept.Start, err)
			}
		}
	}()
	t.Token = kept.Token
	if t.Priority, err = s.priority(ctx, id, kept, now); err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "its send at priority 10 was not kept, and Apple was not told: %v", err)))
	}
	if _, err := s.apple.send(ctx, t); err != nil {
		var no *refused
		errors.As(err, &no)
		// 「[Opus 5.5] What Apple did not take changed nothing: its send at 10 is given back, a gone token's too, as」
		// 「[Opus 5.5] the phone may have said another meanwhile, and where it could not be, the refusal says that too.」
		back := ""
		if t.Priority == 10 {
			back = s.giveBack(ctx, id, kept.Start, now)
		}
		if no == nil {
			return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_AGAIN, "%v%s", err, back)))
		}
		// 「[Opus 5.5] A token Apple says is gone is on no phone: the activity is over, and kept so, with what it」
		// 「[Opus 5.5] displayed. Only while that is its token still: one the phone said since is not the one gone.」
		if no.Gone {
			if _, err := s.store.over(ctx, id, kept.Start, holding(kept.Token), nil); err != nil {
				return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_APPLE_REFUSED, "%v, and it was not kept as over: %v", no, err)))
			}
		}
		return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", no, back)))
	}
	toldApple = true
	// 「[Fable 5.2] When Apple took it.」
	took := s.now()
	ended, err := s.store.over(ctx, id, kept.Start, nil, state)
	switch {
	case err != nil:
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, name+" was ended, and not kept so", rnsv1.Reason_REASON_FAILED, "Apple took the end, and it was not kept: %v", err)))
	case !ended:
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_STARTED_ANEW, "Apple took the end of the start before, and %s was started anew since", name)))
	}
	return &rnsv1.EndResponse{At: timestamppb.New(took)}, nil
}
