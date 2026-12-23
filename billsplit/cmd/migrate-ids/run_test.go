package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

const testBackup = "backups/20261223T100000Z/"

// put writes v to key. A []byte is written as it is, other values as JSON.
func put(t *testing.T, client *s3.Client, bucket, key string, v any) {
	t.Helper()
	data, ok := v.([]byte)
	if !ok {
		var err error
		data, err = json.Marshal(v)
		require.NoError(t, err)
	}
	_, err := client.PutObject(context.Background(), &s3.PutObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key), Body: bytes.NewReader(data),
	})
	require.NoError(t, err)
}

// get reads key into v. A *[]byte gets the raw body, other values are decoded from JSON.
func get(t *testing.T, client *s3.Client, bucket, key string, v any) {
	t.Helper()
	resp, err := client.GetObject(context.Background(), &s3.GetObjectInput{
		Bucket: aws.String(bucket), Key: aws.String(key),
	})
	require.NoError(t, err)
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	if raw, ok := v.(*[]byte); ok {
		*raw = data
		return
	}
	require.NoError(t, json.Unmarshal(data, v))
}

func raw(t *testing.T, client *s3.Client, bucket, key string) []byte {
	t.Helper()
	var data []byte
	get(t, client, bucket, key, &data)
	return data
}

func keys(t *testing.T, client *s3.Client, bucket, prefix string) []string {
	t.Helper()
	resp, err := client.ListObjectsV2(context.Background(), &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket), Prefix: aws.String(prefix),
	})
	require.NoError(t, err)
	var out []string
	for _, o := range resp.Contents {
		out = append(out, aws.ToString(o.Key))
	}
	return out
}

// seed writes data in the old, username keyed, format.
func seed(t *testing.T, client *s3.Client, bucket string) {
	t.Helper()
	put(t, client, bucket, "users.json", domain.UsersData{Users: []domain.User{
		{Username: "alice", GroupIDs: []string{"g1"}},
		{Username: "bob", GroupIDs: []string{"g1"}},
	}})
	put(t, client, bucket, "groups/g1.json", sampleGroup())
	put(t, client, bucket, "groups/orphan.json", domain.Group{Name: "Orphan", Currency: "EUR", Members: []string{"bob"}})
}

func testOptions() options {
	n := 0
	return options{
		Now: func() time.Time { return time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC) },
		NewID: func() string {
			n++
			return fmt.Sprintf("id-%d", n)
		},
	}
}

func setup(t *testing.T) (*s3.Client, string) {
	t.Helper()
	client, bucket := testutil.NewTestS3Client(t)
	seed(t, client, bucket)
	return client, bucket
}

func TestRun_MigratesAndBacksUp(t *testing.T) {
	client, bucket := setup(t)
	users := raw(t, client, bucket, "users.json")
	group := raw(t, client, bucket, "groups/g1.json")
	opts := testOptions()
	opts.BackupDir = t.TempDir()
	var out bytes.Buffer

	require.NoError(t, run(context.Background(), client, bucket, opts, &out))

	var ud domain.UsersData
	get(t, client, bucket, "users.json", &ud)
	require.Len(t, ud.Users, 2)
	ids := map[string]string{}
	for _, u := range ud.Users {
		assert.NotEmpty(t, u.ID)
		assert.Equal(t, []string{"g1"}, u.GroupIDs)
		ids[u.Username] = u.ID
	}

	var g1, orphan domain.Group
	get(t, client, bucket, "groups/g1.json", &g1)
	get(t, client, bucket, "groups/orphan.json", &orphan)
	assert.Equal(t, []string{ids["alice"], ids["bob"]}, g1.Members)
	assert.Equal(t, []string{ids["bob"]}, orphan.Members)

	assert.Equal(t, users, raw(t, client, bucket, testBackup+"users.json"))
	assert.Equal(t, group, raw(t, client, bucket, testBackup+"groups/g1.json"))
	var stored map[string]string
	get(t, client, bucket, testBackup+"id-map.json", &stored)
	assert.Equal(t, ids, stored)

	local, err := os.ReadFile(filepath.Join(opts.BackupDir, "20261223T100000Z", "groups", "g1.json"))
	require.NoError(t, err)
	assert.Equal(t, group, local)
	assert.Contains(t, out.String(), "20261223T100000Z")
}

