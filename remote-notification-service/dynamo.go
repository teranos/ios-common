package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/feature/dynamodb/attributevalue"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb"
	"github.com/aws/aws-sdk-go-v2/service/dynamodb/types"
)

type dynamo struct {
	db    *dynamodb.Client
	table string
}

func (d dynamo) get(ctx context.Context, id string) (*activity, error) {
	// 「[Opus 5.5] Read as it stands now: a press just kept is never read as not made.」
	got, err := d.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		ConsistentRead: aws.Bool(true),
	})
	if err != nil || got.Item == nil {
		return nil, err
	}
	var a activity
	if err := attributevalue.UnmarshalMap(got.Item, &a); err != nil {
		return nil, fmt.Errorf("%s did not read back: %w", id, err)
	}
	return &a, nil
}

func (d dynamo) put(ctx context.Context, a *activity) error {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return err
	}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{TableName: aws.String(d.table), Item: item})
	return err
}

// 「[Opus 5.5] settle writes what an update or an end settles: its state, whether it ended, and its urgent sends.」
// 「[Opus 5.5] The token and sent the phone gave meanwhile stay. A token the caller gave is written after, and only」
// 「[Opus 5.5] over seen, the one it was given over: a newer one the phone gave meanwhile stands.」
func (d dynamo) settle(ctx context.Context, a *activity, seen, token string) (bool, error) {
	state, err := attributevalue.Marshal(a.State)
	if err != nil {
		return false, err
	}
	urgent, err := attributevalue.Marshal(a.Urgent)
	if err != nil {
		return false, err
	}
	set := "SET #state = :state, ended = :ended, urgent = :urgent, #put = :put"
	names := map[string]string{"#start": "start", "#state": "state", "#put": "put"}
	values := map[string]types.AttributeValue{
		":state": state, ":ended": &types.AttributeValueMemberBOOL{Value: a.Ended}, ":urgent": urgent,
		":start": &types.AttributeValueMemberS{Value: a.Start}, ":put": number(a.Put),
	}
	// 「[Opus 5.5] The same start: a start made since is never written over by one before it, and what is going never」
	// 「[Opus 5.5] over an end made meanwhile. A press is never written over, for settle does not write it.」
	condition := "#start = :start"
	if !a.Ended {
		condition += " AND ended = :no"
		values[":no"] = &types.AttributeValueMemberBOOL{Value: false}
	}
	_, err = d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: a.ID}},
		UpdateExpression: aws.String(set), ConditionExpression: aws.String(condition),
		ExpressionAttributeNames: names, ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	if err != nil || token == "" || token == seen {
		return err == nil, err
	}
	_, err = d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: a.ID}},
		UpdateExpression:         aws.String("SET #token = :token"),
		ConditionExpression:      aws.String("#start = :start AND #token = :seen"),
		ExpressionAttributeNames: map[string]string{"#start": "start", "#token": "token"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":token": &types.AttributeValueMemberS{Value: token}, ":seen": &types.AttributeValueMemberS{Value: seen},
			":start": &types.AttributeValueMemberS{Value: a.Start},
		},
	})
	if errors.As(err, &not) {
		return true, nil
	}
	if err != nil {
		// 「[Opus 5.5] Written, all but the caller's token: settled, and why the token is not said with it.」
		return true, fmt.Errorf("the token the caller gave was not kept: %w", err)
	}
	return true, nil
}

