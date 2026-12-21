package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambda"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	sacred "github.com/teranos/sacred-error"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Fable 5.2] signs puts on each request the signature dq puts on it.」
type signs struct {
	key  ed25519.PrivateKey
	did  string
	now  func() time.Time
	next http.RoundTripper
}

func (s signs) RoundTrip(r *http.Request) (*http.Response, error) {
	var jti [16]byte
	if _, err := rand.Read(jti[:]); err != nil {
		return nil, err
	}
	signed := r.Clone(r.Context())
	signed.Header.Set("Authorization", signedBy(s.key, s.did, "https://"+r.URL.Host, s.now().Unix()+60, hex.EncodeToString(jti[:])))
	return s.next.RoundTrip(signed)
}

// 「[Fable 5.2] calling is the service as a caller reaches it: the generated client, speaking JSON as the CLI」
// 「[Fable 5.2] does, over HTTP to everything a call passes through here. It answers the caller's did:key too.」
func calling(t *testing.T, s *service, clock *at) (rnsv1connect.ActivityServiceClient, string) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	did := didOf(public)
	s.callers = []string{did}
	served := httptest.NewServer(s.calls())
	t.Cleanup(served.Close)
	signed := &http.Client{Transport: signs{key: private, did: did, now: clock.now, next: http.DefaultTransport}}
	return rnsv1connect.NewActivityServiceClient(connect.NewClient(connecthttp.NewTransport(signed, served.URL, connecthttp.WithProtoJSON()))), did
}

func registered(t *testing.T, s *service, phone string) {
	t.Helper()
	if said := s.hear(context.Background(), heard{Phone: phone, Token: "push-to-start"}); said.Status != http.StatusOK {
		t.Fatalf("the phone was answered %+v", said)
	}
}

func starting(t *testing.T, name, word string) *rnsv1.StartRequest {
	t.Helper()
	surface, err := structpb.NewStruct(map[string]any{"createSurface": map[string]any{"surfaceId": "main"}})
	if err != nil {
		t.Fatal(err)
	}
	return &rnsv1.StartRequest{Activity: name, Phone: "phone", Word: word, Title: "garden is building", A2Ui: []*structpb.Struct{surface}}
}

// 「[Fable 5.2] refusedWith reads a refusal as a caller does: its code, its reason, and the Error it carries whole.」
func refusedWith(t *testing.T, err error, code connect.Code, reason rnsv1.Reason) sacred.Error {
	t.Helper()
	var refused *connect.Error
	if !errors.As(err, &refused) {
		t.Fatalf("it was not refused: %v", err)
	}
	if refused.Code() != code {
		t.Fatalf("refused with %s, and the contract says %s: %v", refused.Code(), code, err)
	}
	var info *errdetails.ErrorInfo
	var made *sacred.Error
	for _, detail := range refused.Details() {
		carried, err := connectproto.UnmarshalErrorDetail(detail)
		if err != nil {
			t.Fatalf("a detail did not read: %v", err)
		}
		switch carried := carried.(type) {
		case *errdetails.ErrorInfo:
			info = carried
		case *structpb.Struct:
			whole, err := json.Marshal(carried.AsMap()[sacred.SacredErrorDetail])
			if err != nil {
				t.Fatal(err)
			}
			made = new(sacred.Error)
			if err := json.Unmarshal(whole, made); err != nil {
				t.Fatalf("the Error it carries is not one: %v\n%s", err, whole)
			}
		}
	}
	if info == nil || info.GetReason() != reason.String() || info.GetDomain() != "remote-notification-service" {
		t.Fatalf("its reason is %v, and the contract says %s", info, reason)
	}
	if made == nil {
		t.Fatal("it carries no Error")
	}
	if said, _ := made.Code(); said.Reason != reason.String() || made.Title() != refused.Message() {
		t.Fatalf("the Error it carries says %+v %q, and the refusal says %s %q", said, made.Title(), reason, refused.Message())
	}
	return *made
}

