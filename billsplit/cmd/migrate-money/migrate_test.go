package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// storedGroup returns a stored object in the old format with the given events.
func storedGroup(currency string, events ...string) []byte {
	return []byte(`{"name":"Trip","members":["alice","bob","carol"],"currency":"` + currency +
		`","events":[` + strings.Join(events, ",") + `]}`)
}

// legacyExpense returns an old-format expense paid by alice. extra is appended
// to the event object verbatim.
func legacyExpense(id, amount, splits, extra string) string {
	return `{"id":"` + id + `","type":"expense","createdAt":"2026-01-02T03:04:05Z","createdBy":"alice",` +
		`"description":"Dinner","amount":` + amount + `,"paidBy":"alice","splits":` + splits + extra + `}`
}

func convert(t *testing.T, raw []byte) (domain.Group, []balanceChange) {
	t.Helper()
	out, changes, legacy, err := convertGroup(raw)
	require.NoError(t, err)
	require.True(t, legacy)
	var g domain.Group
	require.NoError(t, json.Unmarshal(out, &g))
	return g, changes
}

func gbp(amount int64) money.Money { return money.New(amount, "GBP") }

func TestConvertGroup_Expense(t *testing.T) {
	g, changes := convert(t, storedGroup("GBP",
		legacyExpense("e1", "100", `{"alice":33.34,"bob":33.33,"carol":33.33}`, "")))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(10000), g.Events[0].Amount)
	assert.Equal(t, map[string]money.Money{"alice": gbp(3334), "bob": gbp(3333), "carol": gbp(3333)}, g.Events[0].Splits)
	assert.Empty(t, changes)
}

func TestConvertGroup_ConvertedExpenseWithLongDecimals(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		legacyExpense("e1", "33.333333", `{"alice":11.111111,"bob":11.111111,"carol":11.111111}`,
			`,"originalExpense":{"currency":"JPY","amount":6500}`)))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(3333), g.Events[0].Amount)
	assert.Equal(t, map[string]money.Money{"alice": gbp(1111), "bob": gbp(1111), "carol": gbp(1111)}, g.Events[0].Splits)
	require.NotNil(t, g.Events[0].OriginalExpense)
	assert.Equal(t, money.New(6500, "JPY"), *g.Events[0].OriginalExpense)
}

func TestConvertGroup_SplitTieGoesToFirstNameInOrder(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		legacyExpense("e1", "0.05", `{"bob":0.025,"alice":0.025}`, "")))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(5), g.Events[0].Amount)
	assert.Equal(t, map[string]money.Money{"alice": gbp(3), "bob": gbp(2)}, g.Events[0].Splits)
}

func TestConvertGroup_OriginalExpenseUsesItsOwnExponent(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		legacyExpense("e1", "3", `{"bob":3}`, `,"originalExpense":{"currency":"KWD","amount":1.234}`)))

	require.Len(t, g.Events, 1)
	require.NotNil(t, g.Events[0].OriginalExpense)
	assert.Equal(t, money.New(1234, "KWD"), *g.Events[0].OriginalExpense)
}

// The old format omitted a zero amount but still stored the splits as numbers.
func TestConvertGroup_ExpenseWithoutAmountInLegacyObject(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		legacyExpense("e1", "3", `{"bob":3}`, ""),
		`{"id":"e2","type":"expense","paidBy":"alice","splits":{"alice":0,"bob":0}}`))

	require.Len(t, g.Events, 2)
	assert.Equal(t, gbp(0), g.Events[1].Amount)
	assert.Equal(t, map[string]money.Money{"alice": gbp(0), "bob": gbp(0)}, g.Events[1].Splits)
}

func TestConvertGroup_AmountRoundingToZero(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP", legacyExpense("e1", "0.004", `{"bob":0.004}`, "")))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(0), g.Events[0].Amount)
	assert.Equal(t, map[string]money.Money{"bob": gbp(0)}, g.Events[0].Splits)
	_, err := domain.ComputeBalances(g)
	assert.NoError(t, err)
}