func TestRun_DryRunWritesNothing(t *testing.T) {
	client, bucket := setup(t)
	before := keys(t, client, bucket, "")
	users := raw(t, client, bucket, "users.json")
	opts := testOptions()
	opts.DryRun = true
	var out bytes.Buffer

	require.NoError(t, run(context.Background(), client, bucket, opts, &out))

	assert.Equal(t, before, keys(t, client, bucket, ""))
	assert.Equal(t, users, raw(t, client, bucket, "users.json"))
	assert.Contains(t, out.String(), "alice")
}

func TestRun_SecondRunWritesNothing(t *testing.T) {
	client, bucket := setup(t)
	require.NoError(t, run(context.Background(), client, bucket, testOptions(), io.Discard))
	backups := keys(t, client, bucket, "backups/")
	opts := testOptions()
	// A later time, so that a second backup would be visible.
	opts.Now = func() time.Time { return time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC) }
	var out bytes.Buffer

	require.NoError(t, run(context.Background(), client, bucket, opts, &out))

	assert.Contains(t, out.String(), "already migrated")
	assert.Equal(t, backups, keys(t, client, bucket, "backups/"))
}

func TestRun_UnknownUsernameWritesNoData(t *testing.T) {
	client, bucket := setup(t)
	put(t, client, bucket, "groups/zzz.json", domain.Group{Members: []string{"carol"}})
	users := raw(t, client, bucket, "users.json")
	group := raw(t, client, bucket, "groups/g1.json")

	err := run(context.Background(), client, bucket, testOptions(), io.Discard)

	require.ErrorContains(t, err, "groups/zzz.json")
	require.ErrorContains(t, err, `unknown user "carol"`)
	assert.Equal(t, users, raw(t, client, bucket, "users.json"))
	assert.Equal(t, group, raw(t, client, bucket, "groups/g1.json"))
	assert.Empty(t, keys(t, client, bucket, "backups/"))
}

func TestRun_CorruptGroupWritesNoData(t *testing.T) {
	client, bucket := setup(t)
	put(t, client, bucket, "groups/zzz.json", []byte("{"))
	users := raw(t, client, bucket, "users.json")
	group := raw(t, client, bucket, "groups/g1.json")

	err := run(context.Background(), client, bucket, testOptions(), io.Discard)

	require.ErrorContains(t, err, "groups/zzz.json")
	assert.Equal(t, users, raw(t, client, bucket, "users.json"))
	assert.Equal(t, group, raw(t, client, bucket, "groups/g1.json"))
}

// A group that migrate-money did not convert still has decimal amounts.
func TestRun_UnconvertedMoneyWritesNoData(t *testing.T) {
	client, bucket := setup(t)
	put(t, client, bucket, "groups/zzz.json", []byte(`{"name":"Old","currency":"EUR","members":["alice","bob"],
		"events":[{"id":"e1","type":"expense","createdBy":"alice","paidBy":"alice","amount":10.5,"splits":{"alice":4.5,"bob":6}}]}`))
	users := raw(t, client, bucket, "users.json")
	group := raw(t, client, bucket, "groups/g1.json")

	err := run(context.Background(), client, bucket, testOptions(), io.Discard)

	require.ErrorContains(t, err, "groups/zzz.json")
	assert.Equal(t, users, raw(t, client, bucket, "users.json"))
	assert.Equal(t, group, raw(t, client, bucket, "groups/g1.json"))
	assert.Empty(t, keys(t, client, bucket, "backups/"))
}

