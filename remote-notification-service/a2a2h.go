package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// "Agent to agent messages get their own contract in remote notification service."
// "Agent to agent messages use the same infrastructure for their live activity."

type a2a2hCalls struct {
	rnsv1connect.UnimplementedA2A2HServiceHandler
	s *service
}

// 「[Opus 5.6] Kept apart from ActivityService's: one agent may have one of each going under its name.」
const a2a2hKept = "a2a2h:"

func a2a2hID(caller, name string) string { return a2a2hKept + caller + "/" + name }

// 「[Opus 5.6] What is kept of a message, its presses with it, is kept a day.」
const messageKept = 24 * time.Hour

func pressesSince(presses []press, number int64) []press {
	return slices.DeleteFunc(slices.Clone(presses), func(p press) bool { return p.Number <= number })
}

func isGoing(a *activity, now time.Time) bool {
	return a != nil && !a.Ended && (a.Sent || a.Started > now.Add(-untold).Unix())
}

func (c a2a2hCalls) Start(ctx context.Context, said *rnsv1.A2A2HServiceStartRequest) (*rnsv1.A2A2HServiceStartResponse, error) {
	const surface = rnsv1connect.A2A2HServiceStartProcedure
	s := c.s
	caller, _ := ctx.Value(callerKey{}).(string)
	name, to, phone, word := said.GetActivity(), said.GetTo(), said.GetPhone(), said.GetWord()
	title := name + " to " + to + " was not started"
	refuses := func(no *why) error {
		return refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	invalid := func(why string) error {
		return refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "%s", why))
	}
	switch {
	case caller == "":
		return nil, refuses(because(connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked"))
	case name == "":
		return nil, invalid("an activity is named for the agent that wants to speak, and this names none")
	case to == "":
		return nil, invalid("an agent wants to speak to another, and this names none")
	case phone == "":
		return nil, invalid("a Live Activity starts on a phone, and this names none")
	case said.GetTitle() == "":
		return nil, invalid("a start alerts the person, and this has no title to alert with")
	case len(said.GetA2Ui()) == 0:
		return nil, invalid("a start displays something, and this has no a2ui")
	}
	if tell := said.GetTell(); tell != "" {
		if at, err := url.Parse(tell); err != nil || at.Scheme != "https" || at.Host == "" {
			return nil, invalid("a caller is told of a press at an https address, and " + tell + " is none")
		}
	}
	if word != "" {
		if no := oneWord(word); no != nil {
			return nil, refuses(no)
		}
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the start was not named: %v", err))
	}
	id, start := a2a2hID(caller, name), hex.EncodeToString(nonce[:])
	state, err := headed([]string{name, "to " + to}, said.GetA2Ui())
	if err != nil {
		return nil, invalid("its a2ui did not marshal: " + err.Error())
	}
	held := map[string]string{"waits": "a2a2h/" + name, "kind": attributesKind, "title": "", "activity": id + "#" + start}
	// "and we dont need to display a2a"
	// 「[Opus 5.6] The lock screen draws a word in the place of who is spoken to, so it is sent only where one is given.」
	if word != "" {
		held["word"] = word
	}
	attributes, err := json.Marshal(held)
	if err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "its attributes did not marshal: %v", err))
	}
	t := told{Event: eventStart, Type: attributesType, Attributes: attributes, State: state, Title: said.GetTitle(), Body: said.GetBody(), Priority: 10}
	if body, err := t.body(s.now().Unix()); err != nil {
		return nil, invalid("what Apple is to be told did not marshal: " + err.Error())
	} else if len(body) > atMost {
		return nil, refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost))
	}
	registered, err := s.store.get(ctx, phoneID(phone))
	switch {
	case err != nil:
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the phone's token was not read: %v", err))
	case registered == nil || registered.Token == "":
		return nil, refuses(because(connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_PHONE, "%s has given no token here", phone))
	}
	t.Token = registered.Token
	before, no := s.settled(ctx, id)
	if no != nil {
		return nil, refuses(no)
	}
	now := s.now()
	since := now.Add(-time.Duration(s.rules.MaxHours) * time.Hour).Unix()
	going, err := s.store.active(ctx, phone, since, now.Add(-untold).Unix())
	if err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the phone's activities were not counted: %v", err))
	}
	others := slices.DeleteFunc(going, func(a *activity) bool { return a.ID == id })
	makeRoom, room := oldestMessages(others, caller, len(others)-s.rules.MaxActive+1)
	if !room {
		return nil, refuses(because(connect.CodeResourceExhausted, rnsv1.Reason_REASON_TOO_MANY, "the phone has %d other Live Activities going, and %d is the most", len(others), s.rules.MaxActive))
	}
	// 「[Opus 5.6] Everything that can refuse this start has been asked, so what is on the phone is not ended for nothing.」
	ended := ""
	if isGoing(before, now) {
		if no := s.replaced(ctx, id, before); no != nil {
			return nil, refuses(no)
		}
		ended = ", and the one of " + name + " that was going is ended"
	}
	for _, a := range makeRoom {
		if no := s.replaced(ctx, a.ID, a); no != nil {
			return nil, refuses(because(no.code, no.reason, "%s%s", no.why, ended))
		}
		ended += ", and " + a.ID + " is ended to make room"
	}
	// 「[Opus 5.6] Read once the one before is over, when no press is taken on it any more.」
	was, err := s.store.current(ctx, id)
	if err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "what was pressed before was not read, and Apple was not told: %v%s", err, ended))
	}
	now = s.now()
	starting := &activity{ID: id, Caller: caller, Phone: phone, Started: now.Unix(), Start: start, State: state, Urgent: []int64{now.Unix()}, Expires: now.Add(messageKept).Unix(), Tell: said.GetTell()}
	if was != nil {
		starting.Presses, starting.Pressed = pressesSince(was.Presses, now.Add(-messageKept).UnixMilli()), was.Pressed
	}
	began, err := s.store.begin(ctx, starting, now.Add(-untold).Unix())
	switch {
	case err != nil:
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the start was not kept, and Apple was not told: %v%s", err, ended))
	case !began:
		return nil, refuses(because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "another start of %s came meanwhile%s", name, ended))
	}
	t.Since = starting.Started
	if _, err := s.apple.send(ctx, t); err != nil {
		var no *refused
		if errors.As(err, &no) {
			if _, err := s.store.over(context.WithoutCancel(ctx), id, start, nil, nil); err != nil {
				ended += ", and this start was not kept as over: " + err.Error()
			}
			return nil, refuses(because(connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", err, ended))
		}
		up, unread := s.upAnyway(context.WithoutCancel(ctx), id, start)
		if unread != nil {
			ended += ", and whether the phone has it was not learned: " + unread.Error()
		}
		if !up {
			return nil, refuses(because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%v%s", err, ended))
		}
	}
	if err := s.store.markSent(context.WithoutCancel(ctx), id, start); err != nil {
		title = name + " to " + to + " was started, and not kept so"
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "Apple took the start, and it was not marked sent: %v", err))
	}
	if no := s.onThePhone(ctx, name, id, start); no != nil {
		title = name + " to " + to + " was started, and is not known to be on the phone"
		return nil, refuses(because(no.code, no.reason, "%s%s", no.why, ended))
	}
	return &rnsv1.A2A2HServiceStartResponse{Start: id + "#" + start, At: timestamppb.New(now)}, nil
}

