package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	localstore "github.com/fergalhk-lab/apps/billsplit/internal/store"
)

const (
	usersKey     = "users.json"
	groupsPrefix = "groups/"
)

type options struct {
	DryRun    bool
	BackupDir string
	Resume    string
	Now       func() time.Time
	NewID     func() string
}

type object struct {
	key  string
	data []byte
}

// run moves the stored data from username keys to user ID keys. It reads and
// transforms all objects before the first write, writes the backup before the
// first data write, and writes users.json last. The app must be stopped.
func run(ctx context.Context, client *s3.Client, bucket string, opts options, out io.Writer) error {
	st := localstore.NewS3Store(client, bucket)

	usersData, err := read(ctx, st, usersKey)
	if err != nil {
		return err
	}
	var users domain.UsersData
	if err := json.Unmarshal(usersData, &users); err != nil {
		return fmt.Errorf("decode %s: %w", usersKey, err)
	}
	if migrated(users) {
		fmt.Fprintln(out, "already migrated")
		return nil
	}

	groups, err := readGroups(ctx, client, bucket, st)
	if err != nil {
		return err
	}

	var resume map[string]string
	if opts.Resume != "" {
		key := idMapKey(opts.Resume)
		data, err := read(ctx, st, key)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &resume); err != nil {
			return fmt.Errorf("decode %s: %w", key, err)
		}
	}

	idMap, err := assignIDs(users.Users, resume, opts.NewID)
	if err != nil {
		return fmt.Errorf("%s: %w", usersKey, err)
	}
	newGroups := make([]object, len(groups))
	for i, o := range groups {
		var g domain.Group
		if err := json.Unmarshal(o.data, &g); err != nil {
			return fmt.Errorf("decode %s: %w", o.key, err)
		}
		g, err := migrateGroup(g, idMap)
		if err != nil {
			return fmt.Errorf("migrate %s: %w", o.key, err)
		}
		if newGroups[i], err = encode(o.key, g); err != nil {
			return err
		}
	}
	newUsers, err := encode(usersKey, migrateUsers(users, idMap))
	if err != nil {
		return err
	}

	if opts.DryRun {
		fmt.Fprintf(out, "users: %d\ngroups: %d\n", len(users.Users), len(groups))
		for _, u := range users.Users {
			fmt.Fprintf(out, "%s %s\n", u.Username, idMap[u.Username])
		}
		return nil
	}

	// A resumed run keeps the backup of the first run: the objects read now
	// can be partly migrated.
	if opts.Resume == "" {
		timestamp := opts.Now().UTC().Format("20060102T150405Z")
		originals := append([]object{{usersKey, usersData}}, groups...)
		if err := backup(ctx, st, timestamp, opts.BackupDir, originals, idMap); err != nil {
			return fmt.Errorf("backup: %w", err)
		}
		fmt.Fprintf(out, "backup timestamp: %s\n", timestamp)
	}

	for _, o := range append(newGroups, newUsers) {
		if err := st.ForceWriteObject(ctx, o.key, o.data); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "migrated %d users and %d groups\n", len(users.Users), len(groups))
	return nil
}

// migrated reports whether each user already has an ID. users.json is written
// last, so this is true only after a complete run.
func migrated(users domain.UsersData) bool {
	for _, u := range users.Users {
		if u.ID == "" {
			return false
		}
	}
	return len(users.Users) > 0
}

func read(ctx context.Context, st *localstore.S3Store, key string) ([]byte, error) {
	data, _, err := st.ReadObject(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", key, err)
	}
	return data, nil
}

// readGroups reads every group object, including groups that no user references.
func readGroups(ctx context.Context, client *s3.Client, bucket string, st *localstore.S3Store) ([]object, error) {
	var groups []object
	pages := s3.NewListObjectsV2Paginator(client, &s3.ListObjectsV2Input{
		Bucket: aws.String(bucket),
		Prefix: aws.String(groupsPrefix),
	})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, fmt.Errorf("s3 list %s: %w", groupsPrefix, err)
		}
		for _, o := range page.Contents {
			key := aws.ToString(o.Key)
			data, err := read(ctx, st, key)
			if err != nil {
				return nil, err
			}
			groups = append(groups, object{key, data})
		}
	}
	return groups, nil
}

func encode(key string, v any) (object, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return object{}, fmt.Errorf("encode %s: %w", key, err)
	}
	return object{key, data}, nil
}

func idMapKey(timestamp string) string {
	return "backups/" + timestamp + "/id-map.json"
}

// backup copies the original objects to the bucket, and to dir if it is set.
// The ID map is written after them, so a resume is possible only if the backup
// is complete.
func backup(ctx context.Context, st *localstore.S3Store, timestamp, dir string, originals []object, idMap map[string]string) error {
	for _, o := range originals {
		if err := st.ForceWriteObject(ctx, "backups/"+timestamp+"/"+o.key, o.data); err != nil {
			return err
		}
		if dir == "" {
			continue
		}
		// The data holds invite codes, so only the owner can read it.
		path := filepath.Join(dir, timestamp, filepath.FromSlash(o.key))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("create directory for %s: %w", path, err)
		}
		if err := os.WriteFile(path, o.data, 0o600); err != nil {
			return fmt.Errorf("write %s: %w", path, err)
		}
	}
	m, err := encode(idMapKey(timestamp), idMap)
	if err != nil {
		return err
	}
	return st.ForceWriteObject(ctx, m.key, m.data)
}