func TestAStartPutsALiveActivityOnThePhone(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	started, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	if err != nil {
		t.Fatalf("it was refused: %v", err)
	}
	kept := k[caller+"/garden"]
	if kept == nil || !kept.Sent || kept.Phone != "phone" || len(kept.Start) != 16 {
		t.Fatalf("kept %+v", kept)
	}
	if started.GetStart() != caller+"/garden#"+kept.Start || !started.GetAt().AsTime().Equal(clock.t) {
		t.Fatalf("answered %v", started)
	}
	if len(a.told) != 1 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
	told := a.told[0]
	var attributes map[string]string
	if err := json.Unmarshal(told.Attributes, &attributes); err != nil {
		t.Fatal(err)
	}
	// 「[Fable 5.2] The island carries the start's name, and the word it shows in its smallest state.」
	if told.Token != "push-to-start" || told.Event != eventStart || told.Type != "WaitsAttributes" || attributes["activity"] != started.GetStart() || attributes["word"] != "garden" {
		t.Fatalf("Apple was told %+v with %v", told, attributes)
	}
	// "oh, right, name of agent does go in 1B"
	if told.Title != "garden is building" || string(told.State) != `{"a2ui":[{"createSurface":{"surfaceId":"main"}}],"head":["garden"]}` {
		t.Fatalf("Apple was told %q to display %s", told.Title, told.State)
	}
}

// "when a start happens, perhaps you can give it one single word, less than 8 characters,"
func TestAStartIsGivenOneSingleWordOfLessThanEightCharacters(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	for _, word := range []string{"", "two words"} {
		_, err := calls.Start(context.Background(), starting(t, "garden", word))
		refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	}
	// "why not with MAX8CHAR"
	for _, word := range []string{"eightchr", "BLOODHOUND"} {
		_, err := calls.Start(context.Background(), starting(t, "garden", word))
		refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_MAX8CHAR)
	}
	if len(a.told) != 0 {
		t.Fatalf("Apple was told %d times of a start with no such word", len(a.told))
	}
	if _, err := calls.Start(context.Background(), starting(t, "garden", "seven77")); err != nil {
		t.Fatalf("a word of 7 characters was refused: %v", err)
	}
}

func TestAnActivityOfANameGoingAlreadyIsNotStarted(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatal(err)
	}
	_, err := calls.Start(context.Background(), starting(t, "garden", "again"))
	refusedWith(t, err, connect.CodeAlreadyExists, rnsv1.Reason_REASON_NAME_TAKEN)
	if len(a.told) != 1 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

func TestAPhoneHasAsManyActivitiesGoingAsItMay(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	for _, name := range []string{"one", "two", "three"} {
		if _, err := calls.Start(context.Background(), starting(t, name, "garden")); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	_, err := calls.Start(context.Background(), starting(t, "four", "garden"))
	made := refusedWith(t, err, connect.CodeResourceExhausted, rnsv1.Reason_REASON_TOO_MANY)
	if !strings.Contains(made.Why(), "3 Live Activities going, and 3 is the most") || len(a.told) != 3 {
		t.Fatalf("it says %q, and Apple was told %d times", made.Why(), len(a.told))
	}
}

func TestAPhoneThatRegisteredNoTokenIsNoPhone(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	_, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_PHONE)
	if len(a.told) != 0 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

func TestACallNoCallerSignedIsNotLetIn(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calling(t, s, clock)
	registered(t, s, "phone")
	served := httptest.NewServer(s.calls())
	defer served.Close()
	unsigned := rnsv1connect.NewActivityServiceClient(connect.NewClient(connecthttp.NewTransport(http.DefaultClient, served.URL, connecthttp.WithProtoJSON())))
	_, err := unsigned.Start(context.Background(), starting(t, "garden", "garden"))
	refusedWith(t, err, connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN)
	if len(a.told) != 0 {
		t.Fatalf("Apple was told %d times", len(a.told))
	}
}

func TestWhatAppleRefusesIsSaidInApplesWordsAndTheNameIsFreeAgain(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, a := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	a.no = &refused{Status: 400, Reason: "BadDeviceToken"}
	_, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	made := refusedWith(t, err, connect.CodeUnavailable, rnsv1.Reason_REASON_APPLE_REFUSED)
	if !strings.Contains(made.Why(), "400 BadDeviceToken") {
		t.Fatalf("it says %q", made.Why())
	}
	a.no = nil
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatalf("the name was not free again: %v", err)
	}
}

