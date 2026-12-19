package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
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
	ID      string `dynamodbav:"id"`
	Caller  string `dynamodbav:"caller"`
	Phone   string `dynamodbav:"phone"`
	Started int64  `dynamodbav:"started"`
	// 「[Opus 5.5] Start is this start's own random name: a token the phone says is kept only for the start it names.」
	Start string `dynamodbav:"start"`
	// 「[Opus 5.5] Sent is set once Apple took the start, or the phone gave a token for it: the activity is up.」
	Sent    bool            `dynamodbav:"sent"`
	Token   string          `dynamodbav:"token"`
	State   json.RawMessage `dynamodbav:"state"`
	Ended   bool            `dynamodbav:"ended"`
	Urgent  []int64         `dynamodbav:"urgent"`
	Expires int64           `dynamodbav:"expires"`
	// 「[Opus 5.5] Answer is the A2UI action of the press made on the phone, once one was made: the start is over then.」
	Answer json.RawMessage `dynamodbav:"answer,omitempty"`
	// 「[Opus 5.5] Chose is the option that press stands for: a press said again is the same answer only when it is.」
	Chose string `dynamodbav:"chose,omitempty"`
	// 「[Opus 5.5] Closes is when an answered activity is ended: it goes on until then, so what follows is seen.」
	Closes int64 `dynamodbav:"closes,omitempty"`
	// 「[Opus 5.5] Stalls counts the proposals that followed an answer, each asked within its five minutes.」
	Stalls int `dynamodbav:"stalls,omitempty"`
	// 「[Opus 5.5] Put is when the last thing was displayed on it, in unix milliseconds: the next waits its 6 seconds.」
	Put int64 `dynamodbav:"put,omitempty"`
	// 「[Opus 5.5] Fed is a feed displayed since it was last asked: an approval asks of it.」
	Fed bool `dynamodbav:"fed,omitempty"`
	// 「[Opus 5.5] Asking is an approval asked and not answered: nothing is fed over it.」
	Asking bool `dynamodbav:"asking,omitempty"`
	// 「[Opus 5.5] Queued names the one feed waiting for its 6 seconds: a newer feed takes its place.」
	Queued string `dynamodbav:"queued,omitempty"`
}

// "you need to give it at least 6 seconds, before you decide to start the 1st feed"
// "and another 6 sec before you put something else on it,"
// "and a feed has a queue of 1"
// "same rule for approval, but for an approval a feed needs to have been displayed first."
// "feed after approval is allowed to happen immediately after. and continues with 6s cadence"
// "but in reality the service should own this"
const between = 6 * time.Second

// 「[Opus 5.5] How long an approval waits for a queued feed to be displayed before it is asked.」
const queuedAtMost = 8 * time.Second

// "during the 5m after, there is an opportunity to break the 5m timer each time you get an approve,"
// "max 6x stall break"
// "a deny can be followed up by a different proposal"
// "no, follow up needs to be quick"
// 「[Opus 5.5] A follow-up is asked within what is left of the five minutes; its answer starts five anew.」
const followUps = 6

// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
const stays = 5 * time.Minute

