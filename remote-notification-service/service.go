package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// 「[Opus 5.5] rules are what this service refuses a caller over. A refusal is the caller's error: it asked too often, too」
// 「[Opus 5.5] much or too long. They are set stricter than Apple's, so Apple's own are never reached.」
type rules struct {
	MaxHours         int
	MaxActive        int
	MaxUrgentPerHour int
}

// 「[Opus 5.5] activity is one Live Activity a caller started here, as it is kept between calls.」
type activity struct {
	ID      string          `dynamodbav:"id"`
	Caller  string          `dynamodbav:"caller"`
	Phone   string          `dynamodbav:"phone"`
	Started int64           `dynamodbav:"started"`
	Token   string          `dynamodbav:"token"`
	State   json.RawMessage `dynamodbav:"state"`
	Ended   bool            `dynamodbav:"ended"`
	Urgent  []int64         `dynamodbav:"urgent"`
	Expires int64           `dynamodbav:"expires"`
}

type store interface {
	get(ctx context.Context, id string) (*activity, error)
	put(ctx context.Context, a *activity) error
	active(ctx context.Context, phone string, since int64) (int, error)
	overdue(ctx context.Context, before int64) ([]*activity, error)
}

type sender interface {
	send(ctx context.Context, t told) (string, error)
}

type service struct {
	rules rules
	store store
	apple sender
	now   func() time.Time
}

// 「[Opus 5.5] asked is what a caller says: which of its activities, on which phone, and what Apple is to be told.」
type asked struct {
	Activity   string          `json:"activity"`
	Phone      string          `json:"phone"`
	Event      string          `json:"event"`
	Token      string          `json:"token"`
	Type       string          `json:"type"`
	Attributes json.RawMessage `json:"attributes"`
	State      json.RawMessage `json:"state"`
	Title      string          `json:"title"`
	Body       string          `json:"body"`
	Stale      int64           `json:"stale"`
	Priority   int             `json:"priority"`
}

// 「[Opus 5.5] answer is what the caller is told back: Apple's id for what was sent, or why it was not sent.」
type answer struct {
	Status int      `json:"-"`
	APNsID string   `json:"apns_id,omitempty"`
	Why    string   `json:"why,omitempty"`
	Apple  *refused `json:"apple,omitempty"`
}

func refuse(status int, format string, args ...any) answer {
	return answer{Status: status, Why: fmt.Sprintf(format, args...)}
}

func (s *service) ask(ctx context.Context, caller string, a asked) answer {
	if a.Priority == 0 {
		a.Priority = 10
	}
	switch {
	case a.Activity == "":
		return refuse(http.StatusBadRequest, "an activity is named by the caller, and this names none")
	case a.Token == "":
		return refuse(http.StatusBadRequest, "Apple reaches a Live Activity by a token, and this has none")
	case a.Event != eventStart && a.Event != eventUpdate && a.Event != eventEnd:
		return refuse(http.StatusBadRequest, "a Live Activity starts, updates or ends, and %q is none of them", a.Event)
	case len(a.State) == 0:
		return refuse(http.StatusBadRequest, "a Live Activity shows a state, and this has none")
	case a.Priority != 5 && a.Priority != 10:
		return refuse(http.StatusBadRequest, "Apple takes priority 5 or 10, and this is %d", a.Priority)
	case a.Event == eventStart && (a.Type == "" || len(a.Attributes) == 0 || a.Title == ""):
		return refuse(http.StatusBadRequest, "a Live Activity that starts names its type, its attributes and a title")
	}
	now := s.now()
	t := told{Token: a.Token, Event: a.Event, Type: a.Type, Attributes: a.Attributes, State: a.State, Title: a.Title, Body: a.Body, Stale: a.Stale, Priority: a.Priority}
	if body, err := t.body(now.Unix()); err != nil {
		return refuse(http.StatusBadRequest, "what Apple is to be told did not marshal: %v", err)
	} else if len(body) > atMost {
		return refuse(http.StatusRequestEntityTooLarge, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)
	}
	id := caller + "/" + a.Activity
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	}
	lasts := time.Duration(s.rules.MaxHours) * time.Hour
	if a.Event == eventStart {
		if kept != nil && !kept.Ended {
			return refuse(http.StatusConflict, "%s is started already", a.Activity)
		}
		phone := a.Phone
		if phone == "" {
			phone = a.Token
		}
		running, err := s.store.active(ctx, phone, now.Add(-lasts).Unix())
		if err != nil {
			return refuse(http.StatusInternalServerError, "the phone's activities were not counted: %v", err)
		}
		if running >= s.rules.MaxActive {
			return refuse(http.StatusTooManyRequests, "the phone has %d Live Activities going, and %d is the most", running, s.rules.MaxActive)
		}
		kept = &activity{ID: id, Caller: caller, Phone: phone, Started: now.Unix(), Expires: now.Add(24 * time.Hour).Unix()}
	} else {
		switch {
		case kept == nil:
			return refuse(http.StatusNotFound, "%s was never started here", a.Activity)
		case kept.Ended:
			return refuse(http.StatusConflict, "%s is over", a.Activity)
		case now.Sub(time.Unix(kept.Started, 0)) >= lasts:
			return refuse(http.StatusConflict, "%s is past its %d hours", a.Activity, s.rules.MaxHours)
		}
		kept.Token = a.Token
	}
	if a.Priority == 10 {
		hourAgo := now.Add(-time.Hour).Unix()
		recent := kept.Urgent[:0]
		for _, at := range kept.Urgent {
			if at > hourAgo {
				recent = append(recent, at)
			}
		}
		if len(recent) >= s.rules.MaxUrgentPerHour {
			return refuse(http.StatusTooManyRequests, "%s was sent %d times at priority 10 this hour, and %d is the most", a.Activity, len(recent), s.rules.MaxUrgentPerHour)
		}
		kept.Urgent = append(recent, now.Unix())
	}
	sent, err := s.apple.send(ctx, t)
	var no *refused
	if errors.As(err, &no) {
		if no.Gone {
			kept.Ended = true
			_ = s.store.put(ctx, kept)
		}
		return answer{Status: http.StatusBadGateway, Why: err.Error(), Apple: no}
	}
	if err != nil {
		return refuse(http.StatusBadGateway, "%v", err)
	}
	kept.State = a.State
	kept.Ended = kept.Ended || a.Event == eventEnd
	if err := s.store.put(ctx, kept); err != nil {
		return answer{Status: http.StatusInternalServerError, APNsID: sent, Why: fmt.Sprintf("Apple took it, and the activity was not kept: %v", err)}
	}
	return answer{Status: http.StatusOK, APNsID: sent}
}

// 「[Opus 5.5] endOverdue ends every Live Activity past its hours. An activity whose own token no caller has given yet」
// 「[Opus 5.5] cannot be reached, and is only marked over.」
func (s *service) endOverdue(ctx context.Context) error {
	now := s.now()
	over, err := s.store.overdue(ctx, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix())
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range over {
		if one.Token != "" {
			_, err := s.apple.send(ctx, told{Token: one.Token, Event: eventEnd, State: one.State, Dismissal: now.Unix(), Priority: 10})
			var no *refused
			if err != nil && !(errors.As(err, &no) && no.Gone) {
				failed = append(failed, fmt.Errorf("%s was not ended: %w", one.ID, err))
				continue
			}
		}
		one.Ended = true
		if err := s.store.put(ctx, one); err != nil {
			failed = append(failed, fmt.Errorf("%s was ended and not kept so: %w", one.ID, err))
		}
	}
	return errors.Join(failed...)
}
