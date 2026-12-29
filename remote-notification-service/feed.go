package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Opus 5.5] How often a feed waiting its turn, or an End waiting for a feed on its way, looks again.」
const looks = 250 * time.Millisecond

// 「[Opus 5.5] A feed on its way longer than this was cut off before it said whether Apple took it: a call is」
// 「[Opus 5.5] held 20 seconds at most (tofu/main.tf), and nothing waits for it after.」
const onItsWayAtMost = 30 * time.Second

// 「[Opus 5.5] why is a refusal before it is made: its code, its reason, and what it says.」
type why struct {
	code   connect.Code
	reason rnsv1.Reason
	why    string
}

func because(code connect.Code, reason rnsv1.Reason, format string, args ...any) *why {
	return &why{code: code, reason: reason, why: fmt.Sprintf(format, args...)}
}

// 「[Opus 5.5] standing answers why kept, the activity name, cannot be fed or ended at now, or nil where it can.」
// 「[Opus 5.5] Where a call names a start, only that start stands.」
func (s *service) standing(name, id, named string, kept *activity, now time.Time) *why {
	switch {
	// 「[Opus 5.5] A start Apple never took, and no phone gave a token for, once untold has passed, was never started.」
	case kept == nil || (!kept.Sent && kept.Started <= now.Add(-untold).Unix()):
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED, "%s was never started here", name)
	case named != "" && named != id+"#"+kept.Start:
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW, "%s was started anew since %s", name, named)
	case kept.Ended:
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended", name)
	case now.Sub(time.Unix(kept.Started, 0)) >= time.Duration(s.rules.MaxHours)*time.Hour:
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s is past its %d hours", name, s.rules.MaxHours)
	// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
	case kept.Closes != 0 && kept.Closes <= now.Unix():
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s stayed its time after the answer, until %s", name, time.Unix(kept.Closes, 0).UTC().Format(time.RFC3339))
	case kept.Ends != 0 && kept.Ends <= now.Unix():
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_PAST_ITS_TIME, "%s ended at %s, the time its start gave", name, time.Unix(kept.Ends, 0).UTC().Format(time.RFC3339))
	// 「[Fable 5.2] Until it is said, the activity cannot be fed, asked or ended.」
	case kept.Token == "":
		return because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%s's phone has not said the activity's own token yet", name)
	}
	return nil
}

// 「[Opus 5.5] tokenSoon is whether all no says is that the phone has not said the activity's own token yet:」
// 「[Opus 5.5] the first feed waits its 6 seconds, and the token comes in them, so a feed or an ask waits for it.」
func tokenSoon(no *why, a *activity) bool {
	return no != nil && no.reason == rnsv1.Reason_REASON_AGAIN && a != nil && a.Token == ""
}

// 「[Opus 5.5] priority is 10 while the hour's are not spent (rules, MaxUrgentPerHour), as every send here, its」
// 「[Opus 5.5] send at 10 kept before Apple is told, in one step with the sends a was read with; past them, or where」
// 「[Opus 5.5] another took the hour's last one meanwhile, it is 5, and the send still goes.」
func (s *service) priority(ctx context.Context, id string, a *activity, now time.Time) (int, error) {
	hourAgo := now.Add(-time.Hour).Unix()
	urgent := 0
	for _, at := range a.Urgent {
		if at > hourAgo {
			urgent++
		}
	}
	if urgent >= s.rules.MaxUrgentPerHour {
		return 5, nil
	}
	took, err := s.store.urgent(ctx, id, a.Start, len(a.Urgent), a.Sends, now.Unix())
	switch {
	case err != nil:
		return 0, err
	case !took:
		return 5, nil
	}
	return 10, nil
}

// 「[Opus 5.5] giveBack gives back the send at 10 kept at now, as Apple did not take it: what it says is said」
// 「[Opus 5.5] after the refusal, where it was not given back.」
func (s *service) giveBack(ctx context.Context, id, start string, now time.Time) string {
	given, err := s.store.unurgent(ctx, id, start, now.Unix())
	switch {
	case err != nil:
		return ", and its send at priority 10 was not given back: " + err.Error()
	case !given:
		return ", and its send at priority 10 was not found to give back"
	}
	return ""
}