func (d dynamo) scan(ctx context.Context, filter string, values map[string]types.AttributeValue) ([]*activity, error) {
	var found []*activity
	pages := dynamodb.NewScanPaginator(d.db, &dynamodb.ScanInput{
		TableName: aws.String(d.table), FilterExpression: aws.String(filter), ExpressionAttributeValues: values,
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		var some []*activity
		if err := attributevalue.UnmarshalListOfMaps(page.Items, &some); err != nil {
			return nil, err
		}
		found = append(found, some...)
	}
	return found, nil
}

func (d dynamo) spend(ctx context.Context, id string, until int64) (bool, error) {
	item, err := attributevalue.MarshalMap(&activity{ID: id, Ended: true, Expires: until})
	if err != nil {
		return false, err
	}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(d.table), Item: item, ConditionExpression: aws.String("attribute_not_exists(id)"),
	})
	var taken *types.ConditionalCheckFailedException
	if errors.As(err, &taken) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) keepToken(ctx context.Context, id, phone, start, token string) (bool, error) {
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(d.table),
		Key:                      map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("SET #token = :token, sent = :sent"),
		ConditionExpression:      aws.String("phone = :phone AND #start = :start"),
		ExpressionAttributeNames: map[string]string{"#token": "token", "#start": "start"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":token": &types.AttributeValueMemberS{Value: token}, ":phone": &types.AttributeValueMemberS{Value: phone}, ":start": &types.AttributeValueMemberS{Value: start},
			":sent": &types.AttributeValueMemberBOOL{Value: true},
		},
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func number(n int64) types.AttributeValue {
	return &types.AttributeValueMemberN{Value: fmt.Sprint(n)}
}

func (d dynamo) keepAnswer(ctx context.Context, id, phone, start string, action json.RawMessage, chose string, closes int64) (bool, error) {
	key := map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}}
	values := map[string]types.AttributeValue{
		":phone": &types.AttributeValueMemberS{Value: phone}, ":start": &types.AttributeValueMemberS{Value: start},
		":no": &types.AttributeValueMemberBOOL{Value: false}, ":chose": &types.AttributeValueMemberS{Value: chose},
	}
	// 「[Opus 5.5] The first press is the answer, and five minutes on it closes.」
	first := map[string]types.AttributeValue{":answer": &types.AttributeValueMemberB{Value: action}, ":closes": number(closes)}
	for k, v := range values {
		first[k] = v
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: key,
		UpdateExpression:          aws.String("SET answer = :answer, chose = :chose, closes = :closes, asking = :no"),
		ConditionExpression:       aws.String("phone = :phone AND #start = :start AND ended = :no AND attribute_not_exists(chose)"),
		ExpressionAttributeNames:  map[string]string{"#start": "start"},
		ExpressionAttributeValues: first,
	})
	var not *types.ConditionalCheckFailedException
	if !errors.As(err, &not) {
		return err == nil, err
	}
	// 「[Opus 5.5] The same option pressed again, its answer lost on the way back: taken, and nothing changed.」
	_, err = d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: key,
		UpdateExpression:          aws.String("SET chose = :chose"),
		ConditionExpression:       aws.String("phone = :phone AND #start = :start AND ended = :no AND chose = :chose"),
		ExpressionAttributeNames:  map[string]string{"#start": "start"},
		ExpressionAttributeValues: values,
	})
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) reopen(ctx context.Context, id, start string, was int) (bool, error) {
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("REMOVE answer, chose SET stalls = :next"),
		ConditionExpression:      aws.String("#start = :start AND ended = :no AND attribute_exists(chose) AND (attribute_not_exists(stalls) OR stalls = :was)"),
		ExpressionAttributeNames: map[string]string{"#start": "start"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":start": &types.AttributeValueMemberS{Value: start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
			":next": number(int64(was + 1)), ":was": number(int64(was)),
		},
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) markSent(ctx context.Context, id, start string, at int64) error {
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(d.table),
		Key:                      map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("SET sent = :sent, #put = :at"),
		ConditionExpression:      aws.String("#start = :start"),
		ExpressionAttributeNames: map[string]string{"#start": "start", "#put": "put"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":sent": &types.AttributeValueMemberBOOL{Value: true}, ":start": &types.AttributeValueMemberS{Value: start}, ":at": number(at),
		},
	})
	return err
}

func (d dynamo) queue(ctx context.Context, id, start, mine string) (bool, error) {
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("SET #queued = :mine"),
		ConditionExpression:      aws.String("#start = :start AND ended = :no"),
		ExpressionAttributeNames: map[string]string{"#start": "start", "#queued": "queued"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":mine": &types.AttributeValueMemberS{Value: mine}, ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false},
		},
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) reserve(ctx context.Context, id, start string, seen, at int64, asks bool, mine string) (bool, error) {
	set := "SET #put = :at, fed = :fed"
	values := map[string]types.AttributeValue{
		":at": number(at), ":fed": &types.AttributeValueMemberBOOL{Value: !asks},
		":start": &types.AttributeValueMemberS{Value: start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
	}
	if asks {
		set += ", asking = :yes"
		values[":yes"] = &types.AttributeValueMemberBOOL{Value: true}
	}
	condition := "#start = :start AND ended = :no AND "
	if seen == 0 {
		condition += "attribute_not_exists(#put)"
	} else {
		condition += "#put = :seen"
		values[":seen"] = number(seen)
	}
	if mine != "" {
		condition += " AND #queued = :mine"
		values[":mine"] = &types.AttributeValueMemberS{Value: mine}
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression: aws.String(set + " REMOVE #queued"), ConditionExpression: aws.String(condition),
		ExpressionAttributeNames: map[string]string{"#start": "start", "#put": "put", "#queued": "queued"}, ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) unput(ctx context.Context, id, start string, asks bool) error {
	set := "SET fed = :no"
	if asks {
		set = "SET asking = :no"
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression: aws.String(set), ConditionExpression: aws.String("#start = :start"),
		ExpressionAttributeNames: map[string]string{"#start": "start"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":no": &types.AttributeValueMemberBOOL{Value: false}, ":start": &types.AttributeValueMemberS{Value: start},
		},
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return nil
	}
	return err
}

func (d dynamo) active(ctx context.Context, phone string, since, untold int64) (int, error) {
	found, err := d.scan(ctx, "phone = :phone AND ended = :no AND started > :since AND (sent = :yes OR started > :untold)", map[string]types.AttributeValue{
		":phone": &types.AttributeValueMemberS{Value: phone}, ":no": &types.AttributeValueMemberBOOL{Value: false}, ":since": number(since),
		":yes": &types.AttributeValueMemberBOOL{Value: true}, ":untold": number(untold),
	})
	return len(found), err
}

func (d dynamo) overdue(ctx context.Context, before, now int64) ([]*activity, error) {
	return d.scan(ctx, "ended = :no AND (started <= :before OR closes <= :now)", map[string]types.AttributeValue{
		":no": &types.AttributeValueMemberBOOL{Value: false}, ":before": number(before), ":now": number(now),
	})
}
