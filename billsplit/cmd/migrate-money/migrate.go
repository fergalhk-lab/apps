// billsplit/cmd/migrate-money/migrate.go
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	localstore "github.com/fergalhk-lab/apps/billsplit/internal/store"
)

type options struct{ dryRun, backupOnly bool }

type summary struct {
	backupPrefix               string
	backedUp, updated, skipped int
}

type balanceChange struct {
	Member        string
	Before, After money.Money // Before = old float balance through money.FromFloat
}

// legacyGroup and legacyEvent decode a stored object in either format. Their
// money fields shadow those of the embedded domain types.
type legacyGroup struct {
	domain.Group
	Events []legacyEvent `json:"events"`
}

type legacyEvent struct {
	domain.Event
	Amount          json.RawMessage            `json:"amount"`
	Splits          map[string]json.RawMessage `json:"splits"`
	OriginalExpense *struct {
		Currency string          `json:"currency"`
		Amount   json.RawMessage `json:"amount"`
	} `json:"originalExpense"`
}

// floatEvent holds the amounts of one event as the old format stored them.
type floatEvent struct {
	domain.Event
	amount float64
	splits map[string]float64
}

// convertGroup converts one stored object. legacy is false if no event has a
// numeric amount or split, and no expense or settlement lacks an amount.
func convertGroup(raw []byte) (out []byte, changes []balanceChange, legacy bool, err error) {
	var old legacyGroup
	if err := json.Unmarshal(raw, &old); err != nil {
		return nil, nil, false, fmt.Errorf("decode group: %w", err)
	}
	if err := money.New(0, old.Currency).Validate(); err != nil {
		return nil, nil, false, fmt.Errorf("group currency: %w", err)
	}

	var numeric, object bool
	mark := func(value json.RawMessage) {
		switch {
		case len(value) == 0:
		case value[0] == '{':
			object = true
		default:
			numeric = true
		}
	}
	for _, e := range old.Events {
		mark(e.Amount)
		// The old format omitted a zero amount; the new one always writes it.
		if len(e.Amount) == 0 && (e.Type == domain.EventTypeExpense || e.Type == domain.EventTypeSettlement) {
			numeric = true
		}
		for _, split := range e.Splits {
			mark(split)
		}
	}
	if !numeric {
		return nil, nil, false, nil
	}
	if object {
		return nil, nil, false, errors.New("object mixes old and new amount formats")
	}

	group := old.Group
	group.Events = make([]domain.Event, len(old.Events))
	floats := make([]floatEvent, len(old.Events))
	for i, e := range old.Events {
		group.Events[i], floats[i], err = convertEvent(e, group.Currency)
		if err != nil {
			return nil, nil, false, fmt.Errorf("event %s: %w", e.ID, err)
		}
	}

	changes, err = balanceChanges(group, floats)
	if err != nil {
		return nil, nil, false, err
	}
	out, err = json.Marshal(group)
	if err != nil {
		return nil, nil, false, fmt.Errorf("encode group: %w", err)
	}
	return out, changes, true, nil
}

func convertEvent(e legacyEvent, currency string) (domain.Event, floatEvent, error) {
	event := e.Event
	old := floatEvent{Event: e.Event, splits: make(map[string]float64, len(e.Splits))}
	fail := func(err error) (domain.Event, floatEvent, error) {
		return domain.Event{}, floatEvent{}, err
	}

	// The old format omitted a zero amount, so an absent one stays zero.
	if len(e.Amount) > 0 {
		if err := json.Unmarshal(e.Amount, &old.amount); err != nil {
			return fail(fmt.Errorf("amount: %w", err))
		}
	}
	for member, value := range e.Splits {
		var split float64
		if err := json.Unmarshal(value, &split); err != nil {
			return fail(fmt.Errorf("split of %q: %w", member, err))
		}
		old.splits[member] = split
	}

	if e.Type == domain.EventTypeExpense || e.Type == domain.EventTypeSettlement {
		amount, err := money.FromFloat(old.amount, currency)
		if err != nil {
			return fail(err)
		}
		event.Amount = amount
	}
	if e.Type == domain.EventTypeExpense && len(old.splits) > 0 {
		splits, err := allocateSplits(event.Amount, old.splits)
		if err != nil {
			return fail(err)
		}
		event.Splits = splits
	}

	if e.OriginalExpense != nil {
		var major float64
		if err := json.Unmarshal(e.OriginalExpense.Amount, &major); err != nil {
			return fail(fmt.Errorf("original amount: %w", err))
		}
		original, err := money.FromFloat(major, e.OriginalExpense.Currency)
		if err != nil {
			return fail(err)
		}
		event.OriginalExpense = &original
	}
	return event, old, nil
}

// allocateSplits divides total between the members in proportion to their old
// splits. Ties go to the first member in name order.
func allocateSplits(total money.Money, old map[string]float64) (map[string]money.Money, error) {
	members := slices.Sorted(maps.Keys(old))
	weights := make([]float64, len(members))
	for i, member := range members {
		weights[i] = old[member]
	}

	parts := make([]money.Money, len(members))
	if slices.ContainsFunc(weights, func(w float64) bool { return w != 0 }) {
		var err error
		if parts, err = money.Allocate(total, weights); err != nil {
			return nil, err
		}
	} else {
		for i := range parts {
			parts[i] = money.New(0, total.Currency)
		}
	}

	splits := make(map[string]money.Money, len(members))
	for i, member := range members {
		splits[member] = parts[i]
	}
	return splits, nil
}

