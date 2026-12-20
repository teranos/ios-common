package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

// 「[Opus 5.5] Against the table DYNAMO_TABLE names, as DynamoDB itself holds a write to: a row put whole is at version」
// 「[Opus 5.5] 0, as a phone's token is put, and the next write over it is taken once. Run only where a table is named.」
func TestARowPutWholeIsSwappedOverAtVersionZero(t *testing.T) {
	table := os.Getenv("DYNAMO_TABLE")
	if table == "" {
		t.Skip("DYNAMO_TABLE names no table")
	}
	ctx := context.Background()
	cfg, err := config.LoadDefaultConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	d := dynamo{db: dynamodb.NewFromConfig(cfg), table: table}
	random := make([]byte, 8)
	if _, err := rand.Read(random); err != nil {
		t.Fatal(err)
	}
	id := "test:swap:" + hex.EncodeToString(random)
	t.Cleanup(func() {
		if _, err := d.db.DeleteItem(ctx, &dynamodb.DeleteItemInput{TableName: aws.String(table),
			Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}}}); err != nil {
			t.Errorf("%s was not deleted: %v", id, err)
		}
	})
	expires := time.Now().Add(time.Hour).Unix()
	if err := d.put(ctx, &activity{ID: id, Ended: true, Expires: expires}); err != nil {
		t.Fatal(err)
	}
	if wrote, err := d.swap(ctx, &activity{ID: id, Version: 1, Ended: true, Expires: expires, Token: "first"}, 0); err != nil || !wrote {
		t.Fatalf("the write over a row put whole was taken %v: %v", wrote, err)
	}
	if wrote, err := d.swap(ctx, &activity{ID: id, Version: 1, Ended: true, Expires: expires, Token: "second"}, 0); err != nil || wrote {
		t.Fatalf("a second write over version 0 was taken %v: %v", wrote, err)
	}
	if wrote, err := d.swap(ctx, &activity{ID: id, Version: 2, Ended: true, Expires: expires, Token: "second"}, 1); err != nil || !wrote {
		t.Fatalf("the write over version 1 was taken %v: %v", wrote, err)
	}
	if got, err := d.get(ctx, id); err != nil || got == nil || got.Version != 2 || got.Token != "second" {
		t.Fatalf("read back %+v: %v", got, err)
	}
}
