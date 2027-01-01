package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-lambda-go/lambdaurl"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
)

// 「[Opus 5.5] A call is either a caller's, through the function URL, or the schedule's, once a minute, to end what is past」
// 「[Opus 5.5] its hours. A feed waits its turn, and an End a feed on its way; nothing else here waits.」
func (s *service) invoked() func(context.Context, json.RawMessage) (any, error) {
	serve := lambdaurl.Wrap(s.calls())
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		return s.one(ctx, raw, serve)
	}
}

func (s *service) one(ctx context.Context, raw json.RawMessage, serve func(context.Context, *events.LambdaFunctionURLRequest) (*events.LambdaFunctionURLStreamingResponse, error)) (any, error) {
	var in struct {
		RequestContext json.RawMessage `json:"requestContext"`
		End            string          `json:"end"`
	}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, failed(origin.Make(not("invoked", "what invoked the service was not done", rnsv1.Reason_REASON_FAILED, "what invoked this is no JSON object: %v", err)))
	}
	if in.RequestContext == nil {
		if in.End != "overdue" {
			return nil, failed(origin.Make(not("invoked", "what invoked the service was not done", rnsv1.Reason_REASON_FAILED, "a call is a caller's or the schedule's, and this is neither")))
		}
		if err := s.endOverdue(ctx); err != nil {
			return nil, failed(origin.Make(not("schedule", "what is past its time was not all ended", rnsv1.Reason_REASON_FAILED, "%v", err)))
		}
		return nil, nil
	}
	var request events.LambdaFunctionURLRequest
	if err := json.Unmarshal(raw, &request); err != nil {
		return nil, failed(origin.Make(not("invoked", "what invoked the service was not done", rnsv1.Reason_REASON_FAILED, "the function URL's request did not read: %v", err)))
	}
	return serve(answering(ctx), &request)
}

// 「[Fable 5.2] tellWithin is how long the caller of a message has to take that it was pressed: the phone waits for it.」
const tellWithin = 3 * time.Second

// 「[Opus 5.5] answerAfter is how long a call keeps once its own time runs out: to write its refusal to CloudWatch and」
// 「[Opus 5.5] answer it, before the Lambda's timeout ends the call with neither.」
const answerAfter = 2 * time.Second

// 「[Opus 5.5] answering is ctx with its time run out answerAfter before the Lambda's. The answer is streamed after」
// 「[Opus 5.5] the handler returns, so the time is let go only when the Lambda's ends.」
func answering(ctx context.Context) context.Context {
	deadline, bounded := ctx.Deadline()
	if !bounded {
		return ctx
	}
	answered, cancel := context.WithDeadline(ctx, deadline.Add(-answerAfter))
	context.AfterFunc(ctx, cancel)
	return answered
}

// 「[Fable 5.2] calls is what a caller reaches: the contract's calls as Connect serves them, each let in by its」
// 「[Fable 5.2] signature, and beside them what callers said before the contract, until every call is built to it.」
func (s *service) calls() http.Handler {
	server := connect.NewServer()
	rnsv1connect.RegisterActivityServiceHandler(server, s)
	rnsv1connect.RegisterA2A2HServiceHandler(server, a2a2hCalls{s: s})
	rnsv1connect.RegisterApprovalServiceHandler(server, approvalCalls{s: s})
	contract := http.NewServeMux()
	connecthttp.Mount(contract, server)
	mux := http.NewServeMux()
	mux.Handle("/"+rnsv1connect.ActivityServiceName+"/", s.signed(contract))
	mux.Handle("/"+rnsv1connect.A2A2HServiceName+"/", s.signed(contract))
	mux.Handle("/"+rnsv1connect.ApprovalServiceName+"/", s.signed(contract))
	mux.HandleFunc("/", s.before)
	return mux
}

// 「[Fable 5.2] signed lets a call in by the signature dq put on it, and refuses any other as the contract says.」
func (s *service) signed(next http.Handler) http.Handler {
	refuses := connecthttp.NewErrorWriter()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		caller, unknown := s.signer(r.Context(), r.Header.Get("Authorization"), "https://"+r.Host)
		if unknown != nil {
			refused := refusal(connect.CodeUnauthenticated, origin.Make(not(r.URL.Path, "the call was not let in", rnsv1.Reason_REASON_UNKNOWN, "%v", unknown)))
			if err := refuses.Write(w, r, refused); err != nil {
				log.Printf("the refusal of %s was not written: %v", r.URL.Path, err)
			}
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, caller)))
	})
}