func TestConvertGroup_OnlyNumericSplitsIsLegacy(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		`{"id":"e1","type":"expense","paidBy":"alice","splits":{"alice":0,"bob":0}}`))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(0), g.Events[0].Amount)
	assert.Equal(t, map[string]money.Money{"alice": gbp(0), "bob": gbp(0)}, g.Events[0].Splits)
}

func TestConvertGroup_SettlementWithoutAmount(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		legacyExpense("e1", "3", `{"bob":3}`, ""),
		`{"id":"e2","type":"settlement","from":"bob","to":"alice"}`))

	require.Len(t, g.Events, 2)
	assert.Equal(t, gbp(0), g.Events[1].Amount)
}

// With no numeric value anywhere, the missing amount is the only sign that the
// object is in the old format.
func TestConvertGroup_OnlySettlementWithoutAmount(t *testing.T) {
	g, changes := convert(t, storedGroup("GBP", `{"id":"e1","type":"settlement","from":"bob","to":"alice"}`))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(0), g.Events[0].Amount)
	_, err := domain.ComputeBalances(g)
	assert.NoError(t, err)
	assert.Empty(t, changes)
}

func TestConvertGroup_InvalidGroupCurrencyIsAnError(t *testing.T) {
	cases := map[string][]byte{
		"legacy": storedGroup("eur", legacyExpense("e1", "3", `{"bob":3}`, "")),
		"converted": storedGroup("eur",
			legacyExpense("e1", `{"amount":300,"currency":"eur"}`, `{"bob":{"amount":300,"currency":"eur"}}`, "")),
		"no events": storedGroup("eur"),
	}
	for name, raw := range cases {
		_, _, _, err := convertGroup(raw)
		assert.ErrorContains(t, err, "invalid currency code", name)
	}
}

func TestConvertGroup_NumericAndObjectSplitsIsAnError(t *testing.T) {
	_, _, _, err := convertGroup(storedGroup("GBP",
		`{"id":"e1","type":"expense","paidBy":"alice","splits":{"bob":0}}`,
		`{"id":"e2","type":"expense","paidBy":"alice","splits":{"bob":{"amount":0,"currency":"GBP"}}}`))

	assert.Error(t, err)
}

func TestConvertGroup_Settlement(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		`{"id":"e3","type":"settlement","createdAt":"2026-01-02T03:04:05Z","createdBy":"bob","from":"bob","to":"alice","amount":12.5}`))

	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(1250), g.Events[0].Amount)
	assert.Equal(t, "bob", g.Events[0].From)
	assert.Equal(t, "alice", g.Events[0].To)
}

func TestConvertGroup_ReversalUnchanged(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP",
		legacyExpense("e1", "3", `{"bob":3}`, ""),
		`{"id":"e2","type":"reversal","createdAt":"2026-01-02T03:04:05Z","createdBy":"alice","reversedEventId":"e1"}`))

	require.Len(t, g.Events, 2)
	assert.Zero(t, g.Events[1].Amount)
	assert.Equal(t, "e1", g.Events[1].ReversedEventID)
}

func TestConvertGroup_ZeroDecimalGroup(t *testing.T) {
	g, _ := convert(t, storedGroup("JPY", legacyExpense("e1", "1000", `{"bob":1000}`, "")))

	require.Len(t, g.Events, 1)
	assert.Equal(t, money.New(1000, "JPY"), g.Events[0].Amount)
}

func TestConvertGroup_KeepsOtherFields(t *testing.T) {
	g, _ := convert(t, storedGroup("GBP", legacyExpense("e1", "3", `{"bob":3}`, "")))

	assert.Equal(t, "Trip", g.Name)
	assert.Equal(t, []string{"alice", "bob", "carol"}, g.Members)
	assert.Equal(t, "GBP", g.Currency)
	require.Len(t, g.Events, 1)
	e := g.Events[0]
	assert.Equal(t, "e1", e.ID)
	assert.Equal(t, domain.EventTypeExpense, e.Type)
	assert.Equal(t, time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), e.CreatedAt)
	assert.Equal(t, "alice", e.CreatedBy)
	assert.Equal(t, "Dinner", e.Description)
	assert.Equal(t, "alice", e.PaidBy)
}

