package main

import (
	"encoding/json"
	"testing"
)

// "but when i pressed once on delay, the thing went smaller, so i had to bring the island back in order to also press 2h"
func TestWhatAlertsSaysWhen(t *testing.T) {
	state := json.RawMessage(`{"a2ui":[{"says":"one"}],"head":["Rose","to Tulip"]}`)
	for _, c := range []struct {
		event, title string
		alerted      bool
	}{
		{eventStart, "Rose wants to speak to Tulip", true},
		{eventUpdate, "Rose says more", true},
		{eventUpdate, "", false},
		{eventEnd, "over", false},
	} {
		body, err := told{Event: c.event, Title: c.title, State: state}.body(1798295794)
		if err != nil {
			t.Fatal(err)
		}
		var said struct {
			APS struct {
				State struct {
					A2UI    []json.RawMessage `json:"a2ui"`
					Head    []string          `json:"head"`
					Alerted *int64            `json:"alerted"`
				} `json:"content-state"`
			} `json:"aps"`
		}
		if err := json.Unmarshal(body, &said); err != nil {
			t.Fatal(err)
		}
		got := said.APS.State
		if len(got.A2UI) != 1 || len(got.Head) != 2 {
			t.Fatalf("%s %q displays %s", c.event, c.title, body)
		}
		if (got.Alerted != nil) != c.alerted || c.alerted && *got.Alerted != 1798295794 {
			t.Fatalf("%s %q says it alerted at %v: %s", c.event, c.title, got.Alerted, body)
		}
	}
}

func TestAnAlertOverNothingIsRefused(t *testing.T) {
	for _, state := range []string{`null`, `[]`, `"one"`} {
		if body, err := (told{Event: eventUpdate, Title: "Rose says more", State: json.RawMessage(state)}).body(1798295794); err == nil {
			t.Fatalf("a state of %s was told to Apple as %s", state, body)
		}
	}
}
