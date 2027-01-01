package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
)

// 「[Opus 5.5] rules are what this service refuses a caller over. A refusal is the caller's error: it asked too often, too」
// 「[Opus 5.5] much or too long. They are set stricter than Apple's, so Apple's own are never reached.」
type rules struct {
	MaxHours         int
	MaxActive        int
	MaxUrgentPerHour int
	// "you need to give it at least 6 seconds, before you decide to start the 1st feed"
	// "and another 6 sec before you put something else on it,"
	// 「[Fable 5.2] The 6 seconds are a setting, counted from the last thing displayed, the start included.」
	FeedEvery time.Duration
	// "max 6x stall break"
	// 「[Fable 5.2] A proposal asked after an answer follows it up, while the activity still stays; how often is a setting.」
	MaxFollowUps int
}

// "it would be way more interesting if it kept streaming for like 5 minutes, so you actually see what happened."
// 「[Opus 5.5] One for every service built: PhoneService takes the press, and has no other rule.」
const stays = 5 * time.Minute

// 「[Opus 5.5] activity is one Live Activity a caller started here, as it is kept between calls.」
type activity struct {
	ID      string `dynamodbav:"id"`
	Caller  string `dynamodbav:"caller"`
	Phone   string `dynamodbav:"phone"`
	Started int64  `dynamodbav:"started"`
	// 「[Opus 5.5] Start is this start's own random name: a token the phone says is kept only for the start it names.」
	Start string `dynamodbav:"start"`
	// 「[Opus 5.5] Sent is set once Apple took the start, or the phone gave a token for it: the activity is up.」
	Sent   bool            `dynamodbav:"sent"`
	Token  string          `dynamodbav:"token"`
	State  json.RawMessage `dynamodbav:"state"`
	Ended  bool            `dynamodbav:"ended"`
	Urgent []int64         `dynamodbav:"urgent"`
	// 「[Opus 5.5] Sends counts every change to Urgent, and only goes up: a write that holds to the count it read」
	// 「[Opus 5.5] finds any change made since, even one that left Urgent as long as it was.」
	Sends   int64 `dynamodbav:"sends"`
	Expires int64 `dynamodbav:"expires"`
	// 「[Fable 5.2] Ends is when the service ends it, where its start gave a time. 0 where it gave none.」
	Ends int64 `dynamodbav:"ends"`
	// 「[Opus 5.5] Put is when Apple took the last feed, in unix milliseconds: the next feed's 6 seconds count」
	// 「[Opus 5.5] from it, or from Started where none was fed.」
	Put int64 `dynamodbav:"put"`
	// "and a feed has a queue of 1"
	// 「[Opus 5.5] Queued is the ticket of the feed in that queue: a newer feed takes its place.」
	Queued string `dynamodbav:"queued"`
	// 「[Opus 5.5] Sending is the ticket of the feed on its way to Apple, since SendingAt in unix milliseconds.」
	Sending   string `dynamodbav:"sending"`
	SendingAt int64  `dynamodbav:"sending_at"`
	// 「[Opus 5.5] Fed is the name of the feed displayed since the last proposal, "" where none was.」
	Fed string `dynamodbav:"fed"`
	// 「[Opus 5.5] Asked is the proposal asked last, since AskedAt in unix milliseconds, and Answered what was」
	// 「[Opus 5.5] pressed on it, "" until it is. FollowUps counts the proposals asked after an answer.」
	Asked     string `dynamodbav:"asked"`
	AskedAt   int64  `dynamodbav:"asked_at"`
	Answered  string `dynamodbav:"answered"`
	FollowUps int    `dynamodbav:"followups"`
	// 「[Opus 5.5] Answer is the press whole, and Closes when the service ends it after it, in unix seconds: 0 where」
	// 「[Opus 5.5] nothing was answered.」
	Answer json.RawMessage `dynamodbav:"answer"`
	Closes int64           `dynamodbav:"closes"`
	// 「[Opus 5.5] Ending is when an end of this start was taken on its way to Apple, in unix seconds: 0 where none is.」
	// 「[Opus 5.5] No press is taken while it stands.」
	Ending int64 `dynamodbav:"ending"`
	// 「[Opus 5.6] Pressed is the number of the last of Presses.」
	Presses []press `dynamodbav:"presses,omitempty"`
	Pressed int64   `dynamodbav:"pressed"`
	// 「[Fable 5.2] Tell is where the caller of a message is told of a press on it: A2A2HServiceStartRequest.tell.」
	Tell string `dynamodbav:"tell,omitempty"`
	// 「[Opus 5.6] Face is a phone's own: RegisterPhoneRequest.face, as rns.proto says it.」
	Face []byte `dynamodbav:"face,omitempty"`
}