// 「[Opus 5.6] The phone said it has a start 1 to 4 seconds after Apple took it (25 December 2026).」
const phoneSaysWithin = 10 * time.Second

func (s *service) onThePhone(ctx context.Context, name, id, start string) *why {
	until := s.now().Add(phoneSaysWithin)
	outOfTime := func(err error) *why {
		return because(connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT, "Apple took the start, and the phone had not said it has it when the call's time ran out: %v", err)
	}
	for {
		a, err := s.store.current(ctx, id)
		switch {
		case err != nil && ctx.Err() != nil:
			return outOfTime(err)
		case err != nil:
			return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "Apple took the start, and whether the phone has it was not read: %v", err)
		case a == nil || a.Start != start:
			return because(connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW, "%s was started anew before the phone said it has this start", name)
		case a.Ended:
			return because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "Apple took the start, and %s was ended before the phone was seen to have it", name)
		case a.Token != "":
			return nil
		case !s.now().Before(until):
			return because(connect.CodeUnavailable, rnsv1.Reason_REASON_PHONE_SILENT, "Apple took the start, and in %s the phone has not said it has it", phoneSaysWithin)
		}
		if err := s.wait(ctx, looks); err != nil {
			return outOfTime(err)
		}
	}
}

// "a user can have at most 3 live activities active at a time."
// 「[Opus 5.6] A swipe is not heard here, so what counts as going may be off the phone already: a message is not refused」
// 「[Opus 5.6] for that. The caller's oldest messages make room for it. Only messages do, and only the caller's own.」
func oldestMessages(going []*activity, caller string, many int) ([]*activity, bool) {
	if many <= 0 {
		return nil, true
	}
	messages := slices.DeleteFunc(slices.Clone(going), func(a *activity) bool {
		return a.Caller != caller || !strings.HasPrefix(a.ID, a2a2hKept)
	})
	if len(messages) < many {
		return nil, false
	}
	slices.SortFunc(messages, func(a, b *activity) int { return cmp.Compare(a.Started, b.Started) })
	return messages[:many], true
}

