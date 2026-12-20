package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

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
	// 「[Opus 5.5] Attesting is how long a challenge given a phone holds, and how long the key it attested waits to be」
	// 「[Opus 5.5] vouched for.」
	Attesting time.Duration
}

// 「[Opus 5.5] activity is one Live Activity a caller started here, as it is kept between calls.」
type activity struct {
	ID string `dynamodbav:"id"`
	// 「[Opus 5.5] Key is a phone's key's public half, as App Attest made it: 65 uncompressed bytes of P-256.」
	Key []byte `dynamodbav:"key,omitempty"`
	// 「[Opus 5.5] KeyID is the key's id, as App Attest names it: the SHA-256 of Key.」
	KeyID []byte `dynamodbav:"key_id,omitempty"`
	// 「[Opus 5.5] Counter is how many times the key had signed when it last signed what was taken.」
	Counter uint32 `dynamodbav:"counter,omitempty"`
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
	// 「[Opus 5.5] attests is what a phone's key is checked against. Set, this run is the phones' door and nothing else.」
	attests *attesting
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
	// 「[Opus 5.5] Challenge is what a phone attests its key over, in base64.」
	Challenge string `json:"challenge,omitempty"`
	// 「[Opus 5.5] Key is the id of a phone's key, attested or vouched for, in hex.」
	Key string `json:"key,omitempty"`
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
	if a.Event == eventTrust {
		return s.trust(ctx, a.Phone)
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

// 「[Opus 5.5] started starts the activity id as start. It is kept before Apple is told, over nothing going: the phone」
// 「[Opus 5.5] may hand its token for it as soon as the activity is up, and finds its start.」
func (s *service) started(ctx context.Context, caller, id, start string, a asked, t told) answer {
	now := s.now()
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	}
	// 「[Opus 5.5] Answered and past its five minutes, not yet ended by the schedule: ended here, then started anew.」
	if kept != nil && !kept.Ended && kept.past(now) {
		closed, err := s.close(ctx, kept, now)
		if err != nil {
			return refuse(http.StatusBadGateway, "%s is past its time, and it was not ended: %v", a.Activity, err)
		}
		if !closed {
			return refuse(http.StatusConflict, "%s is past its time, and was ended, started anew or answered meanwhile, or an update of it is on its way", a.Activity)
		}
		kept.Ended = true
	}
	if no := startedAlready(kept, a, now, s.rules.Untold); no != nil {
		return *no
	}
	// 「[Opus 5.5] A start by a token alone is on the phone that token is of: counted apart from every other phone's.」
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
	running, err := s.store.active(ctx, phone, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix(), now.Add(-s.rules.Untold).Unix())
	if err != nil {
		return refuse(http.StatusInternalServerError, "the phone's activities were not counted: %v", err)
	}
	if running >= s.rules.MaxActive {
		return refuse(http.StatusTooManyRequests, "the phone has %d Live Activities going, and %d is the most", running, s.rules.MaxActive)
	}
	var urgent []int64
	if a.Priority == 10 {
		urgent = []int64{now.Unix()}
	}
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		if no := startedAlready(k, a, now, s.rules.Untold); no != nil {
			return nil, no
		}
		return &activity{Caller: caller, Phone: phone, Started: now.Unix(), Start: start, Expires: now.Add(s.rules.Kept).Unix(),
			Put: now.UnixMilli(), Closes: a.Ends, State: a.State, Urgent: urgent}, nil
	}); no != nil {
		no.Why += ", and Apple was not told"
		return *no
	}
	sent, err := s.apple.send(ctx, t)
	if err != nil {
		given := s.endedHere(ctx, id, start)
		var no *refused
		if errors.As(err, &no) {
			return answer{Status: http.StatusBadGateway, Why: err.Error() + given, Apple: no, cause: err}
		}
		return refuse(http.StatusBadGateway, "%v%s", err, given)
	}
	if _, no := s.change(ctx, id, func(k *activity) (*activity, *answer) {
		if k == nil || k.Start != start {
			no := refuse(http.StatusConflict, "Apple took the start, and %s was started anew meanwhile, so it was not marked sent", a.Activity)
			return nil, &no
		}
		k.Sent, k.Put = true, s.now().UnixMilli()
		return k, nil
	}); no != nil {
		no.APNsID = sent
		return *no
	}
	return answer{Status: http.StatusOK, APNsID: sent, Start: start}
}

// 「[Opus 5.5] startedAlready says why k holds its name from a start, or nothing where it does not. A start Apple never」
// 「[Opus 5.5] took, and no phone gave a token for, is not going once untold has passed: whatever cut it off, its name」
// 「[Opus 5.5] is free again.」
func startedAlready(k *activity, a asked, now time.Time, untold time.Duration) *answer {
	if k != nil && !k.Ended && (k.Sent || k.Started > now.Add(-untold).Unix()) {
		no := refuse(http.StatusConflict, "%s is started already", a.Activity)
		return &no
	}
	return nil
}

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
		if !a.Asks {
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

// 「[Opus 5.5] phoneID is the id a phone's own token is kept under, beside the activities.」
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
	// 「[Opus 5.5] Challenge asks for something to attest a key over.」
	Challenge bool `json:"challenge,omitempty"`
	// 「[Opus 5.5] Attest is the key App Attest made, attested over the challenge.」
	Attest *attestSaid `json:"attest,omitempty"`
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

// 「[Opus 5.5] wordOf says why attributes carry no word a start is given, or nothing where they do.」
// "when a start happens, perhaps you can give it one single word, less than 8 characters,"
// "and the island shows it when its in the smallest state."
func wordOf(attributes json.RawMessage) string {
	// 「[Opus 5.5] Read by the key the island reads, exactly: Go's own decoding would take Word for word.」
	var held map[string]json.RawMessage
	var word string
	if err := json.Unmarshal(attributes, &held); err != nil || json.Unmarshal(held["word"], &word) != nil || word == "" {
		return "a start is given one word, less than 8 characters, which the island shows in its smallest form"
	}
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
