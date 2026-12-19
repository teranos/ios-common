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
	// 「[Opus 5.5] Settled is the put Apple was last known to take, in unix milliseconds: while Put is another, what was」
	// 「[Opus 5.5] put last is still on its way, and nothing is asked of it.」
	Settled int64 `dynamodbav:"settled,omitempty"`
	// 「[Opus 5.5] Closing is the activity being ended, by an end said unanswered or the schedule: no press is taken then.」
	Closing string `dynamodbav:"closing,omitempty"`
	// 「[Opus 5.5] Unless is never kept: an end settles only while the proposal it names has no answer.」
	Unless string `dynamodbav:"-"`
}

// 「[Opus 5.5] asking is a proposal asked and not answered: nothing is fed over it, and nothing else is asked.」
func (a *activity) asking() bool { return a.Proposal != "" && a.Answered != a.Proposal }

// 「[Opus 5.5] answeredLast is the proposal asked last answered: what is asked next follows that answer up.」
func (a *activity) answeredLast() bool { return a.Proposal != "" && a.Answered == a.Proposal }

// 「[Opus 5.5] displaying is what was put last still on its way to the phone: Apple not known to have taken it. A slot」
// 「[Opus 5.5] taken lets go of what was settled, so the two are never the same moment by chance.」
func (a *activity) displaying() bool { return a.Put != a.Settled }

// 「[Opus 5.5] past is the activity past its time: what its caller gave it, or its five minutes.」
func (a *activity) past(now time.Time) bool { return a.Closes > 0 && a.Closes <= now.Unix() }

// 「[Opus 5.5] reservation is the slot an update took: what it gives back where Apple did not take it.」
type reservation struct {
	// 「[Opus 5.5] Seen is what was last put, Settled what Apple was last known to take, and At this one, in unix」
	// 「[Opus 5.5] milliseconds; Now in unix seconds.」
	Seen, Settled, At, Now int64
	// 「[Opus 5.5] Mine is the queued feed's name, where it waited as the one queued.」
	Mine string
	// 「[Opus 5.5] Proposal is what an approval asks, and Prior the proposal asked before it.」
	Proposal, Prior string
	// 「[Opus 5.5] FollowsUp is an approval after an answer, and Stalls the follow-ups before it.」
	FollowsUp bool
	Stalls    int
}