type store interface {
	get(ctx context.Context, id string) (*activity, error)
	put(ctx context.Context, a *activity) error
	// 「[Opus 5.5] active counts the phone's activities going since since; one never sent and started before untold is not going.」
	active(ctx context.Context, phone string, since, untold int64) (int, error)
	overdue(ctx context.Context, before, now int64) ([]*activity, error)
	// 「[Opus 5.5] reopen lets go of the answer of the activity id for a proposal that follows it, while it is start,」
	// 「[Opus 5.5] going, answered and followed up was times: false where it is not.」
	reopen(ctx context.Context, id, start string, was int) (bool, error)
	// 「[Opus 5.5] queue names mine the one feed waiting on the activity id, while it is start and going.」
	queue(ctx context.Context, id, start, mine string) (bool, error)
	// 「[Opus 5.5] reserve takes the activity's next slot at at, while what was last put is still seen and, where」
	// 「[Opus 5.5] mine is said, mine is the one queued: an approval's slot asks, a feed's feeds. false where not.」
	reserve(ctx context.Context, id, start string, seen, at int64, asks bool, mine string) (bool, error)
	// 「[Opus 5.5] unput takes back what reserve said of a put Apple did not take.」
	unput(ctx context.Context, id, start string, asks bool) error
	// 「[Opus 5.5] spend keeps id until the moment given, and answers whether it was not kept already.」
	spend(ctx context.Context, id string, until int64) (bool, error)
	// 「[Opus 5.5] keepToken sets only the token of the activity id, and only while it is the start on phone named start:」
	// 「[Opus 5.5] it answers whether it was that start. Nothing else of the activity is written.」
	keepToken(ctx context.Context, id, phone, start, token string) (bool, error)
	// 「[Opus 5.5] keepAnswer sets the answer of the activity id and ends it, only while it is the start on phone named」
	// 「[Opus 5.5] start and is going: it answers whether it was.」
	keepAnswer(ctx context.Context, id, phone, start string, action json.RawMessage, chose string, closes int64) (bool, error)
	// 「[Opus 5.5] settle writes a whole activity only while no press was kept on it: what was pressed is never」
	// 「[Opus 5.5] written over. It answers whether it was written.」
	settle(ctx context.Context, a *activity, seen, token string) (bool, error)
	// 「[Opus 5.5] markSent sets only Sent of the activity id, and only while it is the start named start.」
	markSent(ctx context.Context, id, start string, at int64) error
}

type sender interface {
	send(ctx context.Context, t told) (string, error)
}

type service struct {
	rules rules
	store store
	apple sender
	now   func() time.Time
	// 「[Opus 5.5] sleep waits out a request's 6 seconds; nil is time.Sleep.」
	sleep func(time.Duration)
	// 「[Opus 5.5] phones is the secret a phone gives at the phone's door. Set, this run is that door and nothing else.」
	phones string
	// 「[Opus 5.5] callers are the did:keys whose signature lets a request in.」
	callers []string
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
	// 「[Opus 5.5] Dismissal is when an end leaves the Lock Screen, in seconds since 1970; none leaves it to the system.」
	Dismissal int64 `json:"dismissal"`
	// 「[Opus 5.5] Asks is an update that asks for an answer: after an answer, it is a proposal that follows it.」
	Asks bool `json:"asks"`
}

// 「[Opus 5.5] answer is what the caller is told back: Apple's id for what was sent, or why it was not sent.」
type answer struct {
	Status int      `json:"-"`
	APNsID string   `json:"apns_id,omitempty"`
	Why    string   `json:"why,omitempty"`
	Apple  *refused `json:"apple,omitempty"`
	// 「[Opus 5.5] Answer is what was pressed on the phone, to the caller who asks for it; absent while nothing was.」
	Answer json.RawMessage `json:"answer,omitempty"`
	// 「[Opus 5.5] Closes is when the answered activity is ended, in unix seconds: until then it is fed.」
	Closes int64 `json:"closes,omitempty"`
}

func refuse(status int, format string, args ...any) answer {
	return answer{Status: status, Why: fmt.Sprintf(format, args...)}
}

