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
	return d.read(ctx, id, false)
}

// 「[Opus 5.5] read reads the activity id; consistent, it reads every write DynamoDB answered before it.」
func (d dynamo) read(ctx context.Context, id string, consistent bool) (*activity, error) {
	got, err := d.db.GetItem(ctx, &dynamodb.GetItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		ConsistentRead: aws.Bool(consistent),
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
		ConditionExpression: aws.String("(attribute_not_exists(id) OR ended = :yes OR (sent = :no AND started <= :untold))" +
			" AND (attribute_not_exists(pressed) OR pressed = :pressed)"),
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":yes": &types.AttributeValueMemberBOOL{Value: true}, ":no": &types.AttributeValueMemberBOOL{Value: false}, ":untold": number(untold), ":pressed": number(a.Pressed),
		},
	})
	var taken *types.ConditionalCheckFailedException
	if errors.As(err, &taken) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) asks(ctx context.Context, a *activity) (bool, error) {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return false, err
	}
	values := map[string]types.AttributeValue{":yes": &types.AttributeValueMemberBOOL{Value: true}, ":never": number(0)}
	_, err = d.db.PutItem(ctx, &dynamodb.PutItemInput{
		TableName: aws.String(d.table), Item: item,
		ConditionExpression: aws.String("attribute_not_exists(id) OR (ended = :yes AND " + is("#token", ":token", "", values) +
			" AND " + is("answered", ":answered", "", values) + " AND (attribute_not_exists(ending) OR ending = :never))"),
		ExpressionAttributeNames:  map[string]string{"#token": "token"},
		ExpressionAttributeValues: values,
	})
	var taken *types.ConditionalCheckFailedException
	if errors.As(err, &taken) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) register(ctx context.Context, id, token string, face []byte, until int64) error {
	set := "SET #token = :token, ended = :yes, #expires = :until"
	values := map[string]types.AttributeValue{
		":token": &types.AttributeValueMemberS{Value: token}, ":yes": &types.AttributeValueMemberBOOL{Value: true}, ":until": number(until),
	}
	if len(face) > 0 {
		set += ", face = :face"
		values[":face"] = &types.AttributeValueMemberB{Value: face}
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:          aws.String(set),
		ExpressionAttributeNames:  map[string]string{"#token": "token", "#expires": "expires"},
		ExpressionAttributeValues: values,
	})
	return err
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
		ConditionExpression:      aws.String("phone = :phone AND #start = :start AND ended = :no"),
		ExpressionAttributeNames: map[string]string{"#token": "token", "#start": "start"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":token": &types.AttributeValueMemberS{Value: token}, ":phone": &types.AttributeValueMemberS{Value: phone}, ":start": &types.AttributeValueMemberS{Value: start},
			":sent": &types.AttributeValueMemberBOOL{Value: true}, ":no": &types.AttributeValueMemberBOOL{Value: false},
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

// 「[Opus 5.5] keep sets what an update or an end changes, and nothing else: a feed's queue and its way are」
// 「[Opus 5.5] written by the feed alone.」
func (d dynamo) keep(ctx context.Context, a *activity, read string, sends int64) (bool, error) {
	state, err := attributevalue.Marshal(a.State)
	if err != nil {
		return false, err
	}
	urgent, err := attributevalue.Marshal(a.Urgent)
	if err != nil {
		return false, err
	}
	condition := "#start = :start AND ended = :no AND #token = :read"
	if read == "" {
		condition = "#start = :start AND ended = :no AND (attribute_not_exists(#token) OR #token = :read)"
	}
	values := map[string]types.AttributeValue{
		":start": &types.AttributeValueMemberS{Value: a.Start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
		":read":  &types.AttributeValueMemberS{Value: read},
		":state": state, ":ended": &types.AttributeValueMemberBOOL{Value: a.Ended}, ":token": &types.AttributeValueMemberS{Value: a.Token},
		":urgent": urgent, ":next": number(a.Sends),
	}
	condition += " AND " + sendsAre(sends, values)
	_, err = d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: a.ID}},
		UpdateExpression:          aws.String("SET #state = :state, ended = :ended, #token = :token, urgent = :urgent, sends = :next"),
		ConditionExpression:       aws.String(condition),
		ExpressionAttributeNames:  map[string]string{"#start": "start", "#token": "token", "#state": "state"},
		ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) active(ctx context.Context, phone string, since, untold int64) ([]*activity, error) {
	return d.scan(ctx, "phone = :phone AND ended = :no AND started > :since AND (sent = :yes OR started > :untold)", map[string]types.AttributeValue{
		":phone": &types.AttributeValueMemberS{Value: phone}, ":no": &types.AttributeValueMemberBOOL{Value: false}, ":since": number(since),
		":yes": &types.AttributeValueMemberBOOL{Value: true}, ":untold": number(untold),
	})
}

