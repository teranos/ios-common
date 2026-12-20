package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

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
