// billsplit/cmd/migrate-ids/main.go

// Command migrate-ids is a temporary script that moves the stored data from
// username keys to user ID keys.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/config"
	"github.com/fergalhk-lab/apps/billsplit/internal/dependencies"
	"github.com/google/uuid"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "read and check all data, print the new IDs and write nothing")
	backupDir := flag.String("backup-dir", "", "also write the backup to this local directory")
	resume := flag.String("resume", "", "timestamp of a failed run whose ID map is used again")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	s3Client, err := dependencies.NewS3Client(ctx)
	if err != nil {
		log.Fatalf("s3 client: %v", err)
	}

	opts := options{
		DryRun:    *dryRun,
		BackupDir: *backupDir,
		Resume:    *resume,
		Now:       time.Now,
		NewID:     func() string { return uuid.New().String() },
	}
	if err := run(ctx, s3Client, cfg.S3Bucket, opts, os.Stdout); err != nil {
		log.Fatalf("migrate-ids: %v", err)
	}
}
