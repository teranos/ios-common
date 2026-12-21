package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// 「[Opus 5.5] Apple not reached: neither the failure nor the log holds the whole token, only its first 8.」
func TestASendThatDoesNotReachAppleNamesTheTokenByItsFirst8(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := "http://" + closed.Addr().String()
	_ = closed.Close()
	a := &apns{bundleID: "b", at: address, client: &http.Client{}, now: time.Now, signer: key, key: appleKey{KeyID: "k", TeamID: "t"}}
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)
	token := strings.Repeat("abcdef0123456789", 4)
	_, err = a.send(context.Background(), told{Token: token, Event: eventEnd, State: []byte(`{"a2ui":[]}`), Priority: 10})
	if err == nil {
		t.Fatal("a closed address was reached")
	}
	if strings.Contains(err.Error(), token) || strings.Contains(logged.String(), token) {
		t.Fatalf("the whole token was said: %v\n%s", err, logged.String())
	}
	if !strings.Contains(err.Error(), token[:8]) || !strings.Contains(logged.String(), token[:8]) {
		t.Fatalf("the token's first 8 were not said: %v\n%s", err, logged.String())
	}
}
