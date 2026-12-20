package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	sacred "github.com/teranos/sacred-error"
)

// 「[Opus 5.5] rules are what this service refuses a caller over. A refusal is the caller's error: it asked too often, too」
// 「[Opus 5.5] much or too long. They are set stricter than Apple's, so Apple's own are never reached.」
type rules struct {
	MaxHours         int
	MaxActive        int
	MaxUrgentPerHour int
	// "you need to give it at least 6 seconds, before you decide to start the 1st feed"
	// "and another 6 sec before you put something else on it,"
	// "and a feed has a queue of 1"
	// "same rule for approval, but for an approval a feed needs to have been displayed first."
	// "feed after approval is allowed to happen immediately after. and continues with 6s cadence"
	// "but in reality the service should own this"
	Between time.Duration
	// 「[Opus 5.5] QueueLives is how long a queued feed's place holds without it: a request lives no longer.」
	QueueLives time.Duration
	// 「[Opus 5.5] QueuedAtMost is how long an approval waits for a queued feed to be displayed before it is asked.」
	QueuedAtMost time.Duration
	// "during the 5m after, there is an opportunity to break the 5m timer each time you get an approve,"
	// "max 6x stall break"
	// "a deny can be followed up by a different proposal"
	// "no, follow up needs to be quick"
	// 「[Opus 5.5] A follow-up is asked within what is left of the five minutes; its answer starts five anew.」
	FollowUps int
	// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
	Stays time.Duration
	// 「[Opus 5.5] Changes is how often a change is read again while other writes keep coming between its read and its write.」
	Changes int
	// 「[Opus 5.5] Untold is how long a start waits to be sent: past Apple's and the Lambda's own time.」
	Untold time.Duration
	// 「[Opus 5.5] Kept is how long an activity's row is kept after it starts.」
	Kept time.Duration
	// 「[Opus 5.5] PhoneKept is how long a phone's token is kept from the last time it said it.」
	PhoneKept time.Duration
	// 「[Opus 5.5] Poll is how long a request waits before it reads again what it waits on.」
	Poll time.Duration
}

// 「[Opus 5.5] activity is one Live Activity a caller started here, as it is kept between calls.」
type activity struct {
	ID string `dynamodbav:"id"`
	// 「[Opus 5.5] Version counts the writes of it: each is made over the version it read, or not at all.」
	Version int64  `dynamodbav:"version"`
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
	// 「[Opus 5.5] Closes is when the activity is ended: the time its caller gave it at its start, or, answered, five」
	// 「[Opus 5.5] minutes on, so what follows is seen.」
	Closes int64 `dynamodbav:"closes,omitempty"`
	// 「[Opus 5.5] Stalls counts the proposals that followed an answer, each asked within its five minutes.」
	Stalls int `dynamodbav:"stalls,omitempty"`
	// 「[Opus 5.5] Put is when the last thing was displayed on it, in unix milliseconds: the next waits its 6 seconds.」
	Put int64 `dynamodbav:"put,omitempty"`
	// 「[Opus 5.5] Fed is a feed displayed since it was last asked: an approval asks of it.」
	Fed bool `dynamodbav:"fed,omitempty"`
	// 「[Opus 5.5] Queued names the one feed waiting for its 6 seconds: a newer feed takes its place.」
	Queued string `dynamodbav:"queued,omitempty"`
	// 「[Opus 5.5] QueuedAt is when it took that place, in unix milliseconds: older than a request lives, it is none.」
	QueuedAt int64 `dynamodbav:"queued_at,omitempty"`
	// 「[Opus 5.5] Proposal is the approval asked last, by the name its caller gave it: a press is taken for it alone.」
	Proposal string `dynamodbav:"proposal,omitempty"`
	// 「[Opus 5.5] Answered is the proposal the kept answer is to.」
	Answered string `dynamodbav:"answered,omitempty"`
	// 「[Opus 5.5] Shown is the feed displayed last, by the name its caller gave it: an approval asks of it.」
	Shown string `dynamodbav:"shown,omitempty"`
	// 「[Opus 5.5] Sending is the put of an update on its way to Apple, in unix milliseconds; none once Apple took it」
	// 「[Opus 5.5] or it was given back: nothing is asked of a feed still on its way.」
	Sending int64 `dynamodbav:"sending,omitempty"`
	// 「[Opus 5.5] Took is the put of the last update Apple took: one taken before it never stands over what it displays.」
	Took int64 `dynamodbav:"took,omitempty"`
	// 「[Opus 5.5] AskedAt is the put of the proposal asked last: Apple took it once Took is that or later.」
	AskedAt int64 `dynamodbav:"asked_at,omitempty"`
	// 「[Opus 5.5] Closing is the activity being ended, by an end or the schedule: no press is taken from then on.」
	Closing string `dynamodbav:"closing,omitempty"`
}

