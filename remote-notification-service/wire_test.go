package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
)

// "so an approval is its own thing, and should be an rns thing, and should require face id"
// 「[Opus 5.6] The island reads why a press was refused from the answer's body, by the contract's own name for it」
// 「[Opus 5.6] (island/app/ServiceTokens.swift, heard): so each name is in the body as it goes over the wire.」
func TestTheIslandReadsWhyAPressWasRefused(t *testing.T) {
	const yes, no = rnsv1.Approval_APPROVAL_APPROVED, rnsv1.Approval_APPROVAL_DENIED
	press := func(one *approving, start string, answer rnsv1.Approval, signature []byte) (int, string) {
		t.Helper()
		body, err := json.Marshal(map[string]any{"phone": "phone", "start": start, "answer": answer.String(), "signature": signature})
		if err != nil {
			t.Fatal(err)
		}
		answered, err := one.s.phoneService()(context.Background(), events.LambdaFunctionURLRequest{
			RawPath:        "/rns.v1.PhoneService/Press",
			Headers:        map[string]string{"authorization": "Bearer " + PhoneSecret(one.s.phones, "phone"), "content-type": "application/json"},
			Body:           string(body),
			RequestContext: events.LambdaFunctionURLRequestContext{HTTP: events.LambdaFunctionURLRequestContextHTTPDescription{Method: http.MethodPost}},
		})
		if err != nil {
			t.Fatal(err)
		}
		said := answered.(events.LambdaFunctionURLResponse)
		whole, err := base64.StdEncoding.DecodeString(said.Body)
		if err != nil {
			t.Fatal(err)
		}
		return said.StatusCode, string(whole)
	}
	for why, refused := range map[rnsv1.Reason]func(one *approving) (int, string){
		rnsv1.Reason_REASON_NO_FACE: func(one *approving) (int, string) {
			return press(one, one.start(), yes, nil)
		},
		rnsv1.Reason_REASON_ANSWERED_ALREADY: func(one *approving) (int, string) {
			if status, said := press(one, one.start(), no, nil); status != http.StatusOK {
				t.Fatalf("a deny was answered %d %s", status, said)
			}
			return press(one, one.start(), yes, signedByFace(t, one.face, one.start()))
		},
		rnsv1.Reason_REASON_PAST_ITS_TIME: func(one *approving) (int, string) {
			one.clock.t = one.clock.t.Add(6 * time.Hour)
			return press(one, one.start(), no, nil)
		},
		rnsv1.Reason_REASON_NOT_GOING: func(one *approving) (int, string) {
			return press(one, one.start()+"0", no, nil)
		},
	} {
		t.Run(why.String(), func(t *testing.T) {
			one, pressed := approvingAt(t), false
			one.looked = func() {
				one.looked, pressed = nil, true
				if status, said := refused(one); status < 400 || status >= 500 || !strings.Contains(said, why.String()) {
					t.Errorf("it was answered %d %s", status, said)
				}
			}
			if _, err := one.ask(); err != nil {
				t.Logf("asked: %v", err)
			}
			if !pressed {
				t.Error("nothing was pressed")
			}
		})
	}
}