// 「[Opus 5.6] Number is when it was pressed, in unix milliseconds, and always above the one before: a caller that」
// 「[Opus 5.6] read up to one misses none after it, whatever was started since.」
type press struct {
	Number int64           `dynamodbav:"number"`
	Option string          `dynamodbav:"option"`
	Action json.RawMessage `dynamodbav:"action"`
}

type store interface {
	get(ctx context.Context, id string) (*activity, error)
	put(ctx context.Context, a *activity) error
	// 「[Fable 5.2] begin keeps a as a start, in one step, only where nothing of its name is going: it answers whether」
	// 「[Fable 5.2] it was kept. A start never sent, started at or before untold, is not going.」
	// 「[Opus 5.6] Nor is it kept where another was pressed since a.Pressed: a carries the presses before it.」
	begin(ctx context.Context, a *activity, untold int64) (bool, error)
	// 「[Opus 5.6] asks keeps a as an approval asked, in one step, only where none of its name was, or where that one is over」
	// 「[Opus 5.6] and never came up: it answers whether it was kept. One answered, or ended by its caller, stays.」
	asks(ctx context.Context, a *activity) (bool, error)
	// 「[Opus 5.6] register keeps what a phone says of itself until until. No face said leaves the one it said before.」
	register(ctx context.Context, id, token string, face []byte, until int64) error
	// 「[Opus 5.5] active is the phone's activities going since since; one never sent and started before untold is not going.」
	active(ctx context.Context, phone string, since, untold int64) ([]*activity, error)
	// 「[Fable 5.2] overdue are the activities going that started at or before before, or whose own end is at or before now.」
	// 「[Opus 5.6] One of a2a2h stays until End (rns.proto, A2A2HService): its hours never make it overdue.」
	overdue(ctx context.Context, before, now int64) ([]*activity, error)
	// 「[Opus 5.5] spend keeps id until the moment given, and answers whether it was not kept already.」
	spend(ctx context.Context, id string, until int64) (bool, error)
	// 「[Opus 5.5] keepToken sets only the token of the activity id, and only while it is the start on phone named start:」
	// 「[Opus 5.5] it answers whether it was that start. Nothing else of the activity is written.」
	keepToken(ctx context.Context, id, phone, start, token string) (bool, error)
	// 「[Opus 5.5] markSent sets only Sent of the activity id, and only while it is the start named start.」
	markSent(ctx context.Context, id, start string) error
	// 「[Opus 5.5] over sets the activity id ended only while it is the start named start, and, where token is」
	// 「[Opus 5.5] given, only while that is its token still, "" being none kept: it answers whether it was. Where」
	// 「[Opus 5.5] state is given it is what it displays last; where none is, what it displayed stays.」
	over(ctx context.Context, id, start string, token *string, state json.RawMessage) (bool, error)
	// 「[Opus 5.5] keep writes a whole only while it is still the start a.Start, not ended, its token is read, and」
	// 「[Opus 5.5] its sends at priority 10 are as they were at sends: it answers whether it was. What was read」
	// 「[Opus 5.5] before Apple was told is not written over an end, a start made meanwhile, a token the phone gave」
	// 「[Opus 5.5] meanwhile, or a send at 10 kept or given back meanwhile.」
	keep(ctx context.Context, a *activity, read string, sends int64) (bool, error)
	// 「[Opus 5.5] urgent keeps a send at priority 10 at at, only while it is the start named start, not ended, and」
	// 「[Opus 5.5] its sends at 10 are as they were at sends, had of them: it answers whether it was kept.」
	urgent(ctx context.Context, id, start string, had int, sends, at int64) (bool, error)
	// 「[Opus 5.5] unurgent gives back a send at priority 10 at at, wherever it is now, while it is the start named」
	// 「[Opus 5.5] start: what Apple did not take changed nothing. It answers whether one was there to give back.」
	unurgent(ctx context.Context, id, start string, at int64) (bool, error)
	// 「[Opus 5.5] current reads the activity id with every write answered before it.」
	current(ctx context.Context, id string) (*activity, error)
	// 「[Opus 5.5] queue puts the feed ticket in the queue of 1, in place of any there, only while it is the start」
	// 「[Opus 5.5] named start and not ended: it answers whether it was.」
	queue(ctx context.Context, id, start, ticket string) (bool, error)
	// 「[Opus 5.5] unqueue takes the feed ticket out of the queue, where it is still there.」
	unqueue(ctx context.Context, id, ticket string) error
	// 「[Opus 5.5] reserve takes the feed ticket out of the queue and on its way to Apple at now, in one step, only」
	// 「[Opus 5.5] while it is the start named start, not ended, ticket is the one waiting, no other feed is on its」
	// 「[Opus 5.5] way since after stale, and nothing was displayed after latest: the activity as taken, or nil.」
	reserve(ctx context.Context, id, start, ticket string, latest, stale, now int64) (*activity, error)
	// 「[Opus 5.5] unput takes the feed ticket off its way, where it is still on it: Apple did not take it.」
	unput(ctx context.Context, id, ticket string) error
	// 「[Opus 5.5] fed keeps the feed ticket as displayed at at, with state, only while it is the start named」
	// 「[Opus 5.5] start, not ended, and that feed is the one on its way: it answers whether it was.」
	fed(ctx context.Context, id, start, ticket, name string, state json.RawMessage, at int64) (bool, error)
	// 「[Opus 5.5] reserveAsk takes a proposal on its way to Apple at now, as ticket, in one step, only while it is」
	// 「[Opus 5.5] the start named start, not ended, the feed of displayed since the last proposal, no feed queued」
	// 「[Opus 5.5] or on its way since after stale, nothing displayed after latest, and what was asked and answered」
	// 「[Opus 5.5] is still as read: the activity as taken, or nil.」
	reserveAsk(ctx context.Context, id, start, ticket, of string, read *activity, latest, stale, now int64) (*activity, error)
	// 「[Opus 5.5] asked keeps the proposal ticket as asked at at, with state, only while it is the start named」
	// 「[Opus 5.5] start, not ended, and that proposal is the one on its way: it answers whether it was.」
	asked(ctx context.Context, id, start, ticket, proposal string, state json.RawMessage, at int64, followUp bool) (bool, error)
	// 「[Opus 5.5] answer keeps the press chose, whole as action, as the answer to proposal, and the activity closing at」
	// 「[Opus 5.5] closes, only while it is the start named start, not ended, asking proposal with no answer yet.」
	// 「[Opus 5.6] Nor is it kept while an end is on its way since after lapsed: one from before never came back.」
	answer(ctx context.Context, id, start, proposal, chose string, action json.RawMessage, closes, lapsed int64) (bool, error)
	// 「[Opus 5.6] addPress keeps p after the presses before it, only while it is the start named start, not ended, and」
	// 「[Opus 5.6] none of its number or above is kept: it answers whether it was. It is kept until until.」
	addPress(ctx context.Context, id, start string, p press, until int64) (bool, error)
	// 「[Opus 5.5] ending takes the end of start on its way, at at, only while it is not ended and nothing answered it.」
	ending(ctx context.Context, id, start string, at int64) (bool, error)
	// 「[Opus 5.5] unending gives back the end of start that Apple did not take.」
	unending(ctx context.Context, id, start string) error
}