// balanceChanges returns the members whose balance differs between the old
// float rules applied to the old events and the new rules applied to group.
func balanceChanges(group domain.Group, old []floatEvent) ([]balanceChange, error) {
	after, err := domain.ComputeBalances(group)
	if err != nil {
		return nil, fmt.Errorf("new balances: %w", err)
	}
	before := floatBalances(group.Members, old)

	var changes []balanceChange
	for _, member := range slices.Sorted(maps.Keys(after)) {
		was, err := money.FromFloat(before[member], group.Currency)
		if err != nil {
			return nil, fmt.Errorf("old balance of %q: %w", member, err)
		}
		if was != after[member] {
			changes = append(changes, balanceChange{Member: member, Before: was, After: after[member]})
		}
	}
	return changes, nil
}

// floatBalances replays events as the old float ComputeBalances did.
func floatBalances(members []string, events []floatEvent) map[string]float64 {
	balances := make(map[string]float64, len(members))
	for _, m := range members {
		balances[m] = 0
	}

	expenses := make(map[string]floatEvent, len(events))
	for _, e := range events {
		if e.Type == domain.EventTypeExpense {
			expenses[e.ID] = e
		}
	}

	// sign is 1 to apply an expense and -1 to reverse it.
	applyExpense := func(e floatEvent, sign float64) {
		balances[e.PaidBy] += sign * e.amount
		for member, split := range e.splits {
			balances[member] -= sign * split
		}
	}

	for _, e := range events {
		switch e.Type {
		case domain.EventTypeExpense:
			applyExpense(e, 1)
		case domain.EventTypeReversal:
			if orig, ok := expenses[e.ReversedEventID]; ok {
				applyExpense(orig, -1)
			}
		case domain.EventTypeSettlement:
			balances[e.From] += e.amount
			balances[e.To] -= e.amount
		}
	}
	return balances
}

// groupKeys returns the keys of all stored group objects.
func groupKeys(ctx context.Context, client *s3.Client, bucket string) ([]string, error) {
	pages := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String("groups/"),
	})
	var keys []string
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("list groups: %w", err)
		}
		for _, obj := range page.Contents {
			if key := aws.ToString(obj.Key); strings.HasSuffix(key, ".json") {
				keys = append(keys, key)
			}
		}
	}
	return keys, nil
}

// backup copies every group object to prefix + key and returns the number copied.
func backup(ctx context.Context, client *s3.Client, bucket, prefix string) (int, error) {
	keys, err := groupKeys(ctx, client, bucket)
	if err != nil {
		return 0, err
	}
	for i, key := range keys {
		source := url.URL{Path: bucket + "/" + key}
		if _, err := client.CopyObject(ctx, &s3.CopyObjectInput{
			Bucket:     aws.String(bucket),
			Key:        aws.String(prefix + key),
			CopySource: aws.String(source.EscapedPath()),
		}); err != nil {
			return i, fmt.Errorf("back up %s: %w", key, err)
		}
	}
	return len(keys), nil
}

func run(ctx context.Context, client *s3.Client, bucket string, opts options, now time.Time, out io.Writer) (summary, error) {
	var sum summary
	if !opts.dryRun {
		sum.backupPrefix = "backups/money-" + now.UTC().Format("20060102T150405Z") + "/"
		n, err := backup(ctx, client, bucket, sum.backupPrefix)
		sum.backedUp = n
		if err != nil {
			return sum, err
		}
		fmt.Fprintf(out, "backup written to %s\n", sum.backupPrefix)
	}

	var failures []error
	if !opts.backupOnly {
		keys, err := groupKeys(ctx, client, bucket)
		if err != nil {
			return sum, err
		}
		st := localstore.NewS3Store(client, bucket)
		for _, key := range keys {
			legacy, err := migrateObject(ctx, st, key, opts.dryRun, out)
			switch {
			case err != nil:
				fmt.Fprintf(out, "%s: FAILED: %v\n", key, err)
				failures = append(failures, fmt.Errorf("%s: %w", key, err))
			case legacy:
				sum.updated++
			default:
				sum.skipped++
			}
		}
	}

	prefix := ""
	if opts.dryRun {
		prefix = "dry run: "
	}
	fmt.Fprintf(out, "%sbacked up %d, updated %d, skipped %d, failed %d\n",
		prefix, sum.backedUp, sum.updated, sum.skipped, len(failures))
	return sum, errors.Join(failures...)
}

// checkReadable reports whether the new server can read a stored object.
func checkReadable(data []byte) error {
	var g domain.Group
	if err := json.Unmarshal(data, &g); err != nil {
		return fmt.Errorf("unreadable by the new version: %w", err)
	}
	if _, err := domain.ComputeBalances(g); err != nil {
		return fmt.Errorf("unreadable by the new version: %w", err)
	}
	return nil
}

// migrateObject converts the object at key, writing it back unless dryRun.
// legacy reports whether the object was in the old format.
func migrateObject(ctx context.Context, st *localstore.S3Store, key string, dryRun bool, out io.Writer) (legacy bool, err error) {
	raw, etag, err := st.ReadObject(ctx, key)
	if err != nil {
		return false, err
	}
	converted, changes, legacy, err := convertGroup(raw)
	if err != nil {
		return false, err
	}
	final := raw
	if legacy {
		final = converted
	}
	if err := checkReadable(final); err != nil {
		return false, err
	}
	if !legacy {
		return false, nil
	}

	fmt.Fprintf(out, "%s: %d balance change(s)\n", key, len(changes))
	for _, c := range changes {
		fmt.Fprintf(out, "  %s: %s -> %s\n", c.Member, c.Before, c.After)
	}

	if !dryRun {
		if err := st.WriteObject(ctx, key, converted, etag); err != nil {
			return false, err
		}
	}
	return true, nil
}