func (s *service) ask(ctx context.Context, caller string, a asked) answer {
	if a.Priority == 0 {
		a.Priority = 10
	}
	if a.Event == eventAnswer && a.Activity != "" {
		return s.answered(ctx, a.Caller(caller))
	}
	switch {
	case a.Activity == "":
		return refuse(http.StatusBadRequest, "an activity is named by the caller, and this names none")
	case a.Event != eventStart && a.Event != eventUpdate && a.Event != eventEnd:
		return refuse(http.StatusBadRequest, "a Live Activity starts, updates or ends, and %q is none of them", a.Event)
	case len(a.State) == 0:
		return refuse(http.StatusBadRequest, "a Live Activity shows a state, and this has none")
	case a.Priority != 5 && a.Priority != 10:
		return refuse(http.StatusBadRequest, "Apple takes priority 5 or 10, and this is %d", a.Priority)
	case a.Event == eventStart && (a.Type == "" || len(a.Attributes) == 0 || a.Title == ""):
		return refuse(http.StatusBadRequest, "a Live Activity that starts names its type, its attributes and a title")
	}
	if a.Event == eventStart {
		if why := wordOf(a.Attributes); why != "" {
			return refuse(http.StatusBadRequest, "%s", why)
		}
	}
	now := s.now()
	id := a.Caller(caller)
	start := ""
	if a.Event == eventStart {
		var nonce [8]byte
		if _, err := rand.Read(nonce[:]); err != nil {
			return refuse(http.StatusInternalServerError, "the start was not named: %v", err)
		}
		start = hex.EncodeToString(nonce[:])
		named, err := withActivity(a.Attributes, id+"#"+start)
		if err != nil {
			return refuse(http.StatusBadRequest, "a Live Activity's attributes are a JSON object, and these are not: %v", err)
		}
		a.Attributes = named
	}
	t := told{Token: a.Token, Event: a.Event, Type: a.Type, Attributes: a.Attributes, State: a.State, Title: a.Title, Body: a.Body, Stale: a.Stale, Priority: a.Priority, Dismissal: a.Dismissal}
	if body, err := t.body(now.Unix()); err != nil {
		return refuse(http.StatusBadRequest, "what Apple is to be told did not marshal: %v", err)
	} else if len(body) > atMost {
		return refuse(http.StatusRequestEntityTooLarge, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)
	}
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	}
	// 「[Opus 5.5] seen is the token kept when this was read: a token the caller gives replaces only that one.」
	var seen string
	lasts := time.Duration(s.rules.MaxHours) * time.Hour
	if a.Event == eventStart {
		// 「[Opus 5.5] A start Apple never took, and no phone gave a token for, is not going once untold has」
		// 「[Opus 5.5] passed: whatever cut it off, its name is free again.」
		// 「[Opus 5.5] Answered and past its five minutes, not yet ended by the schedule: ended here, then started anew.」
		if kept != nil && !kept.Ended && kept.Closes > 0 && kept.Closes <= now.Unix() {
			if err := s.close(ctx, kept, now); err != nil {
				return refuse(http.StatusBadGateway, "%s was answered and its five minutes are over, and it was not ended: %v", a.Activity, err)
			}
		}
		if kept != nil && !kept.Ended && (kept.Sent || kept.Started > now.Add(-untold).Unix()) {
			return refuse(http.StatusConflict, "%s is started already", a.Activity)
		}
		phone := a.Phone
		if phone == "" {
			phone = a.Token
		}
		if a.Token == "" {
			if a.Phone == "" {
				return refuse(http.StatusBadRequest, "a Live Activity starts on a phone, and this names none and gives no token")
			}
			said, err := s.store.get(ctx, phoneID(a.Phone))
			switch {
			case err != nil:
				return refuse(http.StatusInternalServerError, "the phone's token was not read: %v", err)
			case said == nil || said.Token == "":
				return refuse(http.StatusNotFound, "%s has given no token here", a.Phone)
			}
			t.Token = said.Token
		}
		running, err := s.store.active(ctx, phone, now.Add(-lasts).Unix(), now.Add(-untold).Unix())
		if err != nil {
			return refuse(http.StatusInternalServerError, "the phone's activities were not counted: %v", err)
		}
		if running >= s.rules.MaxActive {
			return refuse(http.StatusTooManyRequests, "the phone has %d Live Activities going, and %d is the most", running, s.rules.MaxActive)
		}
		kept = &activity{ID: id, Caller: caller, Phone: phone, Started: now.Unix(), Start: start, Expires: now.Add(24 * time.Hour).Unix(), Put: now.UnixMilli()}
	} else {
		switch {
		case kept == nil:
			return refuse(http.StatusNotFound, "%s was never started here", a.Activity)
		case kept.Ended:
			return refuse(http.StatusConflict, "%s is over", a.Activity)
		case kept.Closes > 0 && kept.Closes <= now.Unix():
			return refuse(http.StatusConflict, "%s was answered, and its five minutes are over", a.Activity)
		case now.Sub(time.Unix(kept.Started, 0)) >= lasts:
			return refuse(http.StatusConflict, "%s is past its %d hours", a.Activity, s.rules.MaxHours)
		}
		seen = kept.Token
		if a.Token != "" {
			kept.Token = a.Token
		}
		if kept.Token == "" {
			// 「[Opus 5.5] Too early, not refused: the phone says it once the activity is up, and the caller asks again.」
			return refuse(http.StatusTooEarly, "%s's phone has not said the activity's own token yet", a.Activity)
		}
		t.Token = kept.Token
		if a.Asks && len(kept.Answer) > 0 && kept.Stalls >= followUps {
			return refuse(http.StatusTooManyRequests, "%s was followed up %d times after its answers, and that is the most", a.Activity, followUps)
		}
		if a.Event == eventUpdate {
			paced, refused := s.pace(ctx, id, a)
			if refused != nil {
				return *refused
			}
			kept = paced
		}
		// 「[Opus 5.5] A proposal that follows an answer: the answer is let go of before Apple is told, so what is」
		// 「[Opus 5.5] pressed next is read as the answer to this one.」
		if a.Asks && len(kept.Answer) > 0 {
			reopened, err := s.store.reopen(ctx, id, kept.Start, kept.Stalls)
			switch {
			case err != nil:
				_ = s.store.unput(ctx, id, kept.Start, true)
				return refuse(http.StatusInternalServerError, "the answer was not let go of, and Apple was not told: %v", err)
			case !reopened:
				_ = s.store.unput(ctx, id, kept.Start, true)
				return refuse(http.StatusConflict, "%s was ended, started anew or followed up meanwhile", a.Activity)
			}
		}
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
	if a.Event == eventStart {
		// 「[Opus 5.5] A start is kept before Apple is told: the phone may hand its token for it as soon as the」
		// 「[Opus 5.5] activity is up, and finds its start. It is not written again after, so that token stays.」
		kept.State = a.State
		if err := s.store.put(ctx, kept); err != nil {
			return refuse(http.StatusInternalServerError, "the start was not kept, and Apple was not told: %v", err)
		}
	}
	sent, err := s.apple.send(ctx, t)
	if err != nil && a.Event == eventUpdate {
		_ = s.store.unput(ctx, id, kept.Start, a.Asks)
	}
	var no *refused
	if errors.As(err, &no) {
		if no.Gone || a.Event == eventStart {
			kept.Ended = true
			_, _ = s.store.settle(ctx, kept, "", "")
		}
		return answer{Status: http.StatusBadGateway, Why: err.Error(), Apple: no}
	}
	if err != nil {
		if a.Event == eventStart {
			kept.Ended = true
			_, _ = s.store.settle(ctx, kept, "", "")
		}
		return refuse(http.StatusBadGateway, "%v", err)
	}
	if a.Event == eventStart {
		if err := s.store.markSent(ctx, id, start, s.now().UnixMilli()); err != nil {
			return answer{Status: http.StatusInternalServerError, APNsID: sent, Why: fmt.Sprintf("Apple took the start, and it was not marked sent: %v", err)}
		}
		return answer{Status: http.StatusOK, APNsID: sent}
	}
	kept.State = a.State
	kept.Ended = kept.Ended || a.Event == eventEnd
	if a.Event == eventUpdate {
		// 「[Opus 5.5] What is next counts its 6 seconds from when this was displayed: when Apple took it.」
		kept.Put = s.now().UnixMilli()
	}
	wrote, err := s.store.settle(ctx, kept, seen, a.Token)
	switch {
	case err != nil && wrote:
		// 「[Opus 5.5] Kept, all but the caller's token: what Apple took stands, and asking again would tell it twice.」
		return answer{Status: http.StatusOK, APNsID: sent, Why: fmt.Sprintf("Apple took it and it was kept; %v", err)}
	case err != nil:
		return answer{Status: http.StatusInternalServerError, APNsID: sent, Why: fmt.Sprintf("Apple took it, and the activity was not kept: %v", err)}
	case !wrote:
		return answer{Status: http.StatusConflict, APNsID: sent, Why: fmt.Sprintf("Apple took it, and %s was ended or started anew meanwhile, so this was not kept", a.Activity)}
	}
	return answer{Status: http.StatusOK, APNsID: sent}
}