// 「[Fable 5.2] End takes the activity off the phone. An update on its way is displayed first.」
// 「[Opus 5.5] settled reads the activity id once no feed is on its way to Apple, or once one has been on it」
// 「[Opus 5.5] longer than onItsWayAtMost.」
func (s *service) settled(ctx context.Context, id string) (*activity, *why) {
	for {
		a, err := s.store.current(ctx, id)
		if err != nil {
			return nil, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err)
		}
		if a == nil || a.Sending == "" || a.SendingAt <= s.now().Add(-onItsWayAtMost).UnixMilli() {
			return a, nil
		}
		if err := s.wait(ctx, looks); err != nil {
			return nil, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "a feed was on its way to Apple until the call's time ran out: %v", err)
		}
	}
}

// 「[Fable 5.2] Feed displays one thing the activity says, in place of what it displayed.」
// 「[Fable 5.2] A feed that comes early waits; a newer feed takes its place. The call is held until the feed is」
// 「[Fable 5.2] displayed or will never be.」
func (s *service) Feed(ctx context.Context, said *rnsv1.FeedRequest) (*rnsv1.FeedResponse, error) {
	const surface = rnsv1connect.ActivityServiceFeedProcedure
	caller, _ := ctx.Value(callerKey{}).(string)
	name, fed := said.GetActivity(), said.GetName()
	title := name + " was not fed"
	switch {
	case caller == "":
		return nil, refusal(connect.CodeUnauthenticated, origin.Make(not(surface, title, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked")))
	case name == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "an activity was not fed", rnsv1.Reason_REASON_INVALID, "an activity is named by the caller, and this names none")))
	case fed == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "a feed has its own name, which an ask points at, and this has none")))
	case len(said.GetA2Ui()) == 0:
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "a feed says what it displays, and this has no a2ui")))
	}
	id := caller + "/" + name
	state, err := displayed(name, said.GetA2Ui())
	if err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "its a2ui did not marshal: %v", err)))
	}
	t := told{Event: eventUpdate, State: state, Priority: 10}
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
	if kept.Asked != "" && kept.Answered == "" {
		return nil, refusal(connect.CodeFailedPrecondition, origin.Make(not(surface, title, rnsv1.Reason_REASON_ASKING, "%s asks %q, which has no answer yet", name, kept.Asked)))
	}
	stands := func(a *activity, now time.Time) *why { return s.standing(name, id, "", a, now) }
	took, displayed, no := s.feeds(ctx, name, id, kept.Start, fed, t, s.rules.FeedEvery, stands)
	if no != nil {
		if displayed {
			title = name + " was fed, and not kept so"
		}
		return nil, refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	return &rnsv1.FeedResponse{At: timestamppb.New(took)}, nil
}