// 「[Fable 5.2] before answers what a caller says the way it was said before the contract.」
func (s *service) before(w http.ResponseWriter, r *http.Request) {
	said := answer{Status: http.StatusBadRequest}
	var a asked
	body, err := io.ReadAll(r.Body)
	caller, unknown := s.signer(r.Context(), r.Header.Get("Authorization"), "https://"+r.Host)
	switch {
	case unknown != nil:
		said = refuse(http.StatusForbidden, "%v", unknown)
	case err != nil:
		said = refuse(http.StatusBadRequest, "the body was not read: %v", err)
	case json.Unmarshal(body, &a) != nil:
		said = refuse(http.StatusBadRequest, "the body is no JSON object of what Apple is to be told")
	default:
		said = s.ask(r.Context(), caller, a)
	}
	if said.Status != http.StatusOK {
		log.Printf("refused %s %s %s: %d %s", caller, a.Activity, a.Event, said.Status, said.Why)
	}
	told, _ := json.Marshal(said)
	w.Header().Set("content-type", "application/json")
	w.WriteHeader(said.Status)
	if _, err := w.Write(told); err != nil {
		log.Printf("the answer to %s %s was not written: %v", caller, a.Activity, err)
	}
}

// 「[Opus 5.5] legacyPhone answers what phones said before the contract, on PhoneService's Lambda.」
func (s *service) legacyPhone(ctx context.Context, in events.LambdaFunctionURLRequest) (events.LambdaFunctionURLResponse, error) {
	said := answer{Status: http.StatusBadRequest}
	body := []byte(in.Body)
	if in.IsBase64Encoded {
		decoded, err := base64.StdEncoding.DecodeString(in.Body)
		if err != nil {
			said.Why = "the body did not decode: " + err.Error()
			return reply(said), nil
		}
		body = decoded
	}
	var h heard
	switch {
	case json.Unmarshal(body, &h) != nil:
		said = refuse(http.StatusBadRequest, "the body is no JSON object of what the phone says")
	case subtle.ConstantTimeCompare([]byte(in.Headers["authorization"]), []byte("Bearer "+PhoneSecret(s.phones, h.Phone))) != 1:
		said = refuse(http.StatusForbidden, "a phone is known by the secret it was given, and this has none or another")
	case len(h.Action) > 0:
		said = s.pressed(ctx, h)
	default:
		said = s.hear(ctx, h)
	}
	if said.Status != http.StatusOK {
		log.Printf("refused the phone %s %s: %d %s", h.Phone, h.Activity, said.Status, said.Why)
	}
	return reply(said), nil
}

func reply(said answer) events.LambdaFunctionURLResponse {
	body, _ := json.Marshal(said)
	return events.LambdaFunctionURLResponse{StatusCode: said.Status, Headers: map[string]string{"content-type": "application/json"}, Body: string(body)}
}

func need(name string) string {
	v := os.Getenv(name)
	if v == "" {
		log.Fatalf("%s is not set", name)
	}
	return v
}

func atLeastOne(name string) int {
	n, err := strconv.Atoi(need(name))
	if err != nil || n < 1 {
		log.Fatalf("%s is %q, and it is a whole number from 1", name, os.Getenv(name))
	}
	return n
}

func pause(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func main() {
	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("AWS's configuration was not loaded: %v", err)
	}
	store := dynamo{db: dynamodb.NewFromConfig(cfg), table: need("TABLE")}
	// 「[Opus 5.5] PhoneService is this same program, started with the phones' secret: it hears phones, and sends Apple nothing.」
	// 「[Fable 5.2] A press on a message is told to the message's caller from here, where the press arrives.」
	if name := os.Getenv("PHONE_SECRET_PARAMETER"); name != "" {
		secret, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name), WithDecryption: aws.Bool(true)})
		if err != nil {
			log.Fatalf("the phones' secret was not read: %v", err)
		}
		s := &service{store: store, now: time.Now, phones: aws.ToString(secret.Parameter.Value), tells: tells{client: &http.Client{Timeout: tellWithin}}}
		lambda.Start(s.phoneService())
		return
	}
	// 「[Opus 5.5] The key is read once, when this instance starts: each read is a decryption.」
	key, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(need("KEY_PARAMETER")), WithDecryption: aws.Bool(true)})
	if err != nil {
		log.Fatalf("the APNs key was not read: %v", err)
	}
	host := apnsProduction
	if need("APNS_HOST") == "development" {
		host = apnsDevelopment
	}
	apple, err := newAPNs(need("BUNDLE_ID"), host, appleKey{P8: []byte(aws.ToString(key.Parameter.Value)), KeyID: need("KEY_ID"), TeamID: need("TEAM_ID")}, time.Now)
	if err != nil {
		log.Fatal(err)
	}
	s := &service{
		rules: rules{MaxHours: atLeastOne("MAX_HOURS"), MaxActive: atLeastOne("MAX_ACTIVE"), MaxUrgentPerHour: atLeastOne("MAX_URGENT_PER_HOUR"),
			FeedEvery: time.Duration(atLeastOne("FEED_SECONDS")) * time.Second, MaxFollowUps: atLeastOne("MAX_FOLLOW_UPS")},
		store:   store,
		callers: strings.Split(need("CALLERS"), ","),
		apple:   apple,
		now:     time.Now,
		wait:    pause,
		tells:   tells{client: &http.Client{Timeout: tellWithin}},
	}
	lambda.Start(s.invoked())
}
