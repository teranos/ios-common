package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
	sacred "github.com/teranos/sacred-error"
)

// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
// "it lands in front of the user, contextually at the exact point of interaction as it happens."
// 「[Opus 5.5] origin makes the Error of every request this service could not do, and of every schedule pass that」
// 「[Opus 5.5] failed: what the caller was answered, sent to the node and to Sentry.」
var origin = sacred.From("remote-notification-service")

// 「[Opus 5.5] flushed is how long a failure may take to leave before the answer does.」
var flushed time.Duration

// 「[Opus 5.5] failed puts what did not happen in front of the person, by the node and Sentry, before the answer」
// 「[Opus 5.5] leaves: once this returns, the Lambda may be frozen.」
func failed(surface, title, why string, cause error) sacred.Error {
	made := origin.Make(sacred.What{Severity: sacred.Err, Context: sacred.Context{Surface: surface}, Title: title, Why: why})
	reported(made, cause)
	return made
}

// 「[Opus 5.5] show and flush are sacred-error's, swapped only by a test.」
var show, flush = sacred.Shown, sacred.Flush

// 「[Opus 5.5] unleft is the line an Error that went bad is written whole in, to this Lambda's log, when its report」
// 「[Opus 5.5] did not leave: never dropped, and read where the requests are.」
type unleft struct {
	At    string       `json:"at"`
	Error sacred.Error `json:"unleft"`
	Why   string       `json:"why"`
}

// 「[Opus 5.5] reported hands an Error that went bad to the node and Sentry before the answer leaves, and writes it」
// 「[Opus 5.5] whole to the log where it did not leave.」
func reported(made sacred.Error, cause error) {
	why := ""
	switch {
	case !show(made, cause):
		why = "it was not reported: no reporting was started, one under its id was already, or today's budget was spent"
	case !flush(flushed):
		why = "it had not left within " + flushed.String() + " (ERRORS_FLUSH)"
	default:
		return
	}
	line, err := json.Marshal(unleft{At: time.Now().UTC().Format(time.RFC3339Nano), Error: made, Why: why})
	if err != nil {
		log.Print("the Error ", made.ID(), " was not written whole, and ", why, ": ", err)
		return
	}
	log.Print(string(line))
}

// 「[Opus 5.5] shownAs makes an answer that refused or failed into the Error it is: a refusal is what the caller」
// 「[Opus 5.5] was told, at warn; a failure went bad for them, at error, and is in front of the person by the node」
// 「[Opus 5.5] and Sentry before the answer leaves. The caller and the phone receive the Error itself.」
func shownAs(surface, title string, said answer) answer {
	if said.Status < http.StatusBadRequest {
		return said
	}
	severity := sacred.Warn
	if said.Status >= http.StatusInternalServerError {
		severity = sacred.Err
	}
	made := origin.Make(sacred.What{Severity: severity, Context: sacred.Context{Surface: surface}, Title: title, Why: said.Why,
		Code: sacred.Code{Domain: "remote-notification-service", Reason: strconv.Itoa(said.Status)}})
	if severity == sacred.Err {
		reported(made, said.cause)
	}
	said.Error = &made
	return said
}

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
			neither := sacred.Newf("a call is a caller's or the schedule's, and this is neither: it ends %q", in.End)
			failed("invoked", "a call was not done", neither.Error(), neither)
			return nil, neither
		}
		if err := s.endOverdue(ctx); err != nil {
			failed("schedule", "what was past its time was not all ended", err.Error(), err)
			return nil, err
		}
		return nil, nil
	}
	said := answer{Status: http.StatusBadRequest}
	body := []byte(in.Body)
	if in.IsBase64 {
		decoded, err := base64.StdEncoding.DecodeString(in.Body)
		if err != nil {
			said.Why, said.cause = "the body did not decode: "+err.Error(), err
			return reply(shownAs("body", "the request was not read", said)), nil
		}
		body = decoded
	}
	if s.attests != nil {
		var h heard
		what := "token"
		switch {
		case json.Unmarshal(body, &h) != nil:
			said = refuse(http.StatusBadRequest, "the body is no JSON object of what the phone says")
		case h.Challenge:
			what, said = "challenge", s.challenge(ctx)
		case h.Attest != nil:
			what, said = "key", s.attest(ctx, h.Phone, *h.Attest)
		default:
			if len(h.Action) > 0 {
				what = "press"
			}
			// "make it so the system cannot lie"
			if no := s.signedBy(ctx, h.Phone, body, in.Headers[attestHeader]); no != nil {
				said = *no
			} else {
				said = s.hear(ctx, h)
			}
		}
		said = shownAs("phones "+what, fmt.Sprintf("the phone's %s for %s was not taken", what, h.Activity), said)
		heardAt(heardLine{Phone: h.Phone, Activity: h.Activity, What: what, Status: said.Status, Why: said.Why, Error: errorID(said)})
		return reply(said), nil
	}
	var a asked
	caller, unknown := s.signer(ctx, in.Headers["authorization"], "https://"+in.RequestContext.DomainName)
	switch {
	case unknown != nil:
		said = refuse(http.StatusForbidden, "%v", unknown)
		said.cause = unknown
	case json.Unmarshal(body, &a) != nil:
		said = refuse(http.StatusBadRequest, "the body is no JSON object of what Apple is to be told")
	default:
		said = s.ask(ctx, caller, a)
	}
	said = shownAs("activity "+a.Event, fmt.Sprintf("the %s of %s was not done", a.Event, a.Activity), said)
	heardAt(heardLine{Caller: caller, Activity: a.Activity, What: a.Event, Status: said.Status, APNsID: said.APNsID, Why: said.Why, Error: errorID(said)})
	return reply(said), nil
}

