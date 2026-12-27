package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
)

// 「[Opus 5.5] dynamoAsked keeps what DynamoDB was asked, and answers each with no item.」
type dynamoAsked struct{ calls []string }

func (a *dynamoAsked) Do(r *http.Request) (*http.Response, error) {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, err
	}
	a.calls = append(a.calls, r.Header.Get("X-Amz-Target")+" "+string(body))
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/x-amz-json-1.0"}}, Body: io.NopCloser(bytes.NewReader([]byte("{}"))), Request: r}, nil
}

// 「[Opus 5.5] A send at 10 is looked for to give back in a read that has every write before it: one that could」
// 「[Opus 5.5] miss the send End just kept would leave it kept though Apple did not take the end.」
func TestASendAtTenIsLookedForInAConsistentRead(t *testing.T) {
	seen := &dynamoAsked{}
	d := dynamo{table: "activities", db: dynamodb.New(dynamodb.Options{
		Region: "eu-central-1", BaseEndpoint: aws.String("https://dynamodb.test"), HTTPClient: seen,
		Credentials: credentials.NewStaticCredentialsProvider("key", "secret", ""),
	})}
	if given, err := d.unurgent(context.Background(), "c/g", "s1", 100); err != nil || given {
		t.Fatalf("given back %v: %v", given, err)
	}
	if len(seen.calls) != 1 || !strings.HasPrefix(seen.calls[0], "DynamoDB_20120810.GetItem ") || !strings.Contains(seen.calls[0], `"ConsistentRead":true`) {
		t.Fatalf("DynamoDB was asked %q", seen.calls)
	}
}

// 「[Opus 5.6] In one write, which names no face where none was said: a face registered meanwhile stays.」
func TestAPhonesTokenSaidAloneLeavesItsFace(t *testing.T) {
	seen := &dynamoAsked{}
	d := dynamo{table: "activities", db: dynamodb.New(dynamodb.Options{
		Region: "eu-central-1", BaseEndpoint: aws.String("https://dynamodb.test"), HTTPClient: seen,
		Credentials: credentials.NewStaticCredentialsProvider("key", "secret", ""),
	})}
	if err := d.register(context.Background(), "phone:phone", "token", nil, 100); err != nil {
		t.Fatal(err)
	}
	if err := d.register(context.Background(), "phone:phone", "token", []byte("face"), 100); err != nil {
		t.Fatal(err)
	}
	if len(seen.calls) != 2 || !strings.HasPrefix(seen.calls[0], "DynamoDB_20120810.UpdateItem ") || strings.Contains(seen.calls[0], "face") || !strings.Contains(seen.calls[1], "face = :face") {
		t.Fatalf("DynamoDB was asked %q", seen.calls)
	}
}