func (d dynamo) overdue(ctx context.Context, before, now int64) ([]*activity, error) {
	return d.scan(ctx, "ended = :no AND ((started <= :before AND NOT begins_with(id, :a2a2h)) OR (ends > :never AND ends <= :now) OR (closes > :never AND closes <= :now))", map[string]types.AttributeValue{
		":no": &types.AttributeValueMemberBOOL{Value: false}, ":before": number(before), ":never": number(0), ":now": number(now),
		":a2a2h": &types.AttributeValueMemberS{Value: a2a2hKept},
	})
}

// 「[Opus 5.5] sendsAre is the condition that the sends at 10 are as they were at sends: none counted yet is 0.」
func sendsAre(sends int64, values map[string]types.AttributeValue) string {
	values[":sends"] = number(sends)
	if sends == 0 {
		return "(attribute_not_exists(sends) OR sends = :sends)"
	}
	return "sends = :sends"
}

func (d dynamo) urgent(ctx context.Context, id, start string, had int, sends, at int64) (bool, error) {
	values := map[string]types.AttributeValue{
		":start": &types.AttributeValueMemberS{Value: start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
		":at": &types.AttributeValueMemberL{Value: []types.AttributeValue{number(at)}}, ":next": number(sends + 1),
	}
	set := "SET urgent = list_append(urgent, :at), sends = :next"
	if had == 0 {
		set = "SET urgent = :at, sends = :next"
	}
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:          aws.String(set),
		ConditionExpression:       aws.String("#start = :start AND ended = :no AND " + sendsAre(sends, values)),
		ExpressionAttributeNames:  map[string]string{"#start": "start"},
		ExpressionAttributeValues: values,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) unurgent(ctx context.Context, id, start string, at int64) (bool, error) {
	// 「[Opus 5.5] Found where it is now, and taken out only while the sends at 10 are as they were found: where」
	// 「[Opus 5.5] another changed them meanwhile, it is found again. Read consistently: the send just kept is in it.」
	for range 3 {
		a, err := d.read(ctx, id, true)
		if err != nil || a == nil || a.Start != start {
			return false, err
		}
		place := -1
		for i, sent := range a.Urgent {
			if sent == at {
				place = i
			}
		}
		if place < 0 {
			return false, nil
		}
		values := map[string]types.AttributeValue{
			":start": &types.AttributeValueMemberS{Value: start}, ":at": number(at), ":next": number(a.Sends + 1),
		}
		slot := fmt.Sprintf("urgent[%d]", place)
		_, err = d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
			TableName:                 aws.String(d.table),
			Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
			UpdateExpression:          aws.String("REMOVE " + slot + " SET sends = :next"),
			ConditionExpression:       aws.String("#start = :start AND " + slot + " = :at AND " + sendsAre(a.Sends, values)),
			ExpressionAttributeNames:  map[string]string{"#start": "start"},
			ExpressionAttributeValues: values,
		})
		var not *types.ConditionalCheckFailedException
		if errors.As(err, &not) {
			continue
		}
		return err == nil, err
	}
	return false, fmt.Errorf("its sends at 10 changed each of the 3 times it was found")
}

func (d dynamo) current(ctx context.Context, id string) (*activity, error) {
	return d.read(ctx, id, true)
}