func TestConvertGroup_ReportsBalanceChanges(t *testing.T) {
	_, changes := convert(t, storedGroup("GBP",
		legacyExpense("e1", "0.004", `{"bob":0.004}`, ""),
		legacyExpense("e2", "0.004", `{"bob":0.004}`, ""),
		legacyExpense("e3", "0.004", `{"bob":0.004}`, "")))

	assert.Equal(t, []balanceChange{
		{Member: "alice", Before: gbp(1), After: gbp(0)},
		{Member: "bob", Before: gbp(-1), After: gbp(0)},
	}, changes)
}

func TestConvertGroup_AlreadyMigrated(t *testing.T) {
	_, _, legacy, err := convertGroup(storedGroup("GBP",
		legacyExpense("e1", `{"amount":300,"currency":"GBP"}`, `{"bob":{"amount":300,"currency":"GBP"}}`, "")))

	require.NoError(t, err)
	assert.False(t, legacy)
}

func TestConvertGroup_NoEvents(t *testing.T) {
	_, _, legacy, err := convertGroup(storedGroup("GBP"))

	require.NoError(t, err)
	assert.False(t, legacy)
}

func TestConvertGroup_MixedFormatsIsAnError(t *testing.T) {
	_, _, _, err := convertGroup(mixedGroup())

	assert.Error(t, err)
}

func mixedGroup() []byte {
	return storedGroup("GBP",
		legacyExpense("e1", "3", `{"bob":3}`, ""),
		legacyExpense("e2", `{"amount":300,"currency":"GBP"}`, `{"bob":{"amount":300,"currency":"GBP"}}`, ""))
}

var testNow = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

const testPrefix = "backups/money-20261223T100000Z/"

var (
	testG1    = storedGroup("GBP", legacyExpense("e1", "100", `{"alice":50,"bob":50}`, ""))
	testG2    = storedGroup("GBP", legacyExpense("e1", "3", `{"bob":3}`, ""))
	testUsers = []byte(`{"users":[],"invites":[]}`)
)

func seedBucket(t *testing.T, g1, g2 []byte) (*s3.Client, string) {
	t.Helper()
	client, bucket := testutil.NewTestS3Client(t)
	for key, data := range map[string][]byte{"groups/g1.json": g1, "groups/g2.json": g2, "users.json": testUsers} {
		_, err := client.PutObject(context.Background(), &s3.PutObjectInput{
			Bucket: aws.String(bucket),
			Key:    aws.String(key),
			Body:   bytes.NewReader(data),
		})
		require.NoError(t, err)
	}
	return client, bucket
}

func getObject(t *testing.T, client *s3.Client, bucket, key string) (data []byte, etag string) {
	t.Helper()
	resp, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(bucket),
		Key:    aws.String(key),
	})
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err = io.ReadAll(resp.Body)
	require.NoError(t, err)
	return data, aws.ToString(resp.ETag)
}

func listKeys(t *testing.T, client *s3.Client, bucket, prefix string) []string {
	t.Helper()
	resp, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(prefix),
	})
	require.NoError(t, err)
	var keys []string
	for _, obj := range resp.Contents {
		keys = append(keys, aws.ToString(obj.Key))
	}
	return keys
}

func assertUnchanged(t *testing.T, client *s3.Client, bucket, key string, want []byte) {
	t.Helper()
	data, _ := getObject(t, client, bucket, key)
	assert.Equal(t, string(want), string(data), key)
}

