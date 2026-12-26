package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/aws/aws-lambda-go/events"
	"github.com/aws/aws-lambda-go/lambdaurl"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	"github.com/teranos/ios-common/rns/v1/rnsv1connect"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// 「[Fable 5.2] PhoneService is what the phone says. A phone is known by the key it holds, which speaks for that」
// 「[Fable 5.2] phone only.」
type phoneKey struct{}

// 「[Opus 5.5] phoneService is PhoneService: the contract's phone calls, and beside them what phones said before」
// 「[Opus 5.5] it, until every island speaks it.」
func (s *service) phoneService() func(context.Context, events.LambdaFunctionURLRequest) (any, error) {
	server := connect.NewServer()
	rnsv1connect.RegisterPhoneServiceHandler(server, phoneCalls{s})
	contract := http.NewServeMux()
	connecthttp.Mount(contract, server)
	serve := lambdaurl.Wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contract.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), phoneKey{}, r.Header.Get("Authorization"))))
	}))
	return func(ctx context.Context, in events.LambdaFunctionURLRequest) (any, error) {
		if strings.HasPrefix(in.RawPath, "/"+rnsv1connect.PhoneServiceName+"/") {
			answered, err := buffered(serve(ctx, &in))
			// 「[Opus 5.5] Every call the phone makes, with what it was answered: a token or press taken is in the log too.」
			var said map[string]any
			_ = json.Unmarshal([]byte(in.Body), &said)
			if token, ok := said["token"].(string); ok && len(token) > 8 {
				said["token"] = token[:8]
			}
			line, _ := json.Marshal(map[string]any{"phone_said": in.RawPath, "answered": answered.StatusCode, "said": said})
			log.Print(string(line))
			return answered, err
		}
		return s.legacyPhone(ctx, in)
	}
}

// 「[Opus 5.5] buffered is the contract's answer whole, body and all: PhoneService answers buffered, and a」
// 「[Opus 5.5] streamed answer given there arrives with its body lost. The body goes as base64: the phone asks for gzip,」
// 「[Opus 5.5] and gzip's bytes given as text arrive mangled.」
func buffered(streamed *events.LambdaFunctionURLStreamingResponse, err error) (events.LambdaFunctionURLResponse, error) {
	if err != nil {
		return events.LambdaFunctionURLResponse{}, err
	}
	var body []byte
	if streamed.Body != nil {
		if body, err = io.ReadAll(streamed.Body); err != nil {
			return events.LambdaFunctionURLResponse{}, failed(origin.Make(not("PhoneService", "the phone's answer was not given", rnsv1.Reason_REASON_FAILED, "the contract's answer did not read: %v", err)))
		}
	}
	return events.LambdaFunctionURLResponse{StatusCode: streamed.StatusCode, Headers: streamed.Headers, Cookies: streamed.Cookies, Body: base64.StdEncoding.EncodeToString(body), IsBase64Encoded: true}, nil
}

type phoneCalls struct{ s *service }

// 「[Opus 5.5] known is why phone is not let in, nil where the key said is the one it holds.」
func (p phoneCalls) known(ctx context.Context, surface, phone string) error {
	said, _ := ctx.Value(phoneKey{}).(string)
	if phone == "" || subtle.ConstantTimeCompare([]byte(said), []byte("Bearer "+PhoneSecret(p.s.phones, phone))) != 1 {
		return refusal(connect.CodeUnauthenticated, origin.Make(not(surface, "the phone was not let in", rnsv1.Reason_REASON_UNKNOWN, "a phone is known by the key it holds, and this came with none or another")))
	}
	return nil
}