// 「[Opus 5.5] update makes one conditional change to the activity id: false where its condition did not hold.」
func (d dynamo) update(ctx context.Context, id, set, condition string, names map[string]string, values map[string]types.AttributeValue) (bool, error) {
	in := &dynamodb.UpdateItemInput{
		TableName:                 aws.String(d.table),
		Key:                       map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:          aws.String(set),
		ConditionExpression:       aws.String(condition),
		ExpressionAttributeValues: values,
	}
	if len(names) > 0 {
		in.ExpressionAttributeNames = names
	}
	_, err := d.db.UpdateItem(ctx, in)
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) queue(ctx context.Context, id, start, ticket string) (bool, error) {
	return d.update(ctx, id, "SET queued = :ticket", "#start = :start AND ended = :no", map[string]string{"#start": "start"},
		map[string]types.AttributeValue{
			":ticket": &types.AttributeValueMemberS{Value: ticket}, ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false},
		})
}

func (d dynamo) unqueue(ctx context.Context, id, ticket string) error {
	_, err := d.update(ctx, id, "REMOVE queued", "queued = :ticket", nil,
		map[string]types.AttributeValue{":ticket": &types.AttributeValueMemberS{Value: ticket}})
	return err
}

func (d dynamo) reserve(ctx context.Context, id, start, ticket string, latest, stale, now int64) (*activity, error) {
	got, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        aws.String(d.table),
		Key:              map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression: aws.String("REMOVE queued SET sending = :ticket, sending_at = :now"),
		ConditionExpression: aws.String("#start = :start AND ended = :no AND queued = :ticket" +
			" AND (attribute_not_exists(sending) OR sending = :none OR sending_at <= :stale)" +
			" AND (attribute_not_exists(#put) OR #put <= :latest) AND started <= :started" +
			" AND (attribute_not_exists(asked) OR asked = :none OR (attribute_exists(answered) AND answered <> :none))"),
		ExpressionAttributeNames: map[string]string{"#start": "start", "#put": "put"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":ticket": &types.AttributeValueMemberS{Value: ticket}, ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false}, ":none": &types.AttributeValueMemberS{Value: ""},
			":stale": number(stale), ":latest": number(latest), ":started": number(latest / 1000), ":now": number(now),
		},
		ReturnValues: types.ReturnValueAllNew,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a activity
	if err := attributevalue.UnmarshalMap(got.Attributes, &a); err != nil {
		return nil, fmt.Errorf("%s did not read back as taken: %w", id, err)
	}
	return &a, nil
}

func (d dynamo) unput(ctx context.Context, id, ticket string) error {
	_, err := d.update(ctx, id, "REMOVE sending", "sending = :ticket", nil,
		map[string]types.AttributeValue{":ticket": &types.AttributeValueMemberS{Value: ticket}})
	return err
}

func (d dynamo) fed(ctx context.Context, id, start, ticket, name string, state json.RawMessage, at int64) (bool, error) {
	return d.update(ctx, id, "SET #state = :state, #put = :at, fed = :name REMOVE sending", "#start = :start AND ended = :no AND sending = :ticket",
		map[string]string{"#start": "start", "#state": "state", "#put": "put"},
		map[string]types.AttributeValue{
			":state": &types.AttributeValueMemberB{Value: state}, ":at": number(at), ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false}, ":ticket": &types.AttributeValueMemberS{Value: ticket},
			":name": &types.AttributeValueMemberS{Value: name},
		})
}

// 「[Opus 5.5] is is the condition that the string attribute name holds said, "" being none.」
func is(name, key, said string, values map[string]types.AttributeValue) string {
	values[key] = &types.AttributeValueMemberS{Value: said}
	if said == "" {
		return "(attribute_not_exists(" + name + ") OR " + name + " = " + key + ")"
	}
	return name + " = " + key
}

func (d dynamo) reserveAsk(ctx context.Context, id, start, ticket, of string, read *activity, latest, stale, now int64) (*activity, error) {
	values := map[string]types.AttributeValue{
		":ticket": &types.AttributeValueMemberS{Value: ticket}, ":start": &types.AttributeValueMemberS{Value: start},
		":no": &types.AttributeValueMemberBOOL{Value: false}, ":none": &types.AttributeValueMemberS{Value: ""},
		":of":    &types.AttributeValueMemberS{Value: of},
		":stale": number(stale), ":latest": number(latest), ":started": number(latest / 1000), ":now": number(now),
	}
	got, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:        aws.String(d.table),
		Key:              map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression: aws.String("SET sending = :ticket, sending_at = :now"),
		ConditionExpression: aws.String("#start = :start AND ended = :no AND fed = :of AND fed <> :none" +
			" AND (attribute_not_exists(queued) OR queued = :none)" +
			" AND (attribute_not_exists(sending) OR sending = :none OR sending_at <= :stale)" +
			" AND (attribute_not_exists(#put) OR #put <= :latest) AND started <= :started" +
			" AND " + is("asked", ":asked", read.Asked, values) + " AND " + is("answered", ":answered", read.Answered, values)),
		ExpressionAttributeNames:  map[string]string{"#start": "start", "#put": "put"},
		ExpressionAttributeValues: values,
		ReturnValues:              types.ReturnValueAllNew,
	})
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var a activity
	if err := attributevalue.UnmarshalMap(got.Attributes, &a); err != nil {
		return nil, fmt.Errorf("%s did not read back as taken: %w", id, err)
	}
	return &a, nil
}

