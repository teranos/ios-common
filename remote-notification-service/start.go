package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Fable 5.2] What the island is started as: the type and attributes island/shared/WaitsAttributes.swift decodes.」
const (
	attributesType = "WaitsAttributes"
	attributesKind = "activity"
)

type callerKey struct{}

// "oh, right, name of agent does go in 1B"
// 「[Fable 5.2] displayed is what the island is told to display: the a2ui, and the activity's name in its slot」
// 「[Fable 5.2] (island/shared/WaitsAttributes.swift, head).」
func displayed(name string, a2ui []*structpb.Struct) ([]byte, error) {
	return headed([]string{name}, a2ui)
}

func headed(head []string, a2ui []*structpb.Struct) ([]byte, error) {
	messages := make([]map[string]any, 0, len(a2ui))
	for _, message := range a2ui {
		messages = append(messages, message.AsMap())
	}
	return json.Marshal(map[string]any{"a2ui": messages, "head": head})
}

// "when a start happens, perhaps you can give it one single word, less than 8 characters,"
// "and the island shows it when its in the smallest state."
func oneWord(word string) *why {
	switch {
	case word == "":
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a start is given one word, less than 8 characters, which the island shows in its smallest form")
	case strings.IndexFunc(word, unicode.IsSpace) >= 0:
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID, "a start is given one single word, and %q is more", word)
	case utf8.RuneCountInString(word) >= 8:
		return because(connect.CodeInvalidArgument, rnsv1.Reason_REASON_MAX8CHAR, "a start is given a word of less than 8 characters, and %q is longer", word)
	}
	return nil
}

func (s *service) Start(ctx context.Context, said *rnsv1.StartRequest) (*rnsv1.StartResponse, error) {
	const surface = rnsv1connect.ActivityServiceStartProcedure
	caller, _ := ctx.Value(callerKey{}).(string)
	name, phone, word := said.GetActivity(), said.GetPhone(), said.GetWord()
	title := name + " was not started"
	now := s.now()
	switch {
	case caller == "":
		return nil, refusal(connect.CodeUnauthenticated, origin.Make(not(surface, title, rnsv1.Reason_REASON_UNKNOWN, "a caller is known by its signature, and this call came with none checked")))
	case name == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "an activity was not started", rnsv1.Reason_REASON_INVALID, "an activity is named by the caller, and this names none")))
	case phone == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "a Live Activity starts on a phone, and this names none")))
	case said.GetTitle() == "":
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "a start alerts the person, and this has no title to alert with")))
	case len(said.GetA2Ui()) == 0:
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "a start displays something, and this has no a2ui")))
	case said.GetEnds() != nil && !said.GetEnds().AsTime().After(now):
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "it ends at %s, and that is not after now", said.GetEnds().AsTime().UTC().Format(time.RFC3339))))
	}
	if no := oneWord(word); no != nil {
		return nil, refusal(no.code, origin.Make(not(surface, title, no.reason, "%s", no.why)))
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the start was not named: %v", err)))
	}
	id, start := caller+"/"+name, hex.EncodeToString(nonce[:])
	state, err := displayed(name, said.GetA2Ui())
	if err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "its a2ui did not marshal: %v", err)))
	}
	attributes, err := json.Marshal(map[string]string{"waits": "activity/" + name, "kind": attributesKind, "title": "", "word": word, "activity": id + "#" + start})
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "its attributes did not marshal: %v", err)))
	}
	t := told{Event: eventStart, Type: attributesType, Attributes: attributes, State: state, Title: said.GetTitle(), Body: said.GetBody(), Priority: 10}
	if body, err := t.body(now.Unix()); err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "what Apple is to be told did not marshal: %v", err)))
	} else if len(body) > atMost {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "what Apple is to be told is %d bytes, and it takes %d at most", len(body), atMost)))
	}
	registered, err := s.store.get(ctx, phoneID(phone))
	switch {
	case err != nil:
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the phone's token was not read: %v", err)))
	case registered == nil || registered.Token == "":
		return nil, refusal(connect.CodeFailedPrecondition, origin.Make(not(surface, title, rnsv1.Reason_REASON_NO_PHONE, "%s has given no token here", phone)))
	}
	t.Token = registered.Token
	lasts := time.Duration(s.rules.MaxHours) * time.Hour
	going, err := s.store.active(ctx, phone, now.Add(-lasts).Unix(), now.Add(-untold).Unix())
	if err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the phone's activities were not counted: %v", err)))
	}
	if len(going) >= s.rules.MaxActive {
		return nil, refusal(connect.CodeResourceExhausted, origin.Make(not(surface, title, rnsv1.Reason_REASON_TOO_MANY, "the phone has %d Live Activities going, and %d is the most", len(going), s.rules.MaxActive)))
	}
	// 「[Opus 5.5] A start is kept before Apple is told: the phone may hand its token for it as soon as the」
	// 「[Opus 5.5] activity is up, and finds its start. It is not written again after, so that token stays.」
	starting := &activity{ID: id, Caller: caller, Phone: phone, Started: now.Unix(), Start: start, State: state, Urgent: []int64{now.Unix()}, Expires: now.Add(24 * time.Hour).Unix()}
	if said.GetEnds() != nil {
		starting.Ends = said.GetEnds().AsTime().Unix()
	}
	// 「[Opus 5.5] A start Apple never took, and no phone gave a token for, is not going once untold has」
	// 「[Opus 5.5] passed: whatever cut it off, its name is free again.」
	// 「[Fable 5.2] Kept and found free in one step, so two starts of one name never both go.」
	began, err := s.store.begin(ctx, starting, now.Add(-untold).Unix())
	switch {
	case err != nil:
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "the start was not kept, and Apple was not told: %v", err)))
	case !began:
		return nil, refusal(connect.CodeAlreadyExists, origin.Make(not(surface, title, rnsv1.Reason_REASON_NAME_TAKEN, "%s is started already", name)))
	}
	t.Since = starting.Started
	if _, err := s.apple.send(ctx, t); err != nil {
		// 「[Fable 5.2] Apple did not take it, so nothing is going: the name is given back, and where it could not be,」
		// 「[Fable 5.2] the refusal says that too.」
		// 「[Opus 5.5] Only while it is this start: one made under the name meanwhile is not given back.」
		given := ""
		if _, err := s.store.over(ctx, id, start, nil, nil); err != nil {
			given = ", and its name was not given back, so it stays taken a while: " + err.Error()
		}
		var no *refused
		if errors.As(err, &no) {
			return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_APPLE_REFUSED, "%v%s", err, given)))
		}
		return nil, refusal(connect.CodeUnavailable, origin.Make(not(surface, title, rnsv1.Reason_REASON_AGAIN, "%v%s", err, given)))
	}
	if err := s.store.markSent(ctx, id, start); err != nil {
		return nil, refusal(connect.CodeInternal, origin.Make(not(surface, name+" was started, and not kept so", rnsv1.Reason_REASON_FAILED, "Apple took the start, and it was not marked sent: %v", err)))
	}
	return &rnsv1.StartResponse{Start: id + "#" + start, At: timestamppb.New(now)}, nil
}