func TestRun_BacksUpThenConverts(t *testing.T) {
	client, bucket := seedBucket(t, testG1, testG2)

	sum, err := run(context.Background(), client, bucket, options{}, testNow, io.Discard)

	require.NoError(t, err)
	assert.Equal(t, summary{backupPrefix: testPrefix, backedUp: 2, updated: 2}, sum)
	assert.ElementsMatch(t,
		[]string{testPrefix + "groups/g1.json", testPrefix + "groups/g2.json"},
		listKeys(t, client, bucket, "backups/"))
	assertUnchanged(t, client, bucket, testPrefix+"groups/g1.json", testG1)
	assertUnchanged(t, client, bucket, testPrefix+"groups/g2.json", testG2)
	assertUnchanged(t, client, bucket, "users.json", testUsers)

	data, _ := getObject(t, client, bucket, "groups/g1.json")
	var g domain.Group
	require.NoError(t, json.Unmarshal(data, &g))
	require.Len(t, g.Events, 1)
	assert.Equal(t, gbp(10000), g.Events[0].Amount)
	assert.Equal(t, map[string]money.Money{"alice": gbp(5000), "bob": gbp(5000)}, g.Events[0].Splits)
}

func TestRun_SecondRunSkips(t *testing.T) {
	client, bucket := seedBucket(t, testG1, testG2)
	_, err := run(context.Background(), client, bucket, options{}, testNow, io.Discard)
	require.NoError(t, err)
	_, before := getObject(t, client, bucket, "groups/g1.json")

	sum, err := run(context.Background(), client, bucket, options{}, testNow.Add(time.Minute), io.Discard)

	require.NoError(t, err)
	assert.Equal(t, 0, sum.updated)
	assert.Equal(t, 2, sum.skipped)
	_, after := getObject(t, client, bucket, "groups/g1.json")
	assert.Equal(t, before, after)
}

func TestRun_DryRunWritesNothing(t *testing.T) {
	client, bucket := seedBucket(t, testG1, testG2)
	var out bytes.Buffer

	sum, err := run(context.Background(), client, bucket, options{dryRun: true}, testNow, &out)

	require.NoError(t, err)
	assert.Equal(t, 0, sum.backedUp)
	assert.Equal(t, 2, sum.updated)
	assert.Empty(t, listKeys(t, client, bucket, "backups/"))
	assertUnchanged(t, client, bucket, "groups/g1.json", testG1)
	assertUnchanged(t, client, bucket, "groups/g2.json", testG2)
	assert.Contains(t, out.String(), "dry run")
	assert.Contains(t, out.String(), "groups/g1.json")
}

func TestRun_BackupOnly(t *testing.T) {
	client, bucket := seedBucket(t, testG1, testG2)

	sum, err := run(context.Background(), client, bucket, options{backupOnly: true}, testNow, io.Discard)

	require.NoError(t, err)
	assert.Equal(t, 2, sum.backedUp)
	assert.Equal(t, 0, sum.updated)
	assertUnchanged(t, client, bucket, "groups/g1.json", testG1)
	assertUnchanged(t, client, bucket, "groups/g2.json", testG2)
}

func TestRun_MixedFormatObjectIsNotWritten(t *testing.T) {
	client, bucket := seedBucket(t, testG1, mixedGroup())

	sum, err := run(context.Background(), client, bucket, options{}, testNow, io.Discard)

	require.ErrorContains(t, err, "groups/g2.json")
	assert.Equal(t, 1, sum.updated)
	assertUnchanged(t, client, bucket, "groups/g2.json", mixedGroup())
	assertUnchanged(t, client, bucket, testPrefix+"groups/g2.json", mixedGroup())
}

// A skipped object that the new server cannot read must be reported.
func TestRun_UnreadableConvertedObjectFails(t *testing.T) {
	wrongCurrency := storedGroup("GBP",
		legacyExpense("e1", `{"amount":300,"currency":"EUR"}`, `{"bob":{"amount":300,"currency":"EUR"}}`, ""))
	client, bucket := seedBucket(t, testG1, wrongCurrency)

	sum, err := run(context.Background(), client, bucket, options{}, testNow, io.Discard)

	require.ErrorContains(t, err, "groups/g2.json")
	assert.ErrorIs(t, err, money.ErrCurrencyMismatch)
	assert.Equal(t, 1, sum.updated)
	assert.Equal(t, 0, sum.skipped)
	assertUnchanged(t, client, bucket, "groups/g2.json", wrongCurrency)
}
