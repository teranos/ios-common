package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"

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

// "we need to use cloudwatch for this, and not QNTX errors"
// 「[Opus 5.5] written is this Lambda's log, which CloudWatch keeps: each Error is one line of it, the Error whole as」
// 「[Opus 5.5] JSON and nothing before it, so its fields are read there as they are.」
var written = log.New(os.Stderr, "", 0)

// 「[Opus 5.5] wrote writes the Error to CloudWatch before the answer leaves.」
func wrote(made sacred.Error) {
	whole, err := json.Marshal(made)
	if err != nil {
		written.Printf("%s, and the Error of it was not written whole: %v", made.Error(), err)
		return
	}
	written.Print(string(whole))
}

// 「[Fable 5.2] failed is what the service could not do for no caller, as the schedule's pass: made where it broke,」
// 「[Fable 5.2] written to CloudWatch, and returned as the error it is.」
func failed(made sacred.Error) error {
	wrote(made)
	return made
}

// 「[Fable 5.2] not is what was not done on surface, and the Reason the contract names for it. What the service」
// 「[Fable 5.2] refuses a caller, and what broke here, is an error.」
func not(surface, title string, reason rnsv1.Reason, why string, args ...any) sacred.What {
	return sacred.What{
		Severity: sacred.Err,
		Context:  sacred.Context{Surface: surface},
		Title:    title,
		Why:      fmt.Sprintf(why, args...),
		Code:     sacred.Code{Domain: "remote-notification-service", Reason: reason.String()},
	}
}

// 「[Fable 5.2] refusal is made as Connect's error of code, with the details sacred-error writes an Error as for」
// 「[Fable 5.2] A2A: the reason, and the Error whole. CloudWatch has it before the caller is answered.」
func refusal(code connect.Code, made sacred.Error) error {
	wrote(made)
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