// 「[Opus 5.6] upAnyway is whether the phone said this start's token though Apple's answer was lost. Where it did」
// 「[Opus 5.6] not, the start is kept as over, and a token said later ends it on the phone.」
func (s *service) upAnyway(ctx context.Context, id, start string) (bool, error) {
	over, err := s.store.over(ctx, id, start, holding(""), nil)
	if err != nil || over {
		return false, err
	}
	a, err := s.store.current(ctx, id)
	return err == nil && a != nil && a.Start == start && !a.Ended, err
}

// 「[Opus 5.6] replaced ends the one going before another starts in its place. One the phone swiped off is off」
// 「[Opus 5.6] already. One whose token the phone has not said yet is kept as over, and is ended when it says it.」
func (s *service) replaced(ctx context.Context, id string, a *activity) *why {
	if a.Token == "" {
		was, err := s.store.over(ctx, id, a.Start, holding(""), nil)
		switch {
		case err != nil:
			return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the one going was not kept as over: %v", err)
		case !was:
			return because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "the phone said the token of the one going meanwhile")
		}
		return nil
	}
	if _, gone, no := s.offThePhone(ctx, id, a); no != nil && !gone {
		return no
	}
	return nil
}

// 「[Opus 5.6] offThePhone ends a on the phone and keeps it so: when Apple took it. gone is that Apple says the」
// 「[Opus 5.6] activity is on no phone any more, and it is kept so.」
func (s *service) offThePhone(ctx context.Context, id string, a *activity) (took time.Time, gone bool, no *why) {
	now := s.now()
	priority, err := s.priority(ctx, id, a, now)
	if err != nil {
		return took, false, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "its send at priority 10 was not kept, and Apple was not told: %v", err)
	}
	if _, err := s.apple.send(ctx, told{Token: a.Token, Event: eventEnd, State: a.State, Dismissal: now.Unix(), Priority: priority}); err != nil {
		back := ""
		if priority == 10 {
			back = s.giveBack(context.WithoutCancel(ctx), id, a.Start, now)
		}
		var said *refused
		if !errors.As(err, &said) {
			return took, false, because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%v%s", err, back)
		}
		if said.Gone {
			was, err := s.store.over(context.WithoutCancel(ctx), id, a.Start, holding(a.Token), nil)
			if err != nil {
				back += ", and it was not kept as over: " + err.Error()
			}
			gone = was
		}
		return took, gone, because(connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", said, back)
	}
	took = s.now()
	was, err := s.store.over(context.WithoutCancel(ctx), id, a.Start, nil, nil)
	switch {
	case err != nil:
		return took, false, because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "Apple took the end, and it was not kept: %v", err)
	case !was:
		return took, false, because(connect.CodeNotFound, rnsv1.Reason_REASON_STARTED_ANEW, "Apple took the end of the start before, and it was started anew since")
	}
	return took, false, nil
}