// 「[Opus 5.5] asking is a proposal asked and not answered: nothing is fed over it, and nothing else is asked.」
func (a *activity) asking() bool { return a.Proposal != "" && a.Answered != a.Proposal }

// 「[Opus 5.5] answeredLast is the proposal asked last answered: what is asked next follows that answer up.」
func (a *activity) answeredLast() bool { return a.Proposal != "" && a.Answered == a.Proposal }

// 「[Opus 5.5] displaying is an update on its way to the phone, Apple not yet known to have taken it. On its way longer」
// 「[Opus 5.5] than a request lives, the request that sent it is gone: it is over, whatever became of it.」
func (a *activity) displaying(now time.Time, lives time.Duration) bool {
	return a.Sending != 0 && a.Sending > now.Add(-lives).UnixMilli()
}

// 「[Opus 5.5] past is the activity past its time: what its caller gave it, or its five minutes.」
func (a *activity) past(now time.Time) bool { return a.Closes > 0 && a.Closes <= now.Unix() }

type store interface {
	get(ctx context.Context, id string) (*activity, error)
	// 「[Opus 5.5] swap writes a whole, only while what is kept of it is still version was, nothing kept where was is 0:」
	// 「[Opus 5.5] false where another write came between.」
	swap(ctx context.Context, a *activity, was int64) (bool, error)
	put(ctx context.Context, a *activity) error
	// 「[Opus 5.5] active counts the phone's activities going since since; one never sent and started before untold is not going.」
	active(ctx context.Context, phone string, since, untold int64) (int, error)
	overdue(ctx context.Context, before, now int64) ([]*activity, error)
	// 「[Opus 5.5] spend keeps id until the moment given, and answers whether it was not kept already.」
	spend(ctx context.Context, id string, until int64) (bool, error)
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
	// 「[Opus 5.5] Proposal names what an update asks: a press says it, and is taken for it alone.」
	Proposal string `json:"proposal"`
	// 「[Opus 5.5] Of is the feed an approval asks of, where said: asked only while that feed is the one displayed.」
	Of string `json:"of"`
	// 「[Opus 5.5] Feed names an update that feeds: an approval says it as what it asks of.」
	Feed string `json:"feed"`
	// 「[Opus 5.5] Ends is when the service ends a start, in unix seconds, where said; an answer goes five minutes on.」
	Ends int64 `json:"ends"`
	// 「[Opus 5.5] Unanswered is an end said only while the proposal it names has no answer kept.」
	Unanswered bool `json:"unanswered"`
}

// 「[Opus 5.5] answer is what the caller is told back: Apple's id for what was sent, or why it was not sent.」
type answer struct {
	Status int      `json:"-"`
	APNsID string   `json:"apns_id,omitempty"`
	Why    string   `json:"why,omitempty"`
	Apple  *refused `json:"apple,omitempty"`
	// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
	// 「[Opus 5.5] Error is what was refused or failed, as the caller and the phone are answered with it.」
	Error *sacred.Error `json:"error,omitempty"`
	// 「[Opus 5.5] cause is the failure under it, whose stack says where in the code it came from.」
	cause error
	// 「[Opus 5.5] Answer is what was pressed on the phone, to the caller who asks for it; absent while nothing was.」
	Answer json.RawMessage `json:"answer,omitempty"`
	// 「[Opus 5.5] Closes is when the answered activity is ended, in unix seconds: until then it is fed.」
	Closes int64 `json:"closes,omitempty"`
	// 「[Opus 5.5] Proposal is the proposal the answer is to.」
	Proposal string `json:"proposal,omitempty"`
	// 「[Opus 5.5] Shown is the feed displayed, where an approval asked of another.」
	Shown string `json:"shown,omitempty"`
	// 「[Opus 5.5] Put is when an update was displayed, in unix milliseconds: a feed answered late is told from a newer one.」
	Put int64 `json:"put,omitempty"`
	// 「[Opus 5.5] Start is the start the activity goes by: its caller tells its own from one started anew under the name.」
	Start string `json:"start,omitempty"`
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
	case a.Asks && a.Event != eventUpdate:
		return refuse(http.StatusBadRequest, "only an update asks, and this is %s", a.Event)
	case a.Asks && a.Proposal == "":
		return refuse(http.StatusBadRequest, "an update that asks names its proposal, and this names none")
	// "for an approval a feed needs to have been displayed first."
	case a.Asks && a.Of == "":
		return refuse(http.StatusBadRequest, "an approval names the feed it asks of, and this names none")
	case a.Unanswered && (a.Event != eventEnd || a.Proposal == ""):
		return refuse(http.StatusBadRequest, "only an end is said unanswered, naming its proposal")
	case a.Ends != 0 && (a.Event != eventStart || a.Ends <= s.now().Unix()):
		return refuse(http.StatusBadRequest, "only a start says when it ends, and later than now")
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
	switch a.Event {
	case eventStart:
		return s.started(ctx, caller, id, start, a, t)
	case eventEnd:
		return s.ending(ctx, id, a, t)
	}
	return s.updated(ctx, id, a, t)
}