// 「[Opus 5.5] endOverdue ends every Live Activity past its hours, and every answered one past its five minutes.」
func (s *service) endOverdue(ctx context.Context) error {
	now := s.now()
	over, err := s.store.overdue(ctx, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix(), now.Unix())
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range over {
		if err := s.close(ctx, one, now); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// 「[Opus 5.5] close ends one activity at Apple and keeps it ended. One whose own token no phone has given yet」
// 「[Opus 5.5] cannot be reached, and is only marked over.」
func (s *service) close(ctx context.Context, one *activity, now time.Time) error {
	if one.Token != "" {
		_, err := s.apple.send(ctx, told{Token: one.Token, Event: eventEnd, State: one.State, Dismissal: now.Unix(), Priority: 10})
		var no *refused
		if err != nil && !(errors.As(err, &no) && no.Gone) {
			return fmt.Errorf("%s was not ended: %w", one.ID, err)
		}
	}
	one.Ended = true
	if _, err := s.store.settle(ctx, one, "", ""); err != nil {
		return fmt.Errorf("%s was ended and not kept so: %w", one.ID, err)
	}
	return nil
}

// 「[Opus 5.5] Caller is the id an activity is kept under: whose it is, and the name its caller gave it.」
func (a asked) Caller(caller string) string { return caller + "/" + a.Activity }

// 「[Opus 5.5] phoneID is the id a phone's own token is kept under, beside the activities.」
// 「[Opus 5.5] PhoneSecret is the secret phone is given: the service's own, signed with the phone's name, so a」
// 「[Opus 5.5] phone's secret speaks for that phone only.」
func PhoneSecret(service, phone string) string {
	mac := hmac.New(sha256.New, []byte(service))
	mac.Write([]byte(phone))
	return hex.EncodeToString(mac.Sum(nil))
}

func phoneID(phone string) string { return "phone:" + phone }

// 「[Opus 5.5] withActivity names the activity in its attributes, so the phone can say the token Apple gives it for this one.」
func withActivity(attributes json.RawMessage, id string) (json.RawMessage, error) {
	var held map[string]json.RawMessage
	if err := json.Unmarshal(attributes, &held); err != nil {
		return nil, err
	}
	if held == nil {
		held = map[string]json.RawMessage{}
	}
	named, _ := json.Marshal(id)
	held["activity"] = named
	return json.Marshal(held)
}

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
	return answer{Status: http.StatusOK, Answer: kept.Answer, Closes: kept.Closes}
}

// 「[Opus 5.5] A phone's token is kept a year from the last time it said it.」
const phoneKept = 365 * 24 * time.Hour

// 「[Opus 5.5] untold is how long a start waits to be sent: past Apple's 3 seconds and the Lambda's 10.」
const untold = 30 * time.Second

func (s *service) hear(ctx context.Context, h heard) answer {
	if len(h.Action) > 0 {
		return s.pressed(ctx, h)
	}
	if h.Phone == "" || h.Token == "" {
		return refuse(http.StatusBadRequest, "a phone says which it is and its token, and this lacks one")
	}
	now := s.now()
	if h.Activity == "" {
		if err := s.store.put(ctx, &activity{ID: phoneID(h.Phone), Token: h.Token, Ended: true, Expires: now.Add(phoneKept).Unix()}); err != nil {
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
	was, err := s.store.keepToken(ctx, h.Activity[:at], h.Phone, h.Activity[at+1:], h.Token)
	switch {
	case err != nil:
		return refuse(http.StatusInternalServerError, "the activity's token was not kept: %v", err)
	case !was:
		return refuse(http.StatusNotFound, "%s is not the start going on %s here", h.Activity, h.Phone)
	}
	return answer{Status: http.StatusOK}
}

// 「[Opus 5.5] pressed keeps a press made on the phone as the answer of the start it names, and that start is over.」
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
			} `json:"context"`
		} `json:"action"`
	}
	if err := json.Unmarshal(h.Action, &stands); err != nil {
		return refuse(http.StatusBadRequest, "a press is A2UI's action, and this is none: %v", err)
	}
	id, start, chose := h.Activity[:at], h.Activity[at+1:], stands.Action.Context.Stands.Option
	was, err := s.store.keepAnswer(ctx, id, h.Phone, start, h.Action, chose, s.now().Add(stays).Unix())
	if err != nil {
		return refuse(http.StatusInternalServerError, "the press was not kept: %v", err)
	}
	if was {
		return answer{Status: http.StatusOK}
	}
	// 「[Opus 5.5] Another option pressed after the answer: never taken as if it were, the phone is told what was.」
	if kept, err := s.store.get(ctx, id); err == nil && kept != nil && kept.Phone == h.Phone && kept.Start == start && len(kept.Answer) > 0 {
		// 「[Opus 5.5] The same option said again once it is over is still the answer it gave.」
		if kept.Chose == chose {
			return answer{Status: http.StatusOK}
		}
		return refuse(http.StatusConflict, "%s was answered %q already; %q is not taken", h.Activity, kept.Chose, chose)
	}
	return refuse(http.StatusNotFound, "%s is not the start going on %s here", h.Activity, h.Phone)
}