func TestAStartEndsAtTheTimeItGave(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	gave := starting(t, "garden", "garden")
	gave.Ends = timestamppb.New(clock.t.Add(-time.Second))
	_, err := calls.Start(context.Background(), gave)
	refusedWith(t, err, connect.CodeInvalidArgument, rnsv1.Reason_REASON_INVALID)
	gave.Ends = timestamppb.New(clock.t.Add(10 * time.Minute))
	started, err := calls.Start(context.Background(), gave)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.LastIndex(started.GetStart(), "#")
	if said := s.hear(context.Background(), heard{Phone: "phone", Activity: started.GetStart(), Token: "its-own"}); said.Status != http.StatusOK || at < 0 {
		t.Fatalf("the phone was answered %+v", said)
	}
	clock.t = clock.t.Add(9 * time.Minute)
	if err := s.endOverdue(context.Background()); err != nil || k[caller+"/garden"].Ended {
		t.Fatalf("it was ended before its time: %v", err)
	}
	clock.t = clock.t.Add(time.Minute)
	if err := s.endOverdue(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !k[caller+"/garden"].Ended || len(a.told) != 2 || a.told[1].Event != eventEnd || a.told[1].Token != "its-own" {
		t.Fatalf("kept %+v, Apple told %+v", k[caller+"/garden"], a.told)
	}
}

func TestARefusalCarriesTheErrorMadeWhereItHappened(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	_, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	made := refusedWith(t, err, connect.CodeFailedPrecondition, rnsv1.Reason_REASON_NO_PHONE)
	if made.ID() == "" || made.Source() != "remote-notification-service" || !strings.Contains(made.Location(), "(*service).Start:") || made.Why() != "phone has given no token here" {
		t.Fatalf("the Error is %s, made by %q at %q", made.Error(), made.Source(), made.Location())
	}
	if made.Context().Surface != rnsv1connect.ActivityServiceStartProcedure {
		t.Fatalf("it was met at %q", made.Context().Surface)
	}
}

func TestACallTheServiceIsNotBuiltToYetIsUnimplemented(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	_, err := calls.Answer(context.Background(), &rnsv1.AnswerRequest{Activity: "garden"})
	if connect.CodeOf(err) != connect.CodeUnimplemented {
		t.Fatalf("answered %v", err)
	}
}

// 「[Fable 5.2] What Lambda hands this program for a call through the function URL reaches the contract, and」
// 「[Fable 5.2] what the schedule hands it still ends what is overdue.」
func TestTheFunctionURLReachesTheContract(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, _ := serviceAt(clock)
	public, private, _ := ed25519.GenerateKey(nil)
	did := didOf(public)
	s.callers = []string{did}
	registered(t, s, "phone")
	const domain = "service.lambda-url.example"
	request := events.LambdaFunctionURLRequest{
		RawPath: rnsv1connect.ActivityServiceStartProcedure,
		Headers: map[string]string{
			"content-type":  "application/json",
			"authorization": signedBy(private, did, "https://"+domain, clock.t.Unix()+60, hex.EncodeToString(make([]byte, 16))),
		},
		Body: `{"activity":"garden","phone":"phone","word":"garden","title":"garden is building","a2ui":[{"createSurface":{"surfaceId":"main"}}]}`,
	}
	request.RequestContext.DomainName = domain
	request.RequestContext.HTTP.Method = http.MethodPost
	payload, err := json.Marshal(request)
	if err != nil {
		t.Fatal(err)
	}
	invoked := lambda.NewHandler(s.invoked())
	answered, err := invoked.Invoke(context.Background(), payload)
	if err != nil {
		t.Fatal(err)
	}
	// 「[Fable 5.2] A streamed answer is its status and headers, eight zero bytes, then its body.」
	head, body, cut := bytes.Cut(answered, make([]byte, 8))
	kept := k[did+"/garden"]
	if !cut || !strings.Contains(string(head), `"statusCode":200`) || kept == nil || !strings.Contains(string(body), `"start":"`+did+"/garden#"+kept.Start+`"`) {
		t.Fatalf("answered %q then %q, kept %+v", head, body, kept)
	}
	clock.t = clock.t.Add(6 * time.Hour)
	if _, err := invoked.Invoke(context.Background(), []byte(`{"end":"overdue"}`)); err != nil || !k[did+"/garden"].Ended {
		t.Fatalf("the schedule's call: %v, kept %+v", err, k[did+"/garden"])
	}
}

// "if the service rejects, we need to see it as an error. it means the caller is wrong in a sense, it could be the caller spamming."
// "we need to use cloudwatch for this, and not QNTX errors"
func TestWhatTheServiceRefusesACallerIsInCloudWatchBeforeTheCallerIsAnswered(t *testing.T) {
	var lines bytes.Buffer
	written.SetOutput(&lines)
	defer written.SetOutput(os.Stderr)
	// 「[Opus 5.5] read is each line written since the last read, as the Error it is whole.」
	read := func() []sacred.Error {
		t.Helper()
		var each []sacred.Error
		for _, line := range strings.Split(strings.TrimSpace(lines.String()), "\n") {
			if line == "" {
				continue
			}
			var made sacred.Error
			if err := json.Unmarshal([]byte(line), &made); err != nil {
				t.Fatalf("a line is not one Error whole: %v: %s", err, line)
			}
			each = append(each, made)
		}
		lines.Reset()
		return each
	}

	clock := &at{time.Unix(1_800_000_000, 0)}
	s, _, _ := serviceAt(clock)
	calls, _ := calling(t, s, clock)
	registered(t, s, "phone")
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatalf("it was refused: %v", err)
	}
	if was := read(); len(was) != 0 {
		t.Fatalf("a start that was done was written as an Error: %v", was)
	}
	_, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
	made := refusedWith(t, err, connect.CodeAlreadyExists, rnsv1.Reason_REASON_NAME_TAKEN)
	if was := read(); len(was) != 1 || was[0].ID() != made.ID() || was[0].Severity() != sacred.Err {
		t.Fatalf("the caller was answered %s, and CloudWatch has %v", made.ID(), was)
	}

	served := httptest.NewServer(s.calls())
	defer served.Close()
	unsigned := rnsv1connect.NewActivityServiceClient(connect.NewClient(connecthttp.NewTransport(http.DefaultClient, served.URL, connecthttp.WithProtoJSON())))
	_, err = unsigned.Start(context.Background(), starting(t, "garden", "garden"))
	made = refusedWith(t, err, connect.CodeUnauthenticated, rnsv1.Reason_REASON_UNKNOWN)
	if was := read(); len(was) != 1 || was[0].ID() != made.ID() || was[0].Severity() != sacred.Err {
		t.Fatalf("a call nobody signed was answered %s, and CloudWatch has %v", made.ID(), was)
	}

	// 「[Fable 5.2] What the schedule's pass could not do has no caller to answer, and is in CloudWatch all the same.」
	_, err = s.one(context.Background(), json.RawMessage(`{"end":"soon"}`), nil)
	var failed sacred.Error
	if !errors.As(err, &failed) {
		t.Fatalf("a pass that failed returned %v", err)
	}
	if was := read(); len(was) != 1 || was[0].ID() != failed.ID() {
		t.Fatalf("a pass that failed returned %s, and CloudWatch has %v", failed.ID(), was)
	}
}