// 「[Opus 5.6] feeds puts t on the phone in its turn, every after what was displayed before it: when Apple took it.」
// 「[Opus 5.6] displayed is that Apple took it, though it was not kept so.」
func (s *service) feeds(ctx context.Context, name, id, start, fed string, t told, every time.Duration, stands func(*activity, time.Time) *why) (took time.Time, displayed bool, no *why) {
	ticket, err := newTicket()
	if err != nil {
		return took, false, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the feed was given no ticket: %v", err)
	}
	switch queued, err := s.store.queue(ctx, id, start, ticket); {
	case err != nil:
		return took, false, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the feed was not queued: %v", err)
	case !queued:
		return took, false, because(connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW, "%s was ended or started anew as the feed was queued", name)
	}
	taken, no := s.turn(ctx, name, id, start, ticket, every, stands)
	if no != nil {
		// 「[Opus 5.5] What will never be displayed leaves the queue, so it is never taken after.」
		if err := s.store.unqueue(context.WithoutCancel(ctx), id, ticket); err != nil {
			no.why += ", and it was not taken out of the queue: " + err.Error()
		}
		return took, false, no
	}
	now := s.now()
	t.Token, t.Since = taken.Token, taken.Started
	if t.Priority, err = s.priority(ctx, id, taken, now); err != nil {
		why := "its send at priority 10 was not kept, and Apple was not told: " + err.Error()
		if err := s.store.unput(context.WithoutCancel(ctx), id, ticket); err != nil {
			why += ", and it was not taken off its way: " + err.Error()
		}
		return took, false, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "%s", why)
	}
	if _, err := s.apple.send(ctx, t); err != nil {
		var no *refused
		errors.As(err, &no)
		// 「[Opus 5.5] What Apple did not take changed nothing: its send at 10 is given back, and it is taken off its」
		// 「[Opus 5.5] way, so the next feed's 6 seconds count from what was displayed.」
		back := ""
		if t.Priority == 10 {
			back = s.giveBack(context.WithoutCancel(ctx), id, start, now)
		}
		if err := s.store.unput(context.WithoutCancel(ctx), id, ticket); err != nil {
			back += ", and it was not taken off its way: " + err.Error()
		}
		if no == nil {
			return took, false, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%v%s", err, back)
		}
		// 「[Opus 5.5] A token Apple says is gone is on no phone: the activity is over, with what it displayed. Only」
		// 「[Opus 5.5] while that is its token still: one the phone said since is not the one gone.」
		if no.Gone {
			if _, err := s.store.over(context.WithoutCancel(ctx), id, start, holding(taken.Token), nil); err != nil {
				back += ", and it was not kept as over: " + err.Error()
			}
		}
		return took, false, because(connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", no, back)
	}
	// 「[Fable 5.2] When Apple took it. The next 6 seconds count from here.」
	took = s.now()
	written, err := s.store.fed(context.WithoutCancel(ctx), id, start, ticket, fed, t.State, took.UnixMilli())
	switch {
	case err != nil:
		return took, true, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "Apple took the feed, and it was not kept: %v", err)
	case !written:
		// 「[Opus 5.5] Ended while it was on its way, after an End stopped waiting for it: Apple took it, and the end」
		// 「[Opus 5.5] is what stands.」
		if err := s.store.unput(context.WithoutCancel(ctx), id, ticket); err != nil {
			return took, true, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "Apple took the feed, %s was ended or started anew meanwhile, and it was not taken off its way: %v", name, err)
		}
	}
	return took, true, nil
}

// 「[Opus 5.5] turn holds the feed queued as ticket until it is its turn, and takes it on its way to Apple: the」
// 「[Opus 5.5] activity as taken, or why it will never be displayed.」
func (s *service) turn(ctx context.Context, name, id, start, ticket string, every time.Duration, stands func(*activity, time.Time) *why) (*activity, *why) {
	for {
		a, err := s.store.current(ctx, id)
		now := s.now()
		switch {
		case err != nil:
			return nil, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read while the feed waited: %v", err)
		case a != nil && a.Start != start:
			return nil, because(connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW, "%s was started anew while the feed waited", name)
		}
		no := stands(a, now)
		token := tokenSoon(no, a)
		if no != nil && !token {
			return nil, no
		}
		// 「[Opus 5.5] A feed displays in place of what it displayed: while a proposal waits for its answer, it would」
		// 「[Opus 5.5] take the question away.」
		if a.Asked != "" && a.Answered == "" {
			return nil, because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_ASKING, "%s asks %q, which has no answer yet", name, a.Asked)
		}
		if a.Queued != ticket {
			return nil, because(connect.CodeAborted, rnsv1.Reason_REASON_REPLACED, "a newer feed of %s took this feed's place", name)
		}
		pause := looks
		onItsWay := a.Sending != "" && a.SendingAt > now.Add(-onItsWayAtMost).UnixMilli()
		due := time.UnixMilli(max(a.Put, a.Started*1000)).Add(every)
		if !token && !onItsWay && !now.Before(due) {
			latest := now.Add(-every).UnixMilli()
			taken, err := s.store.reserve(ctx, id, start, ticket, latest, now.Add(-onItsWayAtMost).UnixMilli(), now.UnixMilli())
			switch {
			case err != nil:
				return nil, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the feed was not taken on its way: %v", err)
			case taken != nil:
				return taken, nil
			}
		} else if !token && !onItsWay && due.Sub(now) < pause {
			pause = due.Sub(now)
		}
		if err := s.wait(ctx, pause); err != nil {
			if token {
				return nil, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%s, and the call's time ran out waiting for it: %v", no.why, err)
			}
			return nil, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "the call's time ran out while the feed waited its turn: %v", err)
		}
	}
}

func newTicket() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
