package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAppleIsToldInItsOwnShape(t *testing.T) {
	signer, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(signer)
	p8 := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	var headers http.Header
	var body map[string]map[string]any
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		headers = r.Header.Clone()
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		if r.URL.Path != "/3/device/push-to-start" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("apns-id", "from-apple")
	}))
	defer at.Close()
	sender, err := newAPNs("nl.example.app", at.URL, appleKey{P8: p8, KeyID: "KEY", TeamID: "TEAM"}, func() time.Time { return time.Unix(1_800_000_000, 0) })
	if err != nil {
		t.Fatal(err)
	}
	a := start("garden")
	id, err := sender.send(context.Background(), told{Token: a.Token, Event: a.Event, Type: a.Type, Attributes: a.Attributes, State: a.State, Title: a.Title, Priority: 5})
	if err != nil || id != "from-apple" {
		t.Fatalf("answered %q, %v", id, err)
	}
	for name, want := range map[string]string{"apns-push-type": "liveactivity", "apns-topic": "nl.example.app.push-type.liveactivity", "apns-priority": "5"} {
		if got := headers.Get(name); got != want {
			t.Errorf("%s is %q, not %q", name, got, want)
		}
	}
	if !strings.HasPrefix(headers.Get("authorization"), "bearer ") {
		t.Errorf("authorization is %q", headers.Get("authorization"))
	}
	if aps := body["aps"]; aps["event"] != "start" || aps["attributes-type"] != "Usage" || aps["input-push-token"] != 1.0 {
		t.Errorf("Apple was told %v", body)
	}
}

func TestAnAnswerAppleRefusesIsItsOwn(t *testing.T) {
	signer, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(signer)
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusGone)
		_, _ = w.Write([]byte(`{"reason":"Unregistered"}`))
	}))
	defer at.Close()
	sender, _ := newAPNs("nl.example.app", at.URL, appleKey{P8: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), KeyID: "KEY", TeamID: "TEAM"}, time.Now)
	_, err := sender.send(context.Background(), told{Token: "t", Event: eventUpdate, State: json.RawMessage(`{}`), Priority: 5})
	no, ok := err.(*refused)
	if !ok || !no.Gone || no.Reason != "Unregistered" {
		t.Fatalf("answered %v", err)
	}
}