// 「[Opus 5.6] Apple is told the time of a feed in whole seconds: two of the same second are not in order.」
const betweenFeeds = time.Second

func stands(name string, a *activity, now time.Time) *why {
	switch {
	case a != nil && a.Ended:
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended", name)
	case !isGoing(a, now):
		return because(connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED, "%s was never started here", name)
	case a.Token == "":
		return because(connect.CodeUnavailable, rnsv1.Reason_REASON_AGAIN, "%s's phone has not said the activity's own token yet", name)
	}
	return nil
}

func (c a2a2hCalls) Feed(ctx context.Context, said *rnsv1.A2A2HServiceFeedRequest) (*rnsv1.A2A2HServiceFeedResponse, error) {
	const surface = rnsv1connect.A2A2HServiceFeedProcedure
	s := c.s
	caller, _ := ctx.Value(callerKey{}).(string)
	name := said.GetActivity()
	title := name + " was not fed"
	refuses := func(no *why) error {
		return refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	invalid := func(why string) error {
		return refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "%s", why))
	}
	switch {
	case caller == "":
		return nil, refuses(because(connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked"))
	case name == "":
		return nil, invalid("an activity is named for the agent that wants to speak, and this names none")
	case len(said.GetA2Ui()) == 0:
		return nil, invalid("a feed says what it displays, and this has no a2ui")
	case said.GetTitle() == "" && said.GetBody() != "":
		return nil, invalid("a feed alerts with a title, and this has a body alone")
	}
	id := a2a2hID(caller, name)
	kept, err := s.store.current(ctx, id)
	if err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err))
	}
	if no := stands(name, kept, s.now()); no != nil && !tokenSoon(no, kept) {
		return nil, refuses(no)
	}
	// 「[Opus 5.6] Who wants to speak to whom stays as the start said it.」
	var before struct {
		Head []string `json:"head"`
	}
	if err := json.Unmarshal(kept.State, &before); err != nil {
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "what it displays was not read: %v", err))
	}
	state, err := headed(before.Head, said.GetA2Ui())
	if err != nil {
		return nil, invalid("its a2ui did not marshal: " + err.Error())
	}
	t := told{Event: eventUpdate, State: state, Title: said.GetTitle(), Body: said.GetBody(), Priority: 10}
	if body, err := t.body(s.now().Unix()); err != nil {
		return nil, invalid("what Apple is to be told did not marshal: " + err.Error())
	} else if len(body) > atMost {
		return nil, refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost))
	}
	took, displayed, no := s.feeds(ctx, name, id, kept.Start, "", t, betweenFeeds, func(a *activity, now time.Time) *why { return stands(name, a, now) })
	if no != nil {
		if displayed {
			title = name + " was fed, and not kept so"
		}
		return nil, refuses(no)
	}
	return &rnsv1.A2A2HServiceFeedResponse{At: timestamppb.New(took)}, nil
}

func (s *service) pressOnMessage(ctx context.Context, phone, id, start, option string, action json.RawMessage) *why {
	switch {
	case option == "":
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a press says the option pressed, and this says none")
	}
	if err := new(structpb.Struct).UnmarshalJSON(action); err != nil {
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a press is A2UI's action, and its caller could not read this: %v", err)
	}
	for range 3 {
		a, err := s.store.current(ctx, id)
		switch {
		case err != nil:
			return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err)
		case a == nil || a.Phone != phone || a.Start != start:
			return because(connect.CodeNotFound, rnsv1.Reason_REASON_NOT_GOING, "%s#%s is not the start going on %s here", id, start, phone)
		case a.Ended:
			return because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s#%s was ended; the press came after, and is not taken", id, start)
		}
		now := s.now()
		took, err := s.store.addPress(ctx, id, start, press{Number: max(now.UnixMilli(), a.Pressed+1), Option: option, Action: action}, now.Add(messageKept).Unix())
		if err != nil {
			return because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the press was not kept: %v", err)
		}
		if took {
			return s.toldOf(ctx, a, id, start)
		}
	}
	return because(connect.CodeAborted, rnsv1.Reason_REASON_AGAIN, "%s#%s changed each of the 3 times it was pressed; the press is not taken", id, start)
}

