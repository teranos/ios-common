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
	got, err := d.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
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

func (d dynamo) begin(ctx context.Context, a *activity, untold int64) (bool, error) {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return false, err
	}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(d.table), Item: item,
		ConditionExpression: aws.String("attribute_not_exists(id) OR ended = :yes OR (sent = :no AND started <= :untold)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":yes": &types.AttributeValueMemberBOOL{Value: true}, ":no": &types.AttributeValueMemberBOOL{Value: false}, ":untold": number(untold),
		},
	})
	var taken *types.ConditionalCheckFailedException
	if errors.As(err, &taken) {
		return false, nil
	}
	return err == nil, err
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

func (d dynamo) markSent(ctx context.Context, id, start string) error {
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:          aws.String("SET sent = :sent"),
		ConditionExpression:       aws.String("#start = :start"),
		ExpressionAttributeNames:  map[string]string{"#start": "start"},
		ExpressionAttributeValues: map[string]types.AttributeValue{":sent": &types.AttributeValueMemberBOOL{Value: true}, ":start": &types.AttributeValueMemberS{Value: start}},
	})
	return err
}

func (d dynamo) over(ctx context.Context, id, start string, token *string, state json.RawMessage) (bool, error) {
	set, condition := "SET ended = :yes", "#start = :start"
	names := map[string]string{"#start": "start"}
	values := map[string]types.AttributeValue{
		":yes": &types.AttributeValueMemberBOOL{Value: true}, ":start": &types.AttributeValueMemberS{Value: start},
	}
	if state != nil {
		set += ", #state = :state"
		names["#state"] = "state"
		values[":state"] = &types.AttributeValueMemberB{Value: state}
	}
	if token != nil {
		condition += " AND #token = :token"
		if *token == "" {
			condition = "#start = :start AND (attribute_not_exists(#token) OR #token = :token)"
		}
		names["#token"] = "token"
		values[":token"] = &types.AttributeValueMemberS{Value: *token}
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:          aws.String(set),
		ConditionExpression:       aws.String(condition),
		ExpressionAttributeNames:  names,
		ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) keep(ctx context.Context, a *activity, read string, had int) (bool, error) {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return false, err
	}
	condition := "#start = :start AND ended = :no AND #token = :read"
	if read == "" {
		condition = "#start = :start AND ended = :no AND (attribute_not_exists(#token) OR #token = :read)"
	}
	values := map[string]types.AttributeValue{
		":start": &types.AttributeValueMemberS{Value: a.Start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
		":read": &types.AttributeValueMemberS{Value: read},
	}
	if had == 0 {
		condition += " AND (attribute_not_exists(urgent) OR attribute_type(urgent, :null))"
		values[":null"] = &types.AttributeValueMemberS{Value: "NULL"}
	} else {
		condition += " AND size(urgent) = :had"
		values[":had"] = number(int64(had))
	}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(d.table), Item: item,
		ConditionExpression:       aws.String(condition),
		ExpressionAttributeNames:  map[string]string{"#start": "start", "#token": "token"},
		ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) active(ctx context.Context, phone string, since, untold int64) (int, error) {
	found, err := d.scan(ctx, "phone = :phone AND ended = :no AND started > :since AND (sent = :yes OR started > :untold)", map[string]types.AttributeValue{
		":phone": &types.AttributeValueMemberS{Value: phone}, ":no": &types.AttributeValueMemberBOOL{Value: false}, ":since": number(since),
		":yes": &types.AttributeValueMemberBOOL{Value: true}, ":untold": number(untold),
	})
	return len(found), err
}

func (d dynamo) overdue(ctx context.Context, before, now int64) ([]*activity, error) {
	return d.scan(ctx, "ended = :no AND (started <= :before OR (ends > :never AND ends <= :now))", map[string]types.AttributeValue{
		":no": &types.AttributeValueMemberBOOL{Value: false}, ":before": number(before), ":never": number(0), ":now": number(now),
	})
}

func (d dynamo) urgent(ctx context.Context, id, start string, had int, at int64) (bool, error) {
	set, condition := "SET urgent = list_append(urgent, :at)", "#start = :start AND ended = :no AND size(urgent) = :had"
	values := map[string]types.AttributeValue{
		":start": &types.AttributeValueMemberS{Value: start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
		":at": &types.AttributeValueMemberL{Value: []types.AttributeValue{number(at)}},
	}
	if had == 0 {
		set, condition = "SET urgent = :at", "#start = :start AND ended = :no AND (attribute_not_exists(urgent) OR attribute_type(urgent, :null))"
		values[":null"] = &types.AttributeValueMemberS{Value: "NULL"}
	} else {
		values[":had"] = number(int64(had))
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:          aws.String(set),
		ConditionExpression:       aws.String(condition),
		ExpressionAttributeNames:  map[string]string{"#start": "start"},
		ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) unurgent(ctx context.Context, id, start string, had int, at int64) (bool, error) {
	place := fmt.Sprintf("urgent[%d]", had)
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(d.table),
		Key:                      map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("REMOVE " + place),
		ConditionExpression:      aws.String("#start = :start AND " + place + " = :at"),
		ExpressionAttributeNames: map[string]string{"#start": "start"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":start": &types.AttributeValueMemberS{Value: start}, ":at": number(at),
		},
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}
