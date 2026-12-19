package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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
	set := "SET #state = :state, ended = :ended, urgent = :urgent, #put = :put, #settled = :put, fed = :fed"
	names := map[string]string{"#start": "start", "#state": "state", "#put": "put", "#settled": "settled", "#shown": "shown", "#answered": "answered"}
	values := map[string]types.AttributeValue{
		":state": state, ":ended": &types.AttributeValueMemberBOOL{Value: a.Ended}, ":urgent": urgent,
		":start": &types.AttributeValueMemberS{Value: a.Start}, ":put": number(a.Put), ":fed": boolean(a.Fed),
		":shown": str(a.Shown), ":unless": str(a.Unless),
	}
	// 「[Opus 5.5] The feed displayed last, by its name, or none: an unnamed feed displayed after a named one leaves」
	// 「[Opus 5.5] that name no longer displayed.」
	if a.Shown != "" {
		set += ", #shown = :shown"
	} else {
		set += " REMOVE #shown"
	}
	// 「[Opus 5.5] The same start: a start made since is never written over by one before it, and what is going never」
	// 「[Opus 5.5] over an end made meanwhile. A press is never written over, for settle does not write it.」
	condition := "#start = :start"
	if !a.Ended {
		condition += " AND ended = :no"
		values[":no"] = &types.AttributeValueMemberBOOL{Value: false}
	}
	// 「[Opus 5.5] An end said unanswered: never over an answer the proposal it names was given meanwhile.」
	if a.Unless != "" {
		condition += " AND (attribute_not_exists(#answered) OR #answered <> :unless)"
	}
	said := set + " " + condition
	_, err = d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: a.ID}},
		UpdateExpression: aws.String(set), ConditionExpression: aws.String(condition),
		ExpressionAttributeNames: says(said, names), ExpressionAttributeValues: says(said, values),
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

func str(v string) types.AttributeValue { return &types.AttributeValueMemberS{Value: v} }

func boolean(v bool) types.AttributeValue { return &types.AttributeValueMemberBOOL{Value: v} }