// 「[Opus 5.5] breaks is the store with one of its calls failing.」
type breaks struct {
	kept
	at string
}

func (b breaks) failing(call string) error {
	if b.at == call {
		return errors.New("the table did not answer")
	}
	return nil
}

func (b breaks) current(ctx context.Context, id string) (*activity, error) {
	if err := b.failing("current"); err != nil {
		return nil, err
	}
	return b.kept.current(ctx, id)
}

func (b breaks) get(ctx context.Context, id string) (*activity, error) {
	if err := b.failing("get"); err != nil {
		return nil, err
	}
	return b.kept.get(ctx, id)
}

func (b breaks) active(ctx context.Context, phone string, since, untold int64) (int, error) {
	if err := b.failing("active"); err != nil {
		return 0, err
	}
	return b.kept.active(ctx, phone, since, untold)
}

func (b breaks) begin(ctx context.Context, a *activity, untold int64) (bool, error) {
	if err := b.failing("begin"); err != nil {
		return false, err
	}
	return b.kept.begin(ctx, a, untold)
}

func (b breaks) markSent(ctx context.Context, id, start string) error {
	if err := b.failing("markSent"); err != nil {
		return err
	}
	return b.kept.markSent(ctx, id, start)
}

// "if the service rejects, we need to see it as an error."
// 「[Opus 5.5] Each of the store's calls a start makes, failing, is answered as the service's failure, and is in」
// 「[Opus 5.5] CloudWatch as the Error the caller was answered.」
func TestAStartTheStoreFailsIsTheServicesFailureAndInCloudWatch(t *testing.T) {
	var lines bytes.Buffer
	written.SetOutput(&lines)
	defer written.SetOutput(os.Stderr)
	for _, call := range []string{"get", "active", "begin", "markSent"} {
		t.Run(call, func(t *testing.T) {
			clock := &at{time.Unix(1_800_000_000, 0)}
			s, k, _ := serviceAt(clock)
			calls, _ := calling(t, s, clock)
			registered(t, s, "phone")
			s.store = breaks{kept: k, at: call}
			lines.Reset()
			_, err := calls.Start(context.Background(), starting(t, "garden", "garden"))
			made := refusedWith(t, err, connect.CodeInternal, rnsv1.Reason_REASON_FAILED)
			if !strings.Contains(made.Why(), "the table did not answer") {
				t.Fatalf("it says %q", made.Why())
			}
			var was sacred.Error
			if err := json.Unmarshal(bytes.TrimSpace(lines.Bytes()), &was); err != nil || was.ID() != made.ID() {
				t.Fatalf("the caller was answered %s, and CloudWatch has %q: %v", made.ID(), lines.String(), err)
			}
		})
	}
}

// 「[Fable 5.2] unread reads no activity of the name, as a start does that read before another was kept.」
type unread struct{ kept }

func (u unread) get(ctx context.Context, id string) (*activity, error) {
	if strings.HasPrefix(id, "phone:") {
		return u.kept.get(ctx, id)
	}
	return nil, nil
}

// "only one activity at a time per agent session"
func TestAStartSaidTheWayItWasBeforeNeverGoesOverOneTheContractKept(t *testing.T) {
	clock := &at{time.Unix(1_800_000_000, 0)}
	s, k, a := serviceAt(clock)
	calls, caller := calling(t, s, clock)
	registered(t, s, "phone")
	if _, err := calls.Start(context.Background(), starting(t, "garden", "garden")); err != nil {
		t.Fatalf("it was refused: %v", err)
	}
	going := k[caller+"/garden"].Start
	s.store = unread{k}
	if said := s.ask(context.Background(), caller, start("garden")); said.Status != http.StatusConflict {
		t.Fatalf("a start over one going was answered %+v", said)
	}
	if len(a.told) != 1 || k[caller+"/garden"].Start != going {
		t.Fatalf("Apple was told %d times, and the start kept is %s where %s was going", len(a.told), k[caller+"/garden"].Start, going)
	}
}