// 「[Fable 5.2] The press is kept before its caller is told. Not told, the phone is answered why: the person pressed,」
// 「[Fable 5.2] and it is theirs to know that nothing came of it. A press again is told again.」
func (s *service) toldOf(ctx context.Context, a *activity, id, start string) *why {
	if a.Tell == "" {
		return nil
	}
	name := strings.TrimPrefix(id, a2a2hKept+a.Caller+"/")
	if err := s.tells.tell(ctx, a.Tell, name, id+"#"+start); err != nil {
		at := "its caller"
		if to, unread := url.Parse(a.Tell); unread == nil && to.Host != "" {
			at = to.Host
		}
		return because(connect.CodeUnavailable, rnsv1.Reason_REASON_FAILED, "the press on %s is kept, and %s was not told of it: %v", name, at, err)
	}
	return nil
}

func (c a2a2hCalls) Answer(ctx context.Context, said *rnsv1.A2A2HServiceAnswerRequest) (*rnsv1.A2A2HServiceAnswerResponse, error) {
	const surface = rnsv1connect.A2A2HServiceAnswerProcedure
	s := c.s
	caller, _ := ctx.Value(callerKey{}).(string)
	name := said.GetActivity()
	refuses := func(no *why) error {
		return refusal(no.code, origin.Make(not(surface, "what was pressed on "+name+" was not read", no.reason, "%s", no.why)))
	}
	switch {
	case caller == "":
		return nil, refuses(because(connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked"))
	case name == "":
		return nil, refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "an activity is named for the agent that wants to speak, and this names none"))
	}
	id := a2a2hID(caller, name)
	a, err := s.store.current(ctx, id)
	switch {
	case err != nil:
		return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "the activity was not read: %v", err))
	case a == nil:
		return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_NEVER_STARTED, "%s was never started here", name))
	}
	presses := pressesSince(a.Presses, said.GetAfter())
	if a.Ended && len(presses) == 0 {
		return nil, refuses(because(connect.CodeNotFound, rnsv1.Reason_REASON_ENDED, "%s was ended, and every press on it is read", name))
	}
	read := &rnsv1.A2A2HServiceAnswerResponse{Start: id + "#" + a.Start}
	for _, p := range presses {
		action := &structpb.Struct{}
		if err := action.UnmarshalJSON(p.Action); err != nil {
			return nil, refuses(because(connect.CodeInternal, rnsv1.Reason_REASON_FAILED, "press %d did not read as a Struct: %v", p.Number, err))
		}
		read.Presses = append(read.Presses, &rnsv1.Pressed{Number: p.Number, Option: p.Option, Action: action, At: timestamppb.New(time.UnixMilli(p.Number))})
	}
	return read, nil
}

func (c a2a2hCalls) End(ctx context.Context, said *rnsv1.A2A2HServiceEndRequest) (*rnsv1.A2A2HServiceEndResponse, error) {
	const surface = rnsv1connect.A2A2HServiceEndProcedure
	s := c.s
	caller, _ := ctx.Value(callerKey{}).(string)
	name := said.GetActivity()
	refuses := func(no *why) error {
		return refusal(no.code, origin.Make(not(surface, name+" was not ended", no.reason, "%s", no.why)))
	}
	switch {
	case caller == "":
		return nil, refuses(because(connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked"))
	case name == "":
		return nil, refuses(because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "an activity is named for the agent that wants to speak, and this names none"))
	}
	id := a2a2hID(caller, name)
	a, no := s.settled(ctx, id)
	switch {
	case no != nil:
		return nil, refuses(no)
	case stands(name, a, s.now()) != nil:
		return nil, refuses(stands(name, a, s.now()))
	}
	took, _, no := s.offThePhone(ctx, id, a)
	if no != nil {
		return nil, refuses(no)
	}
	return &rnsv1.A2A2HServiceEndResponse{At: timestamppb.New(took)}, nil
}