// 「[Opus 5.5] change applies f to the activity id as kept now, and writes what f made of it over that same version」
// 「[Opus 5.5] only: another write between the read and the write, it is read again and f applied anew. Every rule is」
// 「[Opus 5.5] checked in f, on the row as it is written. f returns what to write, nothing, or why not.」
func (s *service) change(ctx context.Context, id string, f func(k *activity) (*activity, *answer)) (*activity, *answer) {
	for try := 0; try < s.rules.Changes; try++ {
		kept, err := s.store.get(ctx, id)
		if err != nil {
			no := refuse(http.StatusInternalServerError, "%s was not read: %v", id, err)
			return nil, &no
		}
		was := int64(0)
		if kept != nil {
			was = kept.Version
		}
		next, no := f(kept)
		if no != nil || next == nil {
			return kept, no
		}
		next.ID, next.Version = id, was+1
		wrote, err := s.store.swap(ctx, next, was)
		if err != nil {
			no := refuse(http.StatusInternalServerError, "%s was not written: %v", id, err)
			return nil, &no
		}
		if wrote {
			return next, nil
		}
	}
	no := refuse(http.StatusServiceUnavailable, "%s was written by others %d times while this read it; ask again", id, s.rules.Changes)
	return nil, &no
}

// 「[Opus 5.5] going says why the activity k takes no update or end now, or nothing where it does.」
func (s *service) going(k *activity, a asked, now time.Time) *answer {
	var no answer
	switch {
	case k == nil:
		no = refuse(http.StatusNotFound, "%s was never started here", a.Activity)
	case k.Ended:
		no = refuse(http.StatusConflict, "%s is over", a.Activity)
	case k.Closing != "":
		no = refuse(http.StatusConflict, "%s is being ended", a.Activity)
	case k.past(now):
		no = refuse(http.StatusConflict, "%s is past its time", a.Activity)
	case now.Sub(time.Unix(k.Started, 0)) >= time.Duration(s.rules.MaxHours)*time.Hour:
		no = refuse(http.StatusConflict, "%s is past its %d hours", a.Activity, s.rules.MaxHours)
	default:
		return nil
	}
	return &no
}

// 「[Opus 5.5] urgent counts a priority 10 send on k, or says why it is over the hour's most.」
func (s *service) urgent(k *activity, a asked, now time.Time) *answer {
	if a.Priority != 10 {
		return nil
	}
	recent := s.recentUrgent(k, now)
	if len(recent) >= s.rules.MaxUrgentPerHour {
		no := refuse(http.StatusTooManyRequests, "%s was sent %d times at priority 10 this hour, and %d is the most", a.Activity, len(recent), s.rules.MaxUrgentPerHour)
		return &no
	}
	k.Urgent = append(recent, now.Unix())
	return nil
}

// 「[Opus 5.5] recentUrgent is what of one's urgent sends falls within the hour before now.」
func (s *service) recentUrgent(one *activity, now time.Time) []int64 {
	hourAgo := now.Add(-time.Hour).Unix()
	var recent []int64
	for _, at := range one.Urgent {
		if at > hourAgo {
			recent = append(recent, at)
		}
	}
	return recent
}

// 「[Opus 5.5] Caller is the id an activity is kept under: whose it is, and the name its caller gave it.」
func (a asked) Caller(caller string) string { return caller + "/" + a.Activity }

func (s *service) wait(d time.Duration) {
	if s.sleep != nil {
		s.sleep(d)
		return
	}
	time.Sleep(d)
}
