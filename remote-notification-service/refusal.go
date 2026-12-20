package main

import (
	"encoding/json"
	"fmt"
	"log"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	rnsv1 "github.com/teranos/ios-common/rns/v1"
	sacred "github.com/teranos/sacred-error"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"
)

// "if the service rejects, we need to see it as an error. it means the caller is wrong in a sense, it could be the caller spamming."

var origin = sacred.From("remote-notification-service")

// 「[Fable 5.2] not is what was not done on surface, and the Reason the contract names for it. A refusal is the」
// 「[Fable 5.2] caller's and warns; what broke here is an error.」
func not(surface, title string, reason rnsv1.Reason, why string, args ...any) sacred.What {
	severity := sacred.Warn
	if reason == rnsv1.Reason_REASON_FAILED {
		severity = sacred.Err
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
// 「[Fable 5.2] A2A: the reason, and the Error whole. It is logged as it leaves.」
func refusal(code connect.Code, made sacred.Error) error {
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
