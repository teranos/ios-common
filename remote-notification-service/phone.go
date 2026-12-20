package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

// 「[Opus 5.5] phoneID is the id a phone's own token is kept under, beside the activities.」
// 「[Opus 5.5] PhoneSecret is the secret phone is given: the service's own, signed with the phone's name, so a」
// 「[Opus 5.5] phone's secret speaks for that phone only.」
func PhoneSecret(service, phone string) string {
	mac := hmac.New(sha256.New, []byte(service))
	mac.Write([]byte(phone))
	return hex.EncodeToString(mac.Sum(nil))
}

func phoneID(phone string) string { return "phone:" + phone }

// 「[Opus 5.5] heard is what the phone tells the service: the token Apple gave it to start a Live Activity on it, or,」
// 「[Opus 5.5] naming an activity, the token Apple gave that one. The phone is the only one that knows either.」
type heard struct {
	Phone    string `json:"phone"`
	Activity string `json:"activity"`
	Token    string `json:"token"`
	// 「[Opus 5.5] Action is a press on the activity, A2UI's action: said in place of a token.」
	Action json.RawMessage `json:"action"`
}

// 「[Opus 5.5] answered is what was pressed on the caller's activity id: its answer, or none yet.」
func (s *service) answered(ctx context.Context, id string) answer {
	kept, err := s.store.get(ctx, id)
	switch {
	case err != nil:
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	case kept == nil:
		return refuse(http.StatusNotFound, "%s was never started here", id)
	}
	return answer{Status: http.StatusOK, Answer: kept.Answer, Closes: kept.Closes, Proposal: kept.Answered, Start: kept.Start}
}

func (s *service) hear(ctx context.Context, h heard) answer {
	if len(h.Action) > 0 {
		return s.pressed(ctx, h)
	}
	if h.Phone == "" || h.Token == "" {
		return refuse(http.StatusBadRequest, "a phone says which it is and its token, and this lacks one")
	}
	now := s.now()
	if h.Activity == "" {
		if err := s.store.put(ctx, &activity{ID: phoneID(h.Phone), Token: h.Token, Ended: true, Expires: now.Add(s.rules.PhoneKept).Unix()}); err != nil {
			return refuse(http.StatusInternalServerError, "the phone's token was not kept: %v", err)
		}
		return answer{Status: http.StatusOK}
	}
	// 「[Opus 5.5] The name the service gave the start: the activity and the start's own random name, so a token of an」
	// 「[Opus 5.5] earlier start under the same name is never taken as the one now going.」
	at := strings.LastIndex(h.Activity, "#")
	if at < 0 || at == len(h.Activity)-1 {
		return refuse(http.StatusBadRequest, "%s is no name the service gave a start", h.Activity)
	}
	if _, no := s.change(ctx, h.Activity[:at], func(k *activity) (*activity, *answer) {
		if k == nil || k.Phone != h.Phone || k.Start != h.Activity[at+1:] {
			no := refuse(http.StatusNotFound, "%s is not the start going on %s here", h.Activity, h.Phone)
			return nil, &no
		}
		k.Token, k.Sent = h.Token, true
		return k, nil
	}); no != nil {
		return *no
	}
	return answer{Status: http.StatusOK}
}

// 「[Opus 5.5] pressed keeps a press made on the phone as the answer to the proposal it was made on, and five minutes on」
// 「[Opus 5.5] the activity closes.」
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
	if proposal == "" {
		return refuse(http.StatusBadRequest, "a press says the proposal it answers, and this says none")
	}
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		now := s.now()
		var no answer
		switch {
		case k == nil || k.Phone != h.Phone || k.Start != start:
			no = refuse(http.StatusNotFound, "%s is not the start going on %s here", h.Activity, h.Phone)
		// 「[Opus 5.5] The same option said again, its answer lost on the way back: still the answer it gave.」
		case k.Answered == proposal && k.Chose == chose:
			return nil, nil
		// 「[Opus 5.5] Another option pressed after the answer: never taken as if it were, the phone is told what was.」
		case k.Answered == proposal:
			no = refuse(http.StatusConflict, "%s was answered %q already; %q is not taken", h.Activity, k.Chose, chose)
		case k.Proposal != proposal:
			no = refuse(http.StatusConflict, "%s asks another proposal now; this press was on one before it, and is not taken", h.Activity)
		case k.Ended || k.Closing != "" || k.past(now):
			no = refuse(http.StatusConflict, "%s is over or past its time; the press came after, and is not taken", h.Activity)
		default:
			// 「[Opus 5.5] The first press on the proposal asked, in its time, is its answer, and five minutes on it closes.」
			k.Answer, k.Chose, k.Answered, k.Closes = h.Action, chose, proposal, now.Add(s.rules.Stays).Unix()
			return k, nil
		}
		return nil, &no
	}); no != nil {
		return *no
	}
	return answer{Status: http.StatusOK}
}
