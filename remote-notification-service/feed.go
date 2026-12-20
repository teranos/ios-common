package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// 「[Opus 5.5] updated puts an update on in its slot: 6 seconds after what was last displayed, at once for the first」
// 「[Opus 5.5] feed after an answer. A feed waits as the one queued, and a newer one takes its place. An approval asks」
// 「[Opus 5.5] of the feed displayed, once nothing is queued or on its way, and while no other is asked.」
func (s *service) updated(ctx context.Context, id string, a asked, t told) answer {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return refuse(http.StatusInternalServerError, "the update was not named: %v", err)
	}
	mine := hex.EncodeToString(nonce[:])
	began := s.now()
	start := ""
	queued := false
	// 「[Opus 5.5] Refused while queued: its place is let go of, or the refusal says it was not.」
	stop := func(said answer) answer {
		if !queued {
			return said
		}
		if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
			if k == nil || k.Queued != mine {
				return nil, nil
			}
			k.Queued, k.QueuedAt = "", 0
			return k, nil
		}); no != nil {
			said.Why += "; its place in the queue was not let go of: " + no.Why
		}
		return said
	}
	var before activity
	var took int64
	for took == 0 {
		var wait time.Duration
		already, queuing := false, false
		_, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
			now := s.now()
			wait, already, queuing, took = 0, false, false, 0
			if no := s.going(k, a, now); no != nil {
				return nil, no
			}
			var no answer
			switch {
			case start != "" && k.Start != start:
				no = refuse(http.StatusConflict, "%s was started anew while this waited", a.Activity)
			case queued && k.Queued != mine:
				no = refuse(http.StatusTooManyRequests, "a newer feed took this one's place, so it was not put on: a feed has a queue of 1")
			case !a.Asks && k.asking():
				no = refuse(http.StatusLocked, "%s is asked to approve; a feed follows its answer", a.Activity)
			}
			if no.Status != 0 {
				return nil, &no
			}
			start = k.Start
			if a.Asks {
				held := k.displaying(now, s.rules.QueueLives) || k.Queued != "" && k.QueuedAt > now.Add(-s.rules.QueueLives).UnixMilli()
				switch {
				// 「[Opus 5.5] Asked already, by this same proposal, and Apple took it or the phone answered it: a retry」
				// 「[Opus 5.5] whose answer was lost. Nothing is sent twice.」
				case k.Proposal == a.Proposal && (k.Took >= k.AskedAt || k.Answered == a.Proposal):
					already = true
					return nil, nil
				// 「[Opus 5.5] This same proposal on its way: asked once it is taken, or, given back, asked by this.」
				// 「[Opus 5.5] This same proposal left on its way by a request that is gone, Apple not known to have taken」
				// 「[Opus 5.5] it: sent again, and what it displays kept once Apple takes it.」
				case k.Proposal == a.Proposal && !k.displaying(now, s.rules.QueueLives):
				case k.Proposal == a.Proposal:
					if now.Sub(began) >= s.rules.QueuedAtMost {
						no = refuse(http.StatusServiceUnavailable, "%s's proposal is still on its way to the phone; ask again", a.Activity)
						return nil, &no
					}
					wait = s.rules.Poll
					return nil, nil
				case k.asking():
					no = refuse(http.StatusConflict, "%s asks another proposal already, unanswered", a.Activity)
				// 「[Opus 5.5] A feed queued, or put and on its way: asked of once it is displayed.」
				case held:
					if now.Sub(began) >= s.rules.QueuedAtMost {
						no = refuse(http.StatusLocked, "a feed of %s is still queued or on its way, and an approval asks of a feed displayed", a.Activity)
						return nil, &no
					}
					wait = s.rules.Poll
					return nil, nil
				case !k.Fed:
					no = refuse(http.StatusPreconditionFailed, "%s shows no feed since it was last asked; a feed says what is approved, first", a.Activity)
				case a.Of != k.Shown:
					no = refuse(http.StatusConflict, "%s displays another feed than the one this asks of", a.Activity)
					no.Shown = k.Shown
				case k.answeredLast() && k.Stalls >= s.rules.FollowUps:
					no = refuse(http.StatusTooManyRequests, "%s was followed up %d times after its answers, and that is the most", a.Activity, s.rules.FollowUps)
				}
				if no.Status != 0 {
					return nil, &no
				}
			}
			slot := time.UnixMilli(k.Put).Add(s.rules.Between)
			// 「[Opus 5.5] At once is the one feed after the answer: one on its way already holds the next to its 6 seconds.」
			if !a.Asks && k.answeredLast() && !k.Fed && !k.displaying(now, s.rules.QueueLives) {
				slot = time.Time{}
			}
			if now.Before(slot) {
				wait = slot.Sub(now)
				if a.Asks || k.Queued == mine {
					return nil, nil
				}
				k.Queued, k.QueuedAt, queuing = mine, now.UnixMilli(), true
				return k, nil
			}
			if k.Token == "" && a.Token == "" {
				// 「[Opus 5.5] Too early, not refused: the phone says it once the activity is up, and the caller asks again.」
				no = refuse(http.StatusTooEarly, "%s's phone has not said the activity's own token yet", a.Activity)
				return nil, &no
			}
			before = *k
			if no := s.urgent(k, a, now); no != nil {
				return nil, no
			}
			k.Put, k.Sending, k.Queued, k.QueuedAt = now.UnixMilli(), now.UnixMilli(), "", 0
			if a.Token != "" {
				k.Token = a.Token
			}
			if a.Asks {
				if k.answeredLast() {
					k.Stalls++
				}
				k.Fed, k.Proposal, k.AskedAt = false, a.Proposal, k.Sending
			}
			took = k.Sending
			return k, nil
		})
		if no != nil {
			took = 0
			return stop(*no)
		}
		if queuing {
			queued = true
		}
		if already {
			return answer{Status: http.StatusOK, Why: fmt.Sprintf("%s asks this proposal already", a.Activity)}
		}
		if took == 0 {
			s.wait(wait)
		}
	}
	t.Token = before.Token
	if a.Token != "" {
		t.Token = a.Token
	}
	sent, err := s.apple.send(ctx, t)
	if err != nil {
		given := s.giveBack(ctx, id, start, took, before, a)
		var no *refused
		if errors.As(err, &no) {
			if no.Gone {
				given += s.endedHere(ctx, id, start)
			}
			return answer{Status: http.StatusBadGateway, Why: err.Error() + given, Apple: no, cause: err}
		}
		return refuse(http.StatusBadGateway, "%v%s", err, given)
	}
	put := took
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		if k == nil || k.Start != start || k.Ended {
			no := refuse(http.StatusConflict, "Apple took it, and %s was ended or started anew meanwhile, so this was not kept", a.Activity)
			return nil, &no
		}
		// 「[Opus 5.5] One put on after this and taken already: what is displayed now is that one's.」
		if k.Took > took {
			return nil, nil
		}
		k.Took, k.State = took, a.State
		// 「[Opus 5.5] A feed put on before the approval asked last is not one displayed since it was asked.」
		if !a.Asks && k.AskedAt <= took {
			k.Fed, k.Shown = true, a.Feed
		}
		// 「[Opus 5.5] What is next counts its 6 seconds from when this was displayed: when Apple took it. One put on」
		// 「[Opus 5.5] after this and still on its way keeps its own slot; one given back left none.」
		if k.Sending == took || k.Sending == 0 {
			k.Sending, k.Put = 0, s.now().UnixMilli()
		}
		put = k.Put
		return k, nil
	}); no != nil {
		no.APNsID = sent
		return *no
	}
	return answer{Status: http.StatusOK, APNsID: sent, Put: put}
}

// 「[Opus 5.5] giveBack gives back the slot Apple did not take, while it is still the one on its way. A proposal it」
// 「[Opus 5.5] asked leaves the one before as it was, unless the phone answered it: displayed whatever Apple said back.」
func (s *service) giveBack(ctx context.Context, id, start string, took int64, before activity, a asked) string {
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		if k == nil || k.Start != start || k.Sending != took {
			return nil, nil
		}
		k.Sending = 0
		// 「[Opus 5.5] A token the caller gave that Apple refused is not kept; one the phone said meanwhile is.」
		if a.Token != "" && k.Token == a.Token {
			k.Token = before.Token
		}
		if a.Asks && k.Answered == a.Proposal {
			return k, nil
		}
		k.Put, k.Urgent = before.Put, before.Urgent
		if a.Asks {
			k.Proposal, k.Fed, k.Stalls, k.AskedAt = before.Proposal, before.Fed, before.Stalls, before.AskedAt
		}
		return k, nil
	}); no != nil {
		return "; what it took was not given back: " + no.Why
	}
	return ""
}