// "at what timestamps did each of the individual activity commands occur?"
// 「[Opus 5.5] heardLine is one line of the log for every request answered, taken or refused: when, from whom, of」
// 「[Opus 5.5] which activity, what it was, and what it was answered. Never a token, a secret or what was fed.」
type heardLine struct {
	At       string `json:"at"`
	Caller   string `json:"caller,omitempty"`
	Phone    string `json:"phone,omitempty"`
	Activity string `json:"activity"`
	What     string `json:"what"`
	Status   int    `json:"status"`
	APNsID   string `json:"apns_id,omitempty"`
	Why      string `json:"why,omitempty"`
	// 「[Opus 5.5] Error is the id of the Error it was answered with, as the node and Sentry know it.」
	Error string `json:"error,omitempty"`
}

func errorID(said answer) string {
	if said.Error == nil {
		return ""
	}
	return said.Error.ID()
}

func heardAt(line heardLine) {
	line.At = time.Now().UTC().Format(time.RFC3339Nano)
	said, _ := json.Marshal(line)
	log.Print(string(said))
}

func reply(said answer) events.LambdaFunctionURLResponse {
	if said.Error != nil {
		said.Why = ""
	}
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

// 「[Opus 5.5] rulesFrom reads every rule from what env says of it, or says the first that is not set as one.」
func rulesFrom(env func(string) string) (rules, error) {
	var r rules
	var missing error
	count := func(name string) int {
		n, err := strconv.Atoi(env(name))
		if (err != nil || n < 1) && missing == nil {
			missing = sacred.Newf("%s is %q, and it is a whole number from 1", name, env(name))
		}
		return n
	}
	long := func(name string) time.Duration {
		d, err := time.ParseDuration(env(name))
		if (err != nil || d <= 0) && missing == nil {
			missing = sacred.Newf("%s is %q, and it is a duration above 0, as 6s or 5m", name, env(name))
		}
		return d
	}
	r = rules{
		MaxHours: count("MAX_HOURS"), MaxActive: count("MAX_ACTIVE"), MaxUrgentPerHour: count("MAX_URGENT_PER_HOUR"),
		Between: long("BETWEEN"), QueueLives: long("QUEUE_LIVES"), QueuedAtMost: long("QUEUED_AT_MOST"),
		FollowUps: count("FOLLOW_UPS"), Stays: long("STAYS"), Changes: count("CHANGES"),
		Untold: long("UNTOLD"), Kept: long("KEPT"), PhoneKept: long("PHONE_KEPT"), Poll: long("POLL"),
		Attesting: long("ATTESTING"),
	}
	return r, missing
}

// 「[Opus 5.5] lasting is the duration name is set to, as Go writes one: 6s, 5m, 8760h.」
func lasting(name string) time.Duration {
	d, err := time.ParseDuration(need(name))
	if err != nil || d <= 0 {
		log.Fatalf("%s is %q, and it is a duration above 0, as 6s or 5m", name, os.Getenv(name))
	}
	return d
}

func main() {
	ctx := context.Background()
	flushed = lasting("ERRORS_FLUSH")
	if err := sacred.Report(sacred.Reporting{Node: need("ERRORS_NODE"), DSN: need("SENTRY_DSN"), ServerName: need("NAME"), PerDay: atLeastOne("ERRORS_PER_DAY")}); err != nil {
		log.Fatalf("errors would not reach anyone: %v", err)
	}
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		log.Fatalf("AWS's configuration was not loaded: %v", err)
	}
	store := dynamo{db: dynamodb.NewFromConfig(cfg), table: need("TABLE")}
	// 「[Opus 5.5] The service and the phones' door keep the same rules, read once and whole: a press gives its five」
	// 「[Opus 5.5] minutes by the same Stays an ask is paced by.」
	ruled, err := rulesFrom(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	// 「[Opus 5.5] The phones' door is this same program, started with the App Attest environment its phones' keys are」
	// 「[Opus 5.5] made in: it hears phones by their keys, and sends nothing.」
	if environment := os.Getenv("APP_ATTEST"); environment != "" {
		if environment != "production" && environment != "development" {
			log.Fatalf("APP_ATTEST is %q, and App Attest's environments are production and development", environment)
		}
		attests, err := attestingFrom(need("TEAM_ID")+"."+need("BUNDLE_ID"), environment == "production")
		if err != nil {
			log.Fatal(err)
		}
		s := &service{store: store, now: time.Now, attests: &attests, rules: ruled}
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
		rules:   ruled,
		store:   store,
		callers: strings.Split(need("CALLERS"), ","),
		apple:   apple,
		now:     time.Now,
	}
	lambda.Start(s.handle)
}
