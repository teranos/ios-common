package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// 「[Opus 5.5] A call is either a caller's, through the function URL, or the schedule's, once a minute, to end what is past」
// 「[Opus 5.5] its hours. Each is done in one pass and returns: nothing here waits.」
type invoked struct {
	RequestContext *events.LambdaFunctionURLRequestContext `json:"requestContext"`
	Headers        map[string]string                       `json:"headers"`
	Body           string                                  `json:"body"`
	IsBase64       bool                                    `json:"isBase64Encoded"`
	End            string                                  `json:"end"`
}

func (s *service) handle(ctx context.Context, in invoked) (any, error) {
	if in.RequestContext == nil {
		if in.End != "overdue" {
			return nil, fmt.Errorf("a call is a caller's or the schedule's, and this is neither")
		}
		return nil, s.endOverdue(ctx)
	}
	said := answer{Status: http.StatusBadRequest}
	caller := ""
	if in.RequestContext.Authorizer != nil && in.RequestContext.Authorizer.IAM != nil {
		caller = in.RequestContext.Authorizer.IAM.UserARN
	}
	body := []byte(in.Body)
	if in.IsBase64 {
		decoded, err := base64.StdEncoding.DecodeString(in.Body)
		if err != nil {
			said.Why = "the body did not decode: " + err.Error()
			return reply(said), nil
		}
		body = decoded
	}
	if s.phones != "" {
		var h heard
		switch {
		case subtle.ConstantTimeCompare([]byte(in.Headers["authorization"]), []byte("Bearer "+s.phones)) != 1:
			said = refuse(http.StatusForbidden, "a phone is known by the secret it was given, and this has none or another")
		case json.Unmarshal(body, &h) != nil:
			said = refuse(http.StatusBadRequest, "the body is no JSON object of what the phone says")
		default:
			said = s.hear(ctx, h)
		}
		if said.Status != http.StatusOK {
			log.Printf("refused the phone %s %s: %d %s", h.Phone, h.Activity, said.Status, said.Why)
		}
		return reply(said), nil
	}
	var a asked
	switch {
	case caller == "":
		said = refuse(http.StatusForbidden, "a caller is known by AWS's signature, and this has none")
	case json.Unmarshal(body, &a) != nil:
		said = refuse(http.StatusBadRequest, "the body is no JSON object of what Apple is to be told")
	default:
		said = s.ask(ctx, caller, a)
	}
	if said.Status != http.StatusOK {
		log.Printf("refused %s %s %s: %d %s", caller, a.Activity, a.Event, said.Status, said.Why)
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

func main() {
	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("AWS's configuration was not loaded: %v", err)
	}
	store := dynamo{db: dynamodb.NewFromConfig(cfg), table: need("TABLE")}
	// 「[Opus 5.5] The phone's door is this same program, started with the phones' secret: it hears phones, and sends nothing.」
	if name := os.Getenv("PHONE_SECRET_PARAMETER"); name != "" {
		secret, err := ssm.NewFromConfig(cfg).GetParameter(ctx, &ssm.GetParameterInput{Name: aws.String(name), WithDecryption: aws.Bool(true)})
		if err != nil {
			log.Fatalf("the phones' secret was not read: %v", err)
		}
		s := &service{store: store, now: time.Now, phones: aws.ToString(secret.Parameter.Value)}
		lambda.Start(s.handle)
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
		rules: rules{MaxHours: atLeastOne("MAX_HOURS"), MaxActive: atLeastOne("MAX_ACTIVE"), MaxUrgentPerHour: atLeastOne("MAX_URGENT_PER_HOUR")},
		store: store,
		apple: apple,
		now:   time.Now,
	}
	lambda.Start(s.handle)
}