func (d dynamo) asked(ctx context.Context, id, start, ticket, proposal string, state json.RawMessage, at int64, followUp bool) (bool, error) {
	more := int64(0)
	if followUp {
		more = 1
	}
	return d.update(ctx, id,
		"SET #state = :state, #put = :at, asked = :proposal, asked_at = :at, answered = :none, fed = :none, followups = if_not_exists(followups, :zero) + :more REMOVE sending",
		"#start = :start AND ended = :no AND sending = :ticket",
		map[string]string{"#start": "start", "#state": "state", "#put": "put"},
		map[string]types.AttributeValue{
			":state": &types.AttributeValueMemberB{Value: state}, ":at": number(at), ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false}, ":ticket": &types.AttributeValueMemberS{Value: ticket},
			":proposal": &types.AttributeValueMemberS{Value: proposal}, ":none": &types.AttributeValueMemberS{Value: ""},
			":zero": number(0), ":more": number(more),
		})
}

func (d dynamo) answer(ctx context.Context, id, start, proposal, chose string, action json.RawMessage, closes, lapsed int64) (bool, error) {
	return d.update(ctx, id, "SET answered = :chose, answer = :action, closes = :closes",
		"#start = :start AND ended = :no AND asked = :proposal AND (attribute_not_exists(answered) OR answered = :none) AND (attribute_not_exists(ending) OR ending <= :lapsed)",
		map[string]string{"#start": "start"},
		map[string]types.AttributeValue{
			":chose": &types.AttributeValueMemberS{Value: chose}, ":action": &types.AttributeValueMemberB{Value: action},
			":closes": number(closes), ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false}, ":proposal": &types.AttributeValueMemberS{Value: proposal},
			":none": &types.AttributeValueMemberS{Value: ""}, ":lapsed": number(lapsed),
		})
}

func (d dynamo) addPress(ctx context.Context, id, start string, p press, until int64) (bool, error) {
	one, err := attributevalue.Marshal([]press{p})
	if err != nil {
		return false, err
	}
	return d.update(ctx, id, "SET presses = list_append(if_not_exists(presses, :empty), :one), pressed = :number, #expires = :until",
		"#start = :start AND ended = :no AND (attribute_not_exists(pressed) OR pressed < :number)",
		map[string]string{"#start": "start", "#expires": "expires"},
		map[string]types.AttributeValue{
			":one": one, ":empty": &types.AttributeValueMemberL{Value: []types.AttributeValue{}}, ":number": number(p.Number), ":until": number(until),
			":start": &types.AttributeValueMemberS{Value: start}, ":no": &types.AttributeValueMemberBOOL{Value: false},
		})
}

func (d dynamo) ending(ctx context.Context, id, start string, at int64) (bool, error) {
	return d.update(ctx, id, "SET ending = :at",
		"#start = :start AND ended = :no AND (attribute_not_exists(answered) OR answered = :none)",
		map[string]string{"#start": "start"},
		map[string]types.AttributeValue{
			":at": number(at), ":start": &types.AttributeValueMemberS{Value: start},
			":no": &types.AttributeValueMemberBOOL{Value: false}, ":none": &types.AttributeValueMemberS{Value: ""},
		})
}

func (d dynamo) unending(ctx context.Context, id, start string) error {
	_, err := d.update(ctx, id, "SET ending = :never", "#start = :start",
		map[string]string{"#start": "start"},
		map[string]types.AttributeValue{":never": number(0), ":start": &types.AttributeValueMemberS{Value: start}})
	return err
}
