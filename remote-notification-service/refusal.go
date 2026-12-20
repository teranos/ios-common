package main

import (
	"encoding/json"
	"fmt"
	"log"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	sacred "github.com/teranos/sacred-error"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// "The ERROR is never collapsed, dropped, swallowed, truncated or suppressed;"
// "it lands in front of the user, contextually at the exact point of interaction as it happens."
// "if the service rejects, we need to see it as an error. it means the caller is wrong in a sense, it could be the caller spamming."

var origin = sacred.From("remote-notification-service")

// 「[Opus 5.5] flushed is how long a failure may take to leave before the answer does.」
var flushed time.Duration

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
// 「[Fable 5.2] flush waits for the hand-over to the node, and for Sentry where the node did not take it」
// 「[Fable 5.2] (sacred-error, Flush): once this returns the Lambda may be frozen.」
func reported(made sacred.Error) {
	why := ""
	switch {
	case !show(made, nil):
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

// 「[Fable 5.2] failed is what the service could not do for no caller, as the schedule's pass: made where it broke,」
// 「[Fable 5.2] reported, and returned as the error it is.」
func failed(made sacred.Error) error {
	reported(made)
	return made
}

// 「[Fable 5.2] not is what was not done on surface, and the Reason the contract names for it. What the service」
// 「[Fable 5.2] refuses a caller, and what broke here, is an error. A call no caller signed is nobody's, and warns:」
// 「[Fable 5.2] the service's address is open to anyone, and what anyone sends it is not sent on to the node.」
func not(surface, title string, reason rnsv1.Reason, why string, args ...any) sacred.What {
	severity := sacred.Err
	if reason == rnsv1.Reason_REASON_UNKNOWN {
		severity = sacred.Warn
	}
	return sacred.What{
		Severity: severity,
		Context:  sacred.Context{Surface: surface},
		Title:    title,
		Why:      fmt.Sprintf(why, args...),
		Code:     sacred.Code{Domain: "remote-notification-service", Reason: reason.String()},
	}
}

// 「[Fable 5.2] refusal is made as Connect's error of code, with the details sacred-error writes an Error as for」
// 「[Fable 5.2] A2A: the reason, and the Error whole. It is logged as it leaves, and an error is with the node and」
// 「[Fable 5.2] Sentry before the caller is answered.」
func refusal(code connect.Code, made sacred.Error) error {
	if made.Severity() == sacred.Err {
		reported(made)
	}
	if whole, err := json.Marshal(made); err != nil {
		log.Printf("refused: %s, and the Error of it did not marshal: %v", made.Error(), err)
	} else {
		log.Printf("refused: %s", whole)
	}
	refused := connect.NewError(code, made.Title())
	said, err := made.AsA2A()
	if err != nil {
		return connect.NewError(connect.CodeInternal, fmt.Sprintf("%s, and the Error of it was not written: %v", made.Error(), err))
	}
	for _, detail := range said.Details {
		var carried proto.Message
		switch detail["@type"] {
		case sacred.A2AErrorInfo:
			reason, _ := detail["reason"].(string)
			domain, _ := detail["domain"].(string)
			carried = &errdetails.ErrorInfo{Reason: reason, Domain: domain}
		case sacred.A2AStruct:
			whole, err := structpb.NewStruct(map[string]any{sacred.SacredErrorDetail: detail[sacred.SacredErrorDetail]})
			if err != nil {
				return connect.NewError(connect.CodeInternal, fmt.Sprintf("%s, and the Error of it was not carried: %v", made.Error(), err))
			}
			carried = whole
		default:
			return connect.NewError(connect.CodeInternal, fmt.Sprintf("%s, and its detail %v is none this service carries", made.Error(), detail["@type"]))
		}
		with, err := connectproto.NewErrorDetail(carried)
		if err != nil {
			return connect.NewError(connect.CodeInternal, fmt.Sprintf("%s, and the Error of it was not attached: %v", made.Error(), err))
		}
		refused = refused.WithDetail(with)
	}
	return refused
}