// 「[Opus 5.5] holding is the token an activity is over only while it holds: "" holds while it has none.」
func holding(token string) *string { return &token }

type sender interface {
	send(ctx context.Context, t told) (string, error)
}

type service struct {
	// 「[Fable 5.2] A call of the contract this service is not built to yet answers as Connect's unimplemented.」
	rnsv1connect.UnimplementedActivityServiceHandler
	rules rules
	store store
	apple sender
	now   func() time.Time
	// 「[Opus 5.5] wait waits d, or until ctx is done: a feed waits its turn, and an End a feed on its way.」
	wait func(ctx context.Context, d time.Duration) error
	// 「[Opus 5.5] phones is the secret a phone gives PhoneService. Set, this run is PhoneService and nothing else.」
	phones string
	// 「[Opus 5.5] callers are the did:keys whose signature lets a request in.」
	callers []string
	// 「[Fable 5.2] tells says a press on a message to the caller that put the message there.」
	tells teller
}

// "it is this thing i need to go through about how most of what I have built is with this awful polling cancer built into everything."
// "as if it's the pattern to copy."
// 「[Fable 5.2] Whoever has the news tells it. The press is here first, so the service says it once to the caller of」
// 「[Fable 5.2] the message, which then reads it with Answer. What is told is only that there is a press: what was」
// 「[Fable 5.2] pressed is read from the service by the caller's own signature, so nobody can tell a press that was not made.」
type teller interface {
	tell(ctx context.Context, to, activity, start string) error
}

