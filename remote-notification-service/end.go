package main

import (
	"context"
	"errors"
	"strings"
	"time"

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
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err)))
	}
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
	lasts := time.Duration(s.rules.MaxHours) * time.Hour
	switch {
	// 「[Opus 5.5] A start Apple never took, and no phone gave a token for, once untold has passed, was never started.」
	case kept == nil || (!kept.Sent && kept.Started <= now.Add(-untold).Unix()):
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_NEVER_STARTED, "%s was never started here", name)))
	case said.GetStart() != "" && said.GetStart() != id+"#"+kept.Start:
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_STARTED_ANEW, "%s was started anew since %s", name, said.GetStart())))
	case kept.Ended:
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_ENDED, "%s was ended", name)))
	case now.Sub(time.Unix(kept.Started, 0)) >= lasts:
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s is past its %d hours", name, s.rules.MaxHours)))
	case kept.Ends != 0 && kept.Ends <= now.Unix():
		return nil, refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s ended at %s, the time its start gave", name, time.Unix(kept.Ends, 0).UTC().Format(time.RFC3339))))
	// 「[Fable 5.2] Until it is said, the activity cannot be fed, asked or ended.」
	case kept.Token == "":
		return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_AGAIN, "%s's phone has not said the activity's own token yet", name)))
	}
	t.Token = kept.Token
	// 「[Opus 5.5] At priority 10 only while the hour's are not spent (rules, MaxUrgentPerHour), as every send」
	// 「[Opus 5.5] here; past them the end goes at 5, and still goes.」
	hourAgo := now.Add(-time.Hour).Unix()
	urgent := 0
	for _, at := range kept.Urgent {
		if at > hourAgo {
			urgent++
		}
	}
	// 「[Opus 5.5] The send at 10 is kept before Apple is told, in one step with the sends it was read with: an End」
	// 「[Opus 5.5] that another took the hour's last one from meanwhile goes at 5.」
	if urgent >= s.rules.MaxUrgentPerHour {
		t.Priority = 5
	} else if took, err := s.store.urgent(ctx, id, kept.Start, len(kept.Urgent), kept.Sends, now.Unix()); err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "its send at priority 10 was not kept, and Apple was not told: %v", err)))
	} else if !took {
		t.Priority = 5
	}
	if _, err := s.apple.send(ctx, t); err != nil {
		var no *refused
		errors.As(err, &no)
		// 「[Opus 5.5] What Apple did not take changed nothing: its send at 10 is given back, a gone token's too, as」
		// 「[Opus 5.5] the phone may have said another meanwhile, and where it could not be, the refusal says that too.」
		back := ""
		if t.Priority == 10 {
			switch given, err := s.store.unurgent(ctx, id, kept.Start, now.Unix()); {
			case err != nil:
				back = ", and its send at priority 10 was not given back: " + err.Error()
			case !given:
				back = ", and its send at priority 10 was not found to give back"
			}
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
