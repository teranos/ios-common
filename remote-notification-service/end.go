package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	sacred "github.com/teranos/sacred-error"
)

// 「[Opus 5.5] ending ends the activity: closed first, so no press is taken from then on, then Apple is told. Apple」
// 「[Opus 5.5] not reached, it stays closed, and the schedule ends it within the minute.」
func (s *service) ending(ctx context.Context, id string, a asked, t told) answer {
	start := ""
	began := s.now()
	var kept *activity
	// 「[Opus 5.5] of is the start this end read first: read again, it ends that one or nothing.」
	of := ""
	for held := true; held; {
		var no *answer
		kept, no = s.change(ctx, id, func(k *activity) (*activity, *answer) {
			now := s.now()
			held = false
			if no := s.going(k, a, now); no != nil {
				return nil, no
			}
			if of == "" {
				of = k.Start
			} else if k.Start != of {
				no := refuse(http.StatusConflict, "%s was ended and started anew meanwhile; this end was of the start before, and nothing was ended", a.Activity)
				return nil, &no
			}
			// 「[Opus 5.5] An update on its way: the end follows it, never overtakes it.」
			if k.displaying(now, s.rules.QueueLives) {
				if now.Sub(began) >= s.rules.QueuedAtMost {
					no := refuse(http.StatusLocked, "an update of %s is still on its way; ask again", a.Activity)
					return nil, &no
				}
				held = true
				return nil, nil
			}
			// 「[Opus 5.5] An end said unanswered: never over an answer its proposal was given, nor of a proposal before it.」
			if a.Unanswered && k.Answered == a.Proposal {
				return nil, &answer{Status: http.StatusConflict, Why: fmt.Sprintf("%s's proposal was answered, so it was not ended", a.Activity),
					Answer: k.Answer, Proposal: k.Answered, Closes: k.Closes}
			}
			if a.Unanswered && k.Proposal != a.Proposal {
				no := refuse(http.StatusConflict, "%s asks another proposal now; this end was said of one before it, and nothing was ended", a.Activity)
				return nil, &no
			}
			if k.Token == "" && a.Token == "" {
				// 「[Opus 5.5] Too early, not refused: the phone says it once the activity is up, and the caller asks again.」
				no := refuse(http.StatusTooEarly, "%s's phone has not said the activity's own token yet", a.Activity)
				return nil, &no
			}
			if no := s.urgent(k, a, now); no != nil {
				return nil, no
			}
			k.Closes, k.Closing, start = now.Unix(), "end", k.Start
			return k, nil
		})
		if no != nil {
			return *no
		}
		if held {
			s.wait(s.rules.Poll)
		}
	}
	t.Token = kept.Token
	if a.Token != "" {
		t.Token = a.Token
	}
	sent, err := s.apple.send(ctx, t)
	if err != nil {
		var no *refused
		if errors.As(err, &no) && no.Gone {
			return answer{Status: http.StatusBadGateway, Why: err.Error() + s.endedHere(ctx, id, start), Apple: no, cause: err}
		}
		left := "; it is closed, and the schedule ends it within the minute"
		if errors.As(err, &no) {
			return answer{Status: http.StatusBadGateway, Why: err.Error() + left, Apple: no, cause: err}
		}
		return refuse(http.StatusBadGateway, "%v%s", err, left)
	}
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		if k == nil || k.Start != start {
			no := refuse(http.StatusConflict, "Apple took the end, and %s was started anew meanwhile, so this was not kept", a.Activity)
			return nil, &no
		}
		k.Ended, k.State = true, a.State
		return k, nil
	}); no != nil {
		no.APNsID = sent
		return *no
	}
	return answer{Status: http.StatusOK, APNsID: sent}
}

// 「[Opus 5.5] endOverdue ends every Live Activity past its hours, and every one past its time.」
func (s *service) endOverdue(ctx context.Context) error {
	now := s.now()
	over, err := s.store.overdue(ctx, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix(), now.Unix())
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range over {
		// 「[Opus 5.5] Not closed: no longer overdue as kept when it was to be, answered or ended meanwhile; nothing failed.」
		if _, err := s.close(ctx, one, now); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// 「[Opus 5.5] close ends one activity at Apple and keeps it ended. Marked closing first, while it is overdue as kept」
// 「[Opus 5.5] now, not as one was read: a press that gave it more time is never ended over. One whose own token no」
// 「[Opus 5.5] phone has given yet cannot be reached, and is only marked over. false where it was not closed.」
func (s *service) close(ctx context.Context, one *activity, now time.Time) (bool, error) {
	before := now.Add(-time.Duration(s.rules.MaxHours) * time.Hour).Unix()
	claimed := false
	kept, no := s.change(ctx, one.ID, func(k *activity) (*activity, *answer) {
		claimed = false
		// 「[Opus 5.5] An update on its way finishes first: the schedule comes again within the minute.」
		if k == nil || k.Start != one.Start || k.Ended || !(k.Started <= before || k.past(now)) || k.displaying(now, s.rules.QueueLives) {
			return nil, nil
		}
		claimed = true
		if k.Closing != "" {
			return nil, nil
		}
		k.Closing = "overdue"
		return k, nil
	})
	if no != nil {
		return false, sacred.Newf("%s was not marked closing, and was not ended: %s", one.ID, no.Why)
	}
	if !claimed {
		return false, nil
	}
	if kept.Token != "" {
		_, err := s.apple.send(ctx, told{Token: kept.Token, Event: eventEnd, State: kept.State, Dismissal: now.Unix(), Priority: 10})
		var gone *refused
		if err != nil && !(errors.As(err, &gone) && gone.Gone) {
			return false, sacred.Wrapf(err, "%s was not ended", one.ID)
		}
	}
	if _, no := s.change(ctx, one.ID, func(k *activity) (*activity, *answer) {
		if k == nil || k.Start != one.Start {
			return nil, &answer{Why: "it was started anew meanwhile"}
		}
		k.Ended = true
		return k, nil
	}); no != nil {
		return false, sacred.Newf("%s was ended at Apple, and not kept ended: %s", one.ID, no.Why)
	}
	return true, nil
}

// 「[Opus 5.5] endedHere keeps the start ended that Apple will not show, and says what of that failed, or nothing.」
func (s *service) endedHere(ctx context.Context, id, start string) string {
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		if k == nil || k.Start != start {
			return nil, &answer{Why: "it was started anew meanwhile"}
		}
		k.Ended = true
		return k, nil
	}); no != nil {
		return "; it was not kept ended: " + no.Why
	}
	return ""
}