type tells struct{ client *http.Client }

// 「[Fable 5.2] telling tells over client, and goes nowhere the caller did not name: an address that sends it on is」
// 「[Fable 5.2] answered as it answered, which is no taking of what was told.」
func telling(client *http.Client) tells {
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return tells{client: client}
}

// 「[Fable 5.2] saidAtMost is how much of what a caller answers a telling with is read: what it refuses with is an」
// 「[Fable 5.2] Error, which is small, and a phone's press waits on this with 128 MiB.」
const saidAtMost = 64 << 10

// 「[Fable 5.2] The address a caller is told at holds a word only the caller and the service know. So no error of a」
// 「[Fable 5.2] telling says the address: the phone that pressed is answered with it.」
func (t tells) tell(ctx context.Context, to, activity, start string) error {
	body, err := json.Marshal(map[string]string{"activity": activity, "start": start})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, bytes.NewReader(body))
	if err != nil {
		return errors.New("its address made no request")
	}
	req.Header.Set("content-type", "application/json")
	answer, err := t.client.Do(req)
	if err != nil {
		var at *url.Error
		if errors.As(err, &at) {
			return at.Err
		}
		return err
	}
	defer answer.Body.Close()
	// 「[Fable 5.2] It took what was told by its status: what it says beside a 2xx is not waited for.」
	if answer.StatusCode/100 == 2 {
		return nil
	}
	said, err := io.ReadAll(io.LimitReader(answer.Body, saidAtMost+1))
	switch {
	case err != nil:
		return fmt.Errorf("it answered %d, and what it said was not read: %w", answer.StatusCode, err)
	case len(said) > saidAtMost:
		return fmt.Errorf("it answered %d, and the first %d bytes of what it said are: %s", answer.StatusCode, saidAtMost, said[:saidAtMost])
	}
	return fmt.Errorf("it answered %d: %s", answer.StatusCode, said)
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
	t := told{Token: a.Token, Event: a.Event, Type: a.Type, Attributes: a.Attributes, State: a.State, Title: a.Title, Body: a.Body, Stale: a.Stale, Priority: a.Priority}
	if body, err := t.body(now.Unix()); err != nil {
		return refuse(http.StatusBadRequest, "what Apple is to be told did not marshal: %v", err)
	} else if len(body) > atMost {
		return refuse(http.StatusRequestEntityTooLarge, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)
	}
	kept, err := s.store.get(ctx, id)
	if err != nil {
		return refuse(http.StatusInternalServerError, "the activity was not read: %v", err)
	}
	var sends int64
	if kept != nil {
		sends = kept.Sends
	}
	lasts := time.Duration(s.rules.MaxHours) * time.Hour
	// 「[Opus 5.5] read is the activity's token as it was kept when read: a gone token ends it only while it is that one.」
	read := ""
	reserved := false
	if a.Event == eventStart {
		// 「[Opus 5.5] A start Apple never took, and no phone gave a token for, is not going once untold has」
		// 「[Opus 5.5] passed: whatever cut it off, its name is free again.」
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
		if len(running) >= s.rules.MaxActive {
			return refuse(http.StatusTooManyRequests, "the phone has %d Live Activities going, and %d is the most", len(running), s.rules.MaxActive)
		}
		kept = &activity{ID: id, Caller: caller, Phone: phone, Started: now.Unix(), Start: start, Expires: now.Add(24 * time.Hour).Unix()}
	} else {
		switch {
		case kept == nil:
			return refuse(http.StatusNotFound, "%s was never started here", a.Activity)
		case kept.Ended:
			return refuse(http.StatusConflict, "%s is over", a.Activity)
		case now.Sub(time.Unix(kept.Started, 0)) >= lasts:
			return refuse(http.StatusConflict, "%s is past its %d hours", a.Activity, s.rules.MaxHours)
		}
		read = kept.Token
		if a.Token != "" {
			kept.Token = a.Token
		}
		if kept.Token == "" {
			return refuse(http.StatusConflict, "%s's phone has not said the activity's own token yet", a.Activity)
		}
		t.Token = kept.Token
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
		// 「[Opus 5.5] As End's, an update's send at 10 is kept before Apple is told, in one step with the sends it」
		// 「[Opus 5.5] was read with: the hour's last one is taken by one of them only.」
		if a.Event != eventStart {
			took, err := s.store.urgent(ctx, id, kept.Start, len(kept.Urgent), sends, now.Unix())
			switch {
			case err != nil:
				return refuse(http.StatusInternalServerError, "its send at priority 10 was not kept, and Apple was not told: %v", err)
			case !took:
				return refuse(http.StatusConflict, "%s was ended, started anew, or sent at 10 meanwhile, and Apple was not told", a.Activity)
			}
			sends++
			reserved = true
		}
		kept.Urgent = append(recent, now.Unix())
	}
	if a.Event == eventStart {
		// 「[Opus 5.5] A start is kept before Apple is told: the phone may hand its token for it as soon as the」
		// 「[Opus 5.5] activity is up, and finds its start. It is not written again after, so that token stays.」
		// 「[Fable 5.2] Kept and found free in one step, as the contract's Start keeps one: a start said either way」
		// 「[Fable 5.2] never goes over the other's.」
		kept.State = a.State
		began, err := s.store.begin(ctx, kept, now.Add(-untold).Unix())
		switch {
		case err != nil:
			return refuse(http.StatusInternalServerError, "the start was not kept, and Apple was not told: %v", err)
		case !began:
			return refuse(http.StatusConflict, "%s is started already", a.Activity)
		}
	}
	t.Since = kept.Started
	sent, err := s.apple.send(ctx, t)
	// 「[Opus 5.5] What Apple did not take changed nothing: its send at 10 is given back.」
	back := ""
	if err != nil && reserved {
		switch given, err := s.store.unurgent(ctx, id, kept.Start, now.Unix()); {
		case err != nil:
			back = ", and its send at priority 10 was not given back: " + err.Error()
		case !given:
			back = ", and its send at priority 10 was not found to give back"
		}
	}
	var no *refused
	if errors.As(err, &no) {
		why := err.Error() + back
		if no.Gone || a.Event == eventStart {
			// 「[Opus 5.5] The token Apple refused is t.Token: where one is kept, the activity is over only while that is」
			// 「[Opus 5.5] its token. Where none is kept, the caller's is the only one it has, while the phone gives none.」
			var refusedToken *string
			if a.Event != eventStart {
				refusedToken = holding("")
				if read != "" {
					refusedToken = holding(t.Token)
				}
			}
			if _, err := s.store.over(ctx, id, kept.Start, refusedToken, nil); err != nil {
				why += fmt.Sprintf(", and it was not kept as over: %v", err)
			}
		}
		return answer{Status: http.StatusBadGateway, Why: why, Apple: no}
	}
	if err != nil {
		why := err.Error() + back
		if a.Event == eventStart {
			if _, err := s.store.over(ctx, id, start, nil, nil); err != nil {
				why += fmt.Sprintf(", and it was not kept as over: %v", err)
			}
		}
		return refuse(http.StatusBadGateway, "%s", why)
	}
	if a.Event == eventStart {
		if err := s.store.markSent(ctx, id, start); err != nil {
			return answer{Status: http.StatusInternalServerError, APNsID: sent, Why: fmt.Sprintf("Apple took the start, and it was not marked sent: %v", err)}
		}
		return answer{Status: http.StatusOK, APNsID: sent}
	}
	kept.State = a.State
	kept.Ended = kept.Ended || a.Event == eventEnd
	kept.Sends = sends + 1
	written, err := s.store.keep(ctx, kept, read, sends)
	switch {
	case err != nil:
		return answer{Status: http.StatusInternalServerError, APNsID: sent, Why: fmt.Sprintf("Apple took it, and the activity was not kept: %v", err)}
	case !written:
		return answer{Status: http.StatusConflict, APNsID: sent, Why: fmt.Sprintf("Apple took it, and it was not kept: %s was ended, started anew, given another token by its phone, or sent at 10 by an End while Apple was told", a.Activity)}
	}
	return answer{Status: http.StatusOK, APNsID: sent}
}