// 「[Opus 5.5] wordOf says why attributes carry no word a start is given, or nothing where they do.」
// "when a start happens, perhaps you can give it one single word, less than 8 characters,"
// "and the island shows it when its in the smallest state."
func wordOf(attributes json.RawMessage) string {
	var said struct {
		Word *string `json:"word"`
	}
	if err := json.Unmarshal(attributes, &said); err != nil || said.Word == nil || *said.Word == "" {
		return "a start is given one word, less than 8 characters, which the island shows in its smallest form"
	}
	word := *said.Word
	if strings.IndexFunc(word, unicode.IsSpace) >= 0 {
		return fmt.Sprintf("a start is given one single word, and %q is more", word)
	}
	if utf8.RuneCountInString(word) >= 8 {
		return fmt.Sprintf("a start is given a word of less than 8 characters, and %q is longer", word)
	}
	return ""
}

func (s *service) wait(d time.Duration) {
	if s.sleep != nil {
		s.sleep(d)
		return
	}
	time.Sleep(d)
}

// 「[Opus 5.5] pace holds an update until its slot: 6 seconds after what was last displayed, at once for the first」
// 「[Opus 5.5] feed after an answer. A feed waits as the one queued, and a newer one takes its place. An approval」
// 「[Opus 5.5] asks of a feed displayed, after a queued one is. What it returns is the activity as its slot found it.」
func (s *service) pace(ctx context.Context, id string, a asked) (*activity, *answer) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		said := refuse(http.StatusInternalServerError, "the feed was not named: %v", err)
		return nil, &said
	}
	mine := hex.EncodeToString(nonce[:])
	queued := false
	began := s.now()
	for {
		kept, err := s.store.get(ctx, id)
		switch {
		case err != nil:
			said := refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
			return nil, &said
		case kept == nil || kept.Ended:
			said := refuse(http.StatusConflict, "%s is over", a.Activity)
			return nil, &said
		case queued && kept.Queued != mine:
			said := refuse(http.StatusTooManyRequests, "a newer feed took this one's place, so it was not put on: a feed has a queue of 1")
			return nil, &said
		case !a.Asks && kept.Asking && len(kept.Answer) == 0:
			said := refuse(http.StatusLocked, "%s is asked to approve; a feed follows its answer", a.Activity)
			return nil, &said
		}
		now := s.now()
		if a.Asks && kept.Queued != "" {
			if now.Sub(began) >= queuedAtMost {
				said := refuse(http.StatusLocked, "a feed of %s is still queued, and an approval asks of a feed displayed", a.Activity)
				return nil, &said
			}
			s.wait(200 * time.Millisecond)
			continue
		}
		if a.Asks && !kept.Fed && !kept.Asking {
			said := refuse(http.StatusPreconditionFailed, "%s shows no feed since it was last asked; a feed says what is approved, first", a.Activity)
			return nil, &said
		}
		slot := time.UnixMilli(kept.Put).Add(between)
		if !a.Asks && len(kept.Answer) > 0 && !kept.Fed {
			slot = time.Time{}
		}
		if !now.Before(slot) {
			at := now.UnixMilli()
			was := ""
			if queued {
				was = mine
			}
			took, err := s.store.reserve(ctx, id, kept.Start, kept.Put, at, a.Asks, was)
			if err != nil {
				said := refuse(http.StatusInternalServerError, "its slot was not taken: %v", err)
				return nil, &said
			}
			if !took {
				continue
			}
			kept.Put, kept.Queued = at, ""
			kept.Fed = !a.Asks
			kept.Asking = kept.Asking || a.Asks
			return kept, nil
		}
		if !a.Asks && !queued {
			took, err := s.store.queue(ctx, id, kept.Start, mine)
			if err != nil {
				said := refuse(http.StatusInternalServerError, "the feed was not queued: %v", err)
				return nil, &said
			}
			if !took {
				continue
			}
			queued = true
		}
		s.wait(slot.Sub(now))
	}
}