// 「[Opus 5.5] queueLives is how long a queued feed's place holds without it: a request lives no longer.」
const queueLives = 20 * time.Second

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
	// 「[Opus 5.5] begin writes a start, only over the start was or, where was is none, where nothing is kept.」
	begin(ctx context.Context, a *activity, was string) (bool, error)
	// 「[Opus 5.5] queue names mine the one feed waiting on the activity id, at at, while it is start and going.」
	queue(ctx context.Context, id, start, mine string, at int64) (bool, error)
	// 「[Opus 5.5] dequeue lets go of mine's place, while it is still mine.」
	dequeue(ctx context.Context, id, start, mine string) error
	// 「[Opus 5.5] reserve takes the activity's next slot as r says, while it is start, going and in its time, what」
	// 「[Opus 5.5] was last put is still r.Seen and, where r.Mine is said, r.Mine is the one queued. An approval's slot」
	// 「[Opus 5.5] asks r.Proposal of a feed displayed, over r.Prior. false where not.」
	reserve(ctx context.Context, id, start string, r reservation) (bool, error)
	// 「[Opus 5.5] closeUnless closes the activity id at at, while it is start, going, asks proposal and proposal has」
	// 「[Opus 5.5] no answer kept: from then on no press is taken.」
	closeUnless(ctx context.Context, id, start, proposal string, at int64) (bool, error)
	// 「[Opus 5.5] claim marks the activity id closing, while it is start, going, and started at before or closes by」
	// 「[Opus 5.5] now: from then on no press is taken. false where it is not.」
	claim(ctx context.Context, id, start string, before, now int64) (bool, error)
	// 「[Opus 5.5] unput gives back what reserve took for r, while r is still the last put.」
	unput(ctx context.Context, id, start string, r reservation) error
	// 「[Opus 5.5] spend keeps id until the moment given, and answers whether it was not kept already.」
	spend(ctx context.Context, id string, until int64) (bool, error)
	// 「[Opus 5.5] keepToken sets only the token of the activity id, and only while it is the start on phone named start:」
	// 「[Opus 5.5] it answers whether it was that start. Nothing else of the activity is written.」
	keepToken(ctx context.Context, id, phone, start, token string) (bool, error)
	// 「[Opus 5.5] keepAnswer keeps action as the answer to proposal, closing at closes, only while proposal is the one」
	// 「[Opus 5.5] asked on the start named start on phone, unanswered, going and in its time at now; or takes the」
	// 「[Opus 5.5] same option said again for it. It answers whether it was either.」
	keepAnswer(ctx context.Context, id, phone, start, proposal string, action json.RawMessage, chose string, closes, now int64) (bool, error)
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
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	}
	// 「[Opus 5.5] seen is the token kept when this was read: a token the caller gives replaces only that one.」
	var seen string
	// 「[Opus 5.5] reserved is the slot an update took, given back where Apple does not take it.」
	var reserved *reservation
	lasts := time.Duration(s.rules.MaxHours) * time.Hour
	if a.Event == eventStart {
		// 「[Opus 5.5] A start Apple never took, and no phone gave a token for, is not going once untold has」
		// 「[Opus 5.5] passed: whatever cut it off, its name is free again.」
		// 「[Opus 5.5] Answered and past its five minutes, not yet ended by the schedule: ended here, then started anew.」
		if kept != nil && !kept.Ended && kept.past(now) {
			closed, err := s.close(ctx, kept, now)
			if err != nil {
				return refuse(http.StatusBadGateway, "%s is past its time, and it was not ended: %v", a.Activity, err)
			}
			if !closed {
				return refuse(http.StatusConflict, "%s was past its time, and was ended, started anew or answered meanwhile", a.Activity)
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
		was := ""
		if kept != nil {
			was = kept.Start
		}
		kept = &activity{ID: id, Caller: caller, Phone: phone, Started: now.Unix(), Start: start, Expires: now.Add(24 * time.Hour).Unix(),
			Put: now.UnixMilli(), Settled: now.UnixMilli(), Closes: a.Ends, Unless: was}
	} else {
		switch {
		case kept == nil:
			return refuse(http.StatusNotFound, "%s was never started here", a.Activity)
		case kept.Ended:
			return refuse(http.StatusConflict, "%s is over", a.Activity)
		case kept.past(now):
			return refuse(http.StatusConflict, "%s is past its time", a.Activity)
		case now.Sub(time.Unix(kept.Started, 0)) >= lasts:
			return refuse(http.StatusConflict, "%s is past its %d hours", a.Activity, s.rules.MaxHours)
		}
		seen = kept.Token
		if a.Token != "" {
			kept.Token = a.Token
		}
		// 「[Opus 5.5] An update waits for its slot first, and its token is asked for then: feeds said right after a」
		// 「[Opus 5.5] start keep the order they came in, and the phone has said the token by the time a slot comes.」
		if kept.Token == "" && a.Event != eventUpdate {
			// 「[Opus 5.5] Too early, not refused: the phone says it once the activity is up, and the caller asks again.」
			return refuse(http.StatusTooEarly, "%s's phone has not said the activity's own token yet", a.Activity)
		}
		t.Token = kept.Token
		if a.Unanswered && kept.Answered == a.Proposal {
			return answer{Status: http.StatusConflict, Why: fmt.Sprintf("%s's proposal was answered, so it was not ended", a.Activity),
				Answer: kept.Answer, Proposal: kept.Answered, Closes: kept.Closes}
		}
		if a.Priority == 10 {
			// 「[Opus 5.5] Over its urgent sends: refused before anything is closed or a slot taken, so nothing stands」
			// 「[Opus 5.5] closed or asked unsent.」
			if recent := s.recentUrgent(kept, now); len(recent) >= s.rules.MaxUrgentPerHour {
				return refuse(http.StatusTooManyRequests, "%s was sent %d times at priority 10 this hour, and %d is the most", a.Activity, len(recent), s.rules.MaxUrgentPerHour)
			}
		}
		if a.Unanswered && kept.Proposal != a.Proposal {
			return refuse(http.StatusConflict, "%s asks another proposal now; this end was said of one before it, and nothing was ended", a.Activity)
		}
		if a.Unanswered {
			// 「[Opus 5.5] Closed before Apple is told, while its proposal has no answer: a press from then on is past its」
			// 「[Opus 5.5] time, so no answer is taken that the phone shows ended. Apple not reached, the schedule ends it.」
			closed, err := s.store.closeUnless(ctx, id, kept.Start, a.Proposal, now.Unix())
			if err != nil {
				return refuse(http.StatusInternalServerError, "%s was not closed, and Apple was not told: %v", a.Activity, err)
			}
			if !closed {
				again, err := s.store.get(ctx, id)
				if err == nil && again != nil && again.Start == kept.Start && again.Answered == a.Proposal {
					return answer{Status: http.StatusConflict, Why: fmt.Sprintf("%s's proposal was answered, so it was not ended", a.Activity),
						Answer: again.Answer, Proposal: again.Answered, Closes: again.Closes}
				}
				return refuse(http.StatusConflict, "%s was ended, started anew or asked another proposal meanwhile, and Apple was not told (%v)", a.Activity, err)
			}
			kept.Closes = now.Unix()
		}
		if a.Event == eventUpdate {
			// 「[Opus 5.5] Held to its slot, on the start it was asked on, and told with that start's token.」
			paced, r, said := s.pace(ctx, id, kept.Start, a)
			if said != nil {
				return *said
			}
			kept, reserved = paced, &r
			seen = kept.Token
			if a.Token != "" {
				kept.Token = a.Token
			}
			t.Token = kept.Token
		}
	}
	if a.Priority == 10 {
		recent := s.recentUrgent(kept, now)
		if len(recent) >= s.rules.MaxUrgentPerHour {
			given := ""
			if reserved != nil {
				// 「[Opus 5.5] Sent meanwhile by another: the slot this took is given back.」
				if back := s.store.unput(ctx, id, kept.Start, *reserved); back != nil {
					given = fmt.Sprintf("; what it took was not given back: %v", back)
				}
			}
			return refuse(http.StatusTooManyRequests, "%s was sent %d times at priority 10 this hour, and %d is the most%s", a.Activity, len(recent), s.rules.MaxUrgentPerHour, given)
		}
		kept.Urgent = append(recent, now.Unix())
	}
	if a.Event == eventStart {
		// 「[Opus 5.5] A start is kept before Apple is told: the phone may hand its token for it as soon as the」
		// 「[Opus 5.5] activity is up, and finds its start. It is not written again after, so that token stays.」
		kept.State = a.State
		began, err := s.store.begin(ctx, kept, kept.Unless)
		kept.Unless = ""
		switch {
		case err != nil:
			return refuse(http.StatusInternalServerError, "the start was not kept, and Apple was not told: %v", err)
		case !began:
			return refuse(http.StatusConflict, "%s was started meanwhile, and Apple was not told", a.Activity)
		}
	}
	sent, err := s.apple.send(ctx, t)
	given := ""
	if err != nil && reserved != nil {
		// 「[Opus 5.5] Not displayed: its slot is given back, and a proposal it asked leaves the one before as it was.」
		if back := s.store.unput(ctx, id, kept.Start, *reserved); back != nil {
			given = fmt.Sprintf("; what it took was not given back: %v", back)
		}
	}
	var no *refused
	if errors.As(err, &no) {
		if no.Gone || a.Event == eventStart {
			kept.Ended = true
			_, _ = s.store.settle(ctx, kept, "", "")
		}
		return answer{Status: http.StatusBadGateway, Why: err.Error() + given, Apple: no}
	}
	if err != nil {
		if a.Event == eventStart {
			kept.Ended = true
			_, _ = s.store.settle(ctx, kept, "", "")
		}
		return refuse(http.StatusBadGateway, "%v%s", err, given)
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
		kept.Settled = kept.Put
		if !a.Asks {
			kept.Fed, kept.Shown = true, a.Feed
		}
	}
	if a.Unanswered {
		kept.Unless = a.Proposal
	}
	wrote, err := s.store.settle(ctx, kept, seen, a.Token)
	switch {
	case err != nil && wrote:
		// 「[Opus 5.5] Kept, all but the caller's token: what Apple took stands, and asking again would tell it twice.」
		return answer{Status: http.StatusOK, APNsID: sent, Why: fmt.Sprintf("Apple took it and it was kept; %v", err)}
	case err != nil:
		return answer{Status: http.StatusInternalServerError, APNsID: sent, Why: fmt.Sprintf("Apple took it, and the activity was not kept: %v", err)}
	case !wrote && a.Unanswered:
		return answer{Status: http.StatusConflict, APNsID: sent, Why: fmt.Sprintf("Apple took the end, and %s was ended, started anew or its proposal answered meanwhile, so this was not kept", a.Activity)}
	case !wrote:
		return answer{Status: http.StatusConflict, APNsID: sent, Why: fmt.Sprintf("Apple took it, and %s was ended or started anew meanwhile, so this was not kept", a.Activity)}
	case a.Event == eventUpdate:
		return answer{Status: http.StatusOK, APNsID: sent, Put: kept.Put}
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
		// 「[Opus 5.5] Not closed: no longer overdue when it was to be, answered or ended meanwhile; nothing failed.」
		if _, err := s.close(ctx, one, now); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// 「[Opus 5.5] close ends one activity at Apple and keeps it ended. One whose own token no phone has given yet」
// 「[Opus 5.5] cannot be reached, and is only marked over. Marked closing first, while it is still overdue as kept」
// 「[Opus 5.5] now, not as one was read: a press that gave it more time is never ended over. false where it was not.」
func (s *service) close(ctx context.Context, one *activity, now time.Time) (bool, error) {
	claimed, err := s.store.claim(ctx, one.ID, one.Start, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix(), now.Unix())
	switch {
	case err != nil:
		return false, fmt.Errorf("%s was not marked closing, and was not ended: %w", one.ID, err)
	case !claimed:
		return false, nil
	}
	if one.Token != "" {
		_, err := s.apple.send(ctx, told{Token: one.Token, Event: eventEnd, State: one.State, Dismissal: now.Unix(), Priority: 10})
		var no *refused
		if err != nil && !(errors.As(err, &no) && no.Gone) {
			return false, fmt.Errorf("%s was not ended: %w", one.ID, err)
		}
	}
	one.Ended = true
	wrote, err := s.store.settle(ctx, one, "", "")
	switch {
	case err != nil:
		return false, fmt.Errorf("%s was ended and not kept so: %w", one.ID, err)
	case !wrote:
		return false, fmt.Errorf("%s: %w", one.ID, errMeanwhile)
	}
	return true, nil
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

// 「[Opus 5.5] errMeanwhile is an activity ended or started anew while it was being closed.」
var errMeanwhile = errors.New("ended or started anew meanwhile")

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
	return answer{Status: http.StatusOK, Answer: kept.Answer, Closes: kept.Closes, Proposal: kept.Answered}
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
	now := s.now()
	was, err := s.store.keepAnswer(ctx, id, h.Phone, start, proposal, h.Action, chose, now.Add(stays).Unix(), now.Unix())
	if err != nil {
		return refuse(http.StatusInternalServerError, "the press was not kept: %v", err)
	}
	if was {
		return answer{Status: http.StatusOK}
	}
	kept, err := s.store.get(ctx, id)
	switch {
	case err != nil:
		return refuse(http.StatusInternalServerError, "the press was not kept, and the activity was not read: %v", err)
	case kept == nil || kept.Phone != h.Phone || kept.Start != start:
		return refuse(http.StatusNotFound, "%s is not the start going on %s here", h.Activity, h.Phone)
	// 「[Opus 5.5] The same option said again once it is over is still the answer it gave.」
	case kept.Answered == proposal && kept.Chose == chose:
		return answer{Status: http.StatusOK}
	// 「[Opus 5.5] Another option pressed after the answer: never taken as if it were, the phone is told what was.」
	case kept.Answered == proposal:
		return refuse(http.StatusConflict, "%s was answered %q already; %q is not taken", h.Activity, kept.Chose, chose)
	case kept.Proposal != proposal:
		return refuse(http.StatusConflict, "%s asks another proposal now; this press was on one before it, and is not taken", h.Activity)
	}
	return refuse(http.StatusConflict, "%s is over or past its time; the press came after, and is not taken", h.Activity)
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

// 「[Opus 5.5] pace holds an update to start until its slot: 6 seconds after what was last displayed, at once for the」
// 「[Opus 5.5] first feed after an answer. A feed waits as the one queued, and a newer one takes its place. An approval」
// 「[Opus 5.5] asks of a feed displayed, after a queued one is, and while no other is asked. It returns the activity as」
// 「[Opus 5.5] its slot found it, and the slot.」
func (s *service) pace(ctx context.Context, id, start string, a asked) (*activity, reservation, *answer) {
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		said := refuse(http.StatusInternalServerError, "the feed was not named: %v", err)
		return nil, reservation{}, &said
	}
	mine := hex.EncodeToString(nonce[:])
	queued := false
	// 「[Opus 5.5] Refused while queued: its place is let go of, or the refusal says it was not.」
	stop := func(said answer) (*activity, reservation, *answer) {
		if queued {
			if err := s.store.dequeue(ctx, id, start, mine); err != nil {
				said.Why += fmt.Sprintf("; its place in the queue was not let go of: %v", err)
			}
		}
		return nil, reservation{}, &said
	}
	began := s.now()
	for {
		kept, err := s.store.get(ctx, id)
		now := s.now()
		switch {
		case err != nil:
			return stop(refuse(http.StatusInternalServerError, "the activity was not read: %v", err))
		case kept == nil || kept.Ended:
			return stop(refuse(http.StatusConflict, "%s is over", a.Activity))
		case kept.Start != start:
			return stop(refuse(http.StatusConflict, "%s was started anew while this waited", a.Activity))
		case kept.past(now):
			return stop(refuse(http.StatusConflict, "%s is past its time", a.Activity))
		case queued && kept.Queued != mine:
			queued = false
			return stop(refuse(http.StatusTooManyRequests, "a newer feed took this one's place, so it was not put on: a feed has a queue of 1"))
		case !a.Asks && kept.asking():
			return stop(refuse(http.StatusLocked, "%s is asked to approve; a feed follows its answer", a.Activity))
		}
		if a.Asks {
			switch {
			// 「[Opus 5.5] Asked already, by this same proposal, and Apple took it: a retry whose answer was lost.」
			// 「[Opus 5.5] Nothing is sent twice.」
			case kept.Proposal == a.Proposal && !kept.displaying():
				return kept, reservation{}, &answer{Status: http.StatusOK, Why: fmt.Sprintf("%s asks this proposal already", a.Activity)}
			// 「[Opus 5.5] This same proposal on its way: asked once it is taken, or, refused, given back and asked by this.」
			case kept.Proposal == a.Proposal:
				if now.Sub(began) >= queuedAtMost {
					return stop(refuse(http.StatusServiceUnavailable, "%s's proposal is still on its way to the phone; ask again", a.Activity))
				}
				s.wait(200 * time.Millisecond)
				continue
			case kept.asking():
				return stop(refuse(http.StatusConflict, "%s asks another proposal already, unanswered", a.Activity))
			// 「[Opus 5.5] A feed queued, or put and on its way: asked of once it is displayed.」
			case kept.displaying() || kept.Queued != "" && kept.QueuedAt > now.Add(-queueLives).UnixMilli():
				if now.Sub(began) >= queuedAtMost {
					return stop(refuse(http.StatusLocked, "a feed of %s is still queued or on its way, and an approval asks of a feed displayed", a.Activity))
				}
				s.wait(200 * time.Millisecond)
				continue
			case !kept.Fed:
				return stop(refuse(http.StatusPreconditionFailed, "%s shows no feed since it was last asked; a feed says what is approved, first", a.Activity))
			case a.Of != kept.Shown:
				said := refuse(http.StatusConflict, "%s displays another feed than the one this asks of", a.Activity)
				said.Shown = kept.Shown
				return stop(said)
			case kept.answeredLast() && kept.Stalls >= followUps:
				return stop(refuse(http.StatusTooManyRequests, "%s was followed up %d times after its answers, and that is the most", a.Activity, followUps))
			}
		}
		slot := time.UnixMilli(kept.Put).Add(between)
		// 「[Opus 5.5] At once is the one feed after the answer: one on its way already holds the next to its 6 seconds.」
		if !a.Asks && kept.answeredLast() && !kept.Fed && !kept.displaying() {
			slot = time.Time{}
		}
		if !now.Before(slot) {
			if kept.Token == "" && a.Token == "" {
				// 「[Opus 5.5] Too early, not refused: the phone says it once the activity is up, and the caller asks again.」
				return stop(refuse(http.StatusTooEarly, "%s's phone has not said the activity's own token yet", a.Activity))
			}
			r := reservation{Seen: kept.Put, Settled: kept.Settled, At: now.UnixMilli(), Now: now.Unix()}
			if queued {
				r.Mine = mine
			}
			if a.Asks {
				r.Proposal, r.Prior, r.FollowsUp, r.Stalls = a.Proposal, kept.Proposal, kept.answeredLast(), kept.Stalls
			}
			took, err := s.store.reserve(ctx, id, start, r)
			if err != nil {
				return stop(refuse(http.StatusInternalServerError, "its slot was not taken: %v", err))
			}
			if !took {
				continue
			}
			kept.Put, kept.Settled, kept.Queued, kept.QueuedAt = r.At, 0, "", 0
			if a.Asks {
				kept.Fed, kept.Proposal = false, a.Proposal
				if r.FollowsUp {
					kept.Stalls++
				}
			}
			return kept, r, nil
		}
		if !a.Asks && !queued {
			took, err := s.store.queue(ctx, id, start, mine, now.UnixMilli())
			if err != nil {
				return stop(refuse(http.StatusInternalServerError, "the feed was not queued: %v", err))
			}
			if !took {
				continue
			}
			queued = true
		}
		s.wait(slot.Sub(now))
	}
}