// 「[Opus 5.5] endOverdue ends every Live Activity past its hours. An activity whose own token no caller has given yet」
// 「[Opus 5.5] cannot be reached, and is only marked over.」
func (s *service) endOverdue(ctx context.Context) error {
	now := s.now()
	over, err := s.store.overdue(ctx, now.Add(-time.Duration(s.rules.MaxHours)*time.Hour).Unix(), now.Unix())
	if err != nil {
		return err
	}
	var failed []error
	for _, one := range over {
		var gone *string
		if one.Token != "" {
			_, err := s.apple.send(ctx, told{Token: one.Token, Event: eventEnd, State: one.State, Dismissal: now.Unix(), Priority: 10})
			var no *refused
			if err != nil && !(errors.As(err, &no) && no.Gone) {
				failed = append(failed, fmt.Errorf("%s was not ended: %w", one.ID, err))
				continue
			}
			if err != nil {
				gone = holding(one.Token)
			}
		}
		// 「[Opus 5.5] Kept over only while it is the start read: one started anew meanwhile is not this one's to end.」
		if _, err := s.store.over(ctx, one.ID, one.Start, gone, nil); err != nil {
			failed = append(failed, fmt.Errorf("%s was ended and not kept so: %w", one.ID, err))
		}
	}
	return errors.Join(failed...)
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

// 「[Opus 5.5] overID is the id a token is kept under that came for a start not going: the start as the service named it.」
func overID(named string) string { return "over:" + named }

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
	// 「[Opus 5.5] A press, as A2UI's action: said instead of a token.」
	Action json.RawMessage `json:"action"`
	Face   []byte          `json:"-"`
}