func TestRun_ResumeUsesStoredIDMap(t *testing.T) {
	client, bucket := setup(t)
	stored := map[string]string{"alice": "fixed-a", "bob": "fixed-b"}
	put(t, client, bucket, "backups/T1/id-map.json", stored)
	// The state after a failed first run: one group is already migrated.
	migrated, err := migrateGroup(sampleGroup(), stored)
	require.NoError(t, err)
	put(t, client, bucket, "groups/g1.json", migrated)
	opts := testOptions()
	opts.Resume = "T1"

	require.NoError(t, run(context.Background(), client, bucket, opts, io.Discard))

	var ud domain.UsersData
	get(t, client, bucket, "users.json", &ud)
	require.Len(t, ud.Users, 2)
	assert.Equal(t, "fixed-a", ud.Users[0].ID)
	assert.Equal(t, "fixed-b", ud.Users[1].ID)
	var orphan domain.Group
	get(t, client, bucket, "groups/orphan.json", &orphan)
	assert.Equal(t, []string{"fixed-b"}, orphan.Members)
	assert.Equal(t, []string{"backups/T1/id-map.json"}, keys(t, client, bucket, "backups/"))
}

func TestRun_ResumeWithoutIDMapFails(t *testing.T) {
	client, bucket := setup(t)
	users := raw(t, client, bucket, "users.json")
	opts := testOptions()
	opts.Resume = "missing"

	err := run(context.Background(), client, bucket, opts, io.Discard)

	require.ErrorContains(t, err, "backups/missing/id-map.json")
	assert.Equal(t, users, raw(t, client, bucket, "users.json"))
}

// The app services must be able to use the data that run writes.
func TestRun_MigratedDataWorksWithServices(t *testing.T) {
	ctx := context.Background()
	client, bucket := testutil.NewTestS3Client(t)
	put(t, client, bucket, "users.json", domain.UsersData{Users: []domain.User{
		{Username: "alice", GoogleSub: "sub-alice", GroupIDs: []string{"g1"}},
		{Username: "bob", GoogleSub: "sub-bob", GroupIDs: []string{"g1"}},
	}})
	put(t, client, bucket, "groups/g1.json", domain.Group{
		Name: "Trip", Currency: "EUR", Members: []string{"alice", "bob"},
		Events: []domain.Event{
			{ID: "e1", Type: domain.EventTypeExpense, CreatedBy: "alice", PaidBy: "alice", Amount: eur(1000),
				Splits: map[string]money.Money{"alice": eur(400), "bob": eur(600)}},
		},
	})

	require.NoError(t, run(ctx, client, bucket, testOptions(), io.Discard))

	var ud domain.UsersData
	get(t, client, bucket, "users.json", &ud)
	require.Len(t, ud.Users, 2)
	aliceID, bobID := ud.Users[0].ID, ud.Users[1].ID

	st := store.NewS3Store(client, bucket)
	logger := zaptest.NewLogger(t)
	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "test-secret", time.Hour, logger)
	groups := service.NewGroupService(st, logger)
	expenses := service.NewExpenseService(st, logger)

	for token, id := range map[string]string{"alice": aliceID, "bob": bobID} {
		sess, err := auth.LoginWithGoogle(ctx, token)
		require.NoError(t, err)
		assert.Equal(t, id, sess.Claims.UserID)
	}

	list, err := groups.ListGroups(ctx, aliceID)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "g1", list[0].ID)
	assert.Equal(t, eur(600), list[0].NetBalance)

	detail, err := groups.GetGroup(ctx, "g1")
	require.NoError(t, err)
	assert.Equal(t, []domain.Member{{ID: aliceID, Username: "alice"}, {ID: bobID, Username: "bob"}}, detail.Members)
	assert.Equal(t, map[string]money.Money{aliceID: eur(600), bobID: eur(-600)}, detail.Balances)

	_, err = expenses.AddExpense(ctx, "g1", bobID, "Taxi", bobID, eur(600), map[string]money.Money{aliceID: eur(600)}, nil)
	require.NoError(t, err)

	detail, err = groups.GetGroup(ctx, "g1")
	require.NoError(t, err)
	assert.Equal(t, map[string]money.Money{aliceID: eur(0), bobID: eur(0)}, detail.Balances)
	require.NoError(t, groups.DeleteGroup(ctx, "g1"))
}
