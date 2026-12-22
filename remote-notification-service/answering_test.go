package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/aws/aws-lambda-go/events"
)

// 「[Opus 5.5] A call's own time runs out before the Lambda's, so its refusal is written and answered; and it holds」
// 「[Opus 5.5] after the handler returns, while the answer is streamed, until the Lambda's ends.」
func TestACallsTimeRunsOutBeforeTheLambdas(t *testing.T) {
	lambdas := time.Now().Add(time.Minute)
	ctx, end := context.WithDeadline(context.Background(), lambdas)
	var held context.Context
	_, err := (&service{}).one(ctx, json.RawMessage(`{"requestContext":{}}`),
		func(ctx context.Context, _ *events.LambdaFunctionURLRequest) (*events.LambdaFunctionURLStreamingResponse, error) {
			held = ctx
			return &events.LambdaFunctionURLStreamingResponse{}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if own, _ := held.Deadline(); !own.Equal(lambdas.Add(-answerAfter)) {
		t.Fatalf("the call's time runs out at %s, and the Lambda's at %s", own, lambdas)
	}
	if held.Err() != nil {
		t.Fatalf("the call's time was let go when the handler returned: %v", held.Err())
	}
	end()
	<-held.Done()
}