// 「[Opus 5.5] A phone's token is kept a year from the last time it said it.」
const phoneKept = 365 * 24 * time.Hour

// 「[Opus 5.5] untold is how long a start waits to be sent: past Apple's 3 seconds and the Lambda's 10.」
const untold = 30 * time.Second

func (s *service) hear(ctx context.Context, h heard) answer {
	if h.Phone == "" || h.Token == "" {
		return refuse(http.StatusBadRequest, "a phone says which it is and its token, and this lacks one")
	}
	now := s.now()
	if h.Activity == "" {
		if len(h.Face) > 0 {
			if _, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), h.Face); err != nil {
				return refuse(http.StatusBadRequest, "a phone's face is a P-256 key, as the 65 bytes of an uncompressed point, and this is none: %v", err)
			}
		}
		if err := s.store.register(ctx, phoneID(h.Phone), h.Token, h.Face, now.Add(phoneKept).Unix()); err != nil {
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
		// "A token that arrives for an activity already over ends it on the phone."
		// 「[Opus 5.5] PhoneService never speaks to Apple: it keeps the token as an activity over, and ActivityService's」
		// 「[Opus 5.5] next scheduled call ends it on the phone.」
		over := &activity{ID: overID(h.Activity), Phone: h.Phone, Start: h.Activity[at+1:], Token: h.Token, State: json.RawMessage(`{"a2ui":[]}`), Expires: now.Add(time.Hour).Unix()}
		if err := s.store.put(ctx, over); err != nil {
			return refuse(http.StatusInternalServerError, "%s is not the start going on %s here, and its token was not kept to end it: %v", h.Activity, h.Phone, err)
		}
	}
	return answer{Status: http.StatusOK}
}