// 「[Opus 5.5] heardAs is the contract's refusal of what the phone's token call was answered.」
func heardAs(surface, title string, said answer) error {
	switch said.Status {
	case http.StatusOK:
		return nil
	case http.StatusBadRequest:
		return refusal(connect.CodeInvalidArgument, origin.Make(not(surface, title, rnsv1.Reason_REASON_INVALID, "%s", said.Why)))
	case http.StatusNotFound:
		return refusal(connect.CodeNotFound, origin.Make(not(surface, title, rnsv1.Reason_REASON_NOT_GOING, "%s", said.Why)))
	default:
		return refusal(connect.CodeInternal, origin.Make(not(surface, title, rnsv1.Reason_REASON_FAILED, "%s", said.Why)))
	}
}

// 「[Fable 5.2] RegisterPhone says the token Apple gave the phone to start activities on it.」
func (p phoneCalls) RegisterPhone(ctx context.Context, said *rnsv1.RegisterPhoneRequest) (*rnsv1.RegisterPhoneResponse, error) {
	const surface = rnsv1connect.PhoneServiceRegisterPhoneProcedure
	if err := p.known(ctx, surface, said.GetPhone()); err != nil {
		return nil, err
	}
	if err := heardAs(surface, said.GetPhone()+"'s token was not kept", p.s.hear(ctx, heard{Phone: said.GetPhone(), Token: said.GetToken(), Face: said.GetFace()})); err != nil {
		return nil, err
	}
	return &rnsv1.RegisterPhoneResponse{}, nil
}

// 「[Fable 5.2] RegisterActivity says the token Apple gave one started activity. Until it is said, the activity cannot」
// 「[Fable 5.2] be fed, asked or ended.」
func (p phoneCalls) RegisterActivity(ctx context.Context, said *rnsv1.RegisterActivityRequest) (*rnsv1.RegisterActivityResponse, error) {
	const surface = rnsv1connect.PhoneServiceRegisterActivityProcedure
	if err := p.known(ctx, surface, said.GetPhone()); err != nil {
		return nil, err
	}
	if said.GetStart() == "" {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "the activity's token was not kept", rnsv1.Reason_REASON_INVALID, "an activity's token says the start it is of, and this says none")))
	}
	if err := heardAs(surface, said.GetStart()+"'s token was not kept", p.s.hear(ctx, heard{Phone: said.GetPhone(), Activity: said.GetStart(), Token: said.GetToken()})); err != nil {
		return nil, err
	}
	return &rnsv1.RegisterActivityResponse{}, nil
}

// 「[Fable 5.2] Press is the person's answer. The first press on the proposal asked is its answer. The same option」
// 「[Fable 5.2] pressed again is the same answer.」
func (p phoneCalls) Press(ctx context.Context, said *rnsv1.PressRequest) (*rnsv1.PressResponse, error) {
	const surface = rnsv1connect.PhoneServicePressProcedure
	if err := p.known(ctx, surface, said.GetPhone()); err != nil {
		return nil, err
	}
	if said.GetAnswer() != rnsv1.Approval_APPROVAL_UNSPECIFIED {
		closes, no := p.s.pressOnApproval(ctx, said)
		if no != nil {
			return nil, refusal(no.code, origin.Make(not(surface, "the press was not taken", no.reason, "%s", no.why)))
		}
		return &rnsv1.PressResponse{Closes: timestamppb.New(time.Unix(closes, 0))}, nil
	}
	action, err := json.Marshal(said.GetAction().AsMap())
	if err != nil {
		return nil, refusal(connect.CodeInvalidArgument, origin.Make(not(surface, "the press was not taken", rnsv1.Reason_REASON_INVALID, "the press's action did not marshal: %v", err)))
	}
	closes, no := p.s.press(ctx, said.GetPhone(), said.GetStart(), said.GetProposal(), said.GetOption(), action)
	if no != nil {
		return nil, refusal(no.code, origin.Make(not(surface, "the press was not taken", no.reason, "%s", no.why)))
	}
	if closes == 0 {
		return &rnsv1.PressResponse{}, nil
	}
	return &rnsv1.PressResponse{Closes: timestamppb.New(time.Unix(closes, 0))}, nil
}