// 「[Opus 5.5] write makes one conditional UpdateItem of set and remove, giving DynamoDB only the names and values」
// 「[Opus 5.5] its expressions say, for it refuses one it is given and not said. false where the condition did not hold.」
func (d dynamo) write(ctx context.Context, id string, set, remove []string, condition string, names map[string]string, values map[string]types.AttributeValue) (bool, error) {
	expression := ""
	if len(set) > 0 {
		expression = "SET " + strings.Join(set, ", ")
	}
	if len(remove) > 0 {
		expression = strings.TrimSpace(expression + " REMOVE " + strings.Join(remove, ", "))
	}
	said := expression + " " + condition
	input := &dynamodb.UpdateItemInput{
		TableName: aws.String(d.table), Key: map[string]types.AttributeValue{"id": str(id)},
		UpdateExpression: aws.String(expression), ConditionExpression: aws.String(condition),
	}
	if kept := says(said, names); len(kept) > 0 {
		input.ExpressionAttributeNames = kept
	}
	if kept := says(said, values); len(kept) > 0 {
		input.ExpressionAttributeValues = kept
	}
	_, err := d.db.UpdateItem(ctx, input)
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

// 「[Opus 5.5] says keeps of given what said names, each as a whole word: :no is not said by :now.」
func says[V any](said string, given map[string]V) map[string]V {
	kept := map[string]V{}
	for key, value := range given {
		for at := 0; ; {
			found := strings.Index(said[at:], key)
			if found < 0 {
				break
			}
			end := at + found + len(key)
			if end == len(said) || !wordy(said[end]) {
				kept[key] = value
				break
			}
			at = end
		}
	}
	return kept
}

func wordy(c byte) bool {
	return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// 「[Opus 5.5] named are the attribute names the writes say, under DynamoDB's reserved words or not.」
var named = map[string]string{
	"#start": "start", "#put": "put", "#queued": "queued", "#proposal": "proposal", "#answered": "answered", "#shown": "shown",
	"#closing": "closing", "#settled": "settled",
}

func (d dynamo) begin(ctx context.Context, a *activity, was string) (bool, error) {
	item, err := attributevalue.MarshalMap(a)
	if err != nil {
		return false, err
	}
	input := &dynamodb.PutItemInput{TableName: aws.String(d.table), Item: item, ConditionExpression: aws.String("attribute_not_exists(id)")}
	if was != "" {
		input.ConditionExpression = aws.String("#start = :was")
		input.ExpressionAttributeNames = map[string]string{"#start": "start"}
		input.ExpressionAttributeValues = map[string]types.AttributeValue{":was": str(was)}
	}
	_, err = d.db.PutItem(ctx, input)
	var not *types.ConditionalCheckFailedException
	if errors.As(err, &not) {
		return false, nil
	}
	return err == nil, err
}

func (d dynamo) keepAnswer(ctx context.Context, id, phone, start, proposal string, action json.RawMessage, chose string, closes, now int64) (bool, error) {
	values := map[string]types.AttributeValue{
		":phone": str(phone), ":start": str(start), ":false": boolean(false), ":chose": str(chose), ":proposal": str(proposal),
		":answer": &types.AttributeValueMemberB{Value: action}, ":closes": number(closes), ":now": number(now),
	}
	// 「[Opus 5.5] The first press on the proposal asked, in its time, is its answer, and five minutes on it closes.」
	first, err := d.write(ctx, id, []string{"answer = :answer", "chose = :chose", "#answered = :proposal", "closes = :closes"}, nil,
		"phone = :phone AND #start = :start AND ended = :false AND #proposal = :proposal"+
			" AND (attribute_not_exists(#answered) OR #answered <> :proposal) AND (attribute_not_exists(closes) OR closes > :now)"+
			" AND attribute_not_exists(#closing)", named, values)
	if err != nil || first {
		return first, err
	}
	// 「[Opus 5.5] The same option pressed again on it, its answer lost on the way back: taken, and nothing changed.」
	return d.write(ctx, id, []string{"chose = :chose"}, nil,
		"phone = :phone AND #start = :start AND #answered = :proposal AND chose = :chose", named, values)
}

func (d dynamo) markSent(ctx context.Context, id, start string, at int64) error {
	_, err := d.db.UpdateItem(ctx, &dynamodb.UpdateItemInput{
		TableName:                aws.String(d.table),
		Key:                      map[string]types.AttributeValue{"id": &types.AttributeValueMemberS{Value: id}},
		UpdateExpression:         aws.String("SET sent = :sent, #put = :at, #settled = :at"),
		ConditionExpression:      aws.String("#start = :start"),
		ExpressionAttributeNames: map[string]string{"#start": "start", "#put": "put", "#settled": "settled"},
		ExpressionAttributeValues: map[string]types.AttributeValue{
			":sent": &types.AttributeValueMemberBOOL{Value: true}, ":start": &types.AttributeValueMemberS{Value: start}, ":at": number(at),
		},
	})
	return err
}

func (d dynamo) queue(ctx context.Context, id, start, mine string, at int64) (bool, error) {
	return d.write(ctx, id, []string{"#queued = :mine", "queued_at = :at"}, nil, "#start = :start AND ended = :false", named,
		map[string]types.AttributeValue{":mine": str(mine), ":at": number(at), ":start": str(start), ":false": boolean(false)})
}

func (d dynamo) dequeue(ctx context.Context, id, start, mine string) error {
	_, err := d.write(ctx, id, nil, []string{"#queued", "queued_at"}, "#start = :start AND #queued = :mine", named,
		map[string]types.AttributeValue{":mine": str(mine), ":start": str(start)})
	return err
}

func (d dynamo) reserve(ctx context.Context, id, start string, r reservation) (bool, error) {
	set := []string{"#put = :at"}
	condition := "#start = :start AND ended = :false AND (attribute_not_exists(closes) OR closes > :now)"
	if r.Seen == 0 {
		condition += " AND attribute_not_exists(#put)"
	} else {
		condition += " AND #put = :seen"
	}
	if r.Mine != "" {
		condition += " AND #queued = :mine"
	}
	if r.Proposal != "" {
		set = append(set, "fed = :false", "#proposal = :proposal")
		condition += " AND fed = :true AND (attribute_not_exists(#queued) OR queued_at <= :stale)"
		if r.Prior == "" {
			condition += " AND attribute_not_exists(#proposal)"
		} else {
			condition += " AND #proposal = :prior"
		}
		if r.FollowsUp {
			set = append(set, "stalls = :next")
			condition += " AND (attribute_not_exists(stalls) OR stalls = :was)"
		}
	}
	return d.write(ctx, id, set, []string{"#queued", "queued_at", "#settled"}, condition, named, map[string]types.AttributeValue{
		":at": number(r.At), ":seen": number(r.Seen), ":now": number(r.Now), ":start": str(start), ":mine": str(r.Mine),
		":false": boolean(false), ":true": boolean(true), ":proposal": str(r.Proposal), ":prior": str(r.Prior),
		":next": number(int64(r.Stalls + 1)), ":was": number(int64(r.Stalls)), ":stale": number(r.At - queueLives.Milliseconds()),
	})
}

func (d dynamo) closeUnless(ctx context.Context, id, start, proposal string, at int64) (bool, error) {
	return d.write(ctx, id, []string{"closes = :at", "#closing = :proposal"}, nil,
		"#start = :start AND ended = :false AND #proposal = :proposal AND (attribute_not_exists(#answered) OR #answered <> :proposal)", named,
		map[string]types.AttributeValue{":at": number(at), ":start": str(start), ":false": boolean(false), ":proposal": str(proposal)})
}

func (d dynamo) claim(ctx context.Context, id, start string, before, now int64) (bool, error) {
	return d.write(ctx, id, []string{"#closing = :overdue"}, nil,
		"#start = :start AND ended = :false AND (started <= :before OR (attribute_exists(closes) AND closes <= :now))", named,
		map[string]types.AttributeValue{":overdue": str("overdue"), ":start": str(start), ":false": boolean(false), ":before": number(before), ":now": number(now)})
}

func (d dynamo) unput(ctx context.Context, id, start string, r reservation) error {
	var set, remove []string
	if r.Seen == 0 {
		remove = append(remove, "#put")
	} else {
		set = append(set, "#put = :seen")
	}
	if r.Settled == 0 {
		remove = append(remove, "#settled")
	} else {
		set = append(set, "#settled = :settled")
	}
	if r.Proposal != "" {
		set = append(set, "fed = :true")
		if r.Prior == "" {
			remove = append(remove, "#proposal")
		} else {
			set = append(set, "#proposal = :prior")
		}
		if r.FollowsUp && r.Stalls == 0 {
			remove = append(remove, "stalls")
		} else if r.FollowsUp {
			set = append(set, "stalls = :was")
		}
	}
	condition := "#start = :start AND #put = :at"
	if r.Proposal != "" {
		// 「[Opus 5.5] Answered on the phone, the proposal was displayed whatever Apple said back: it stands.」
		condition += " AND (attribute_not_exists(#answered) OR #answered <> :proposal)"
	}
	_, err := d.write(ctx, id, set, remove, condition, named, map[string]types.AttributeValue{
		":seen": number(r.Seen), ":at": number(r.At), ":start": str(start), ":true": boolean(true), ":prior": str(r.Prior),
		":was": number(int64(r.Stalls)), ":proposal": str(r.Proposal), ":settled": number(r.Settled),
	})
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
