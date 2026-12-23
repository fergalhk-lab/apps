// billsplit/cmd/migrate-money/main.go

// Command migrate-money converts the money amounts in stored group objects from
// floats to minor units. It is temporary: run it once, while the app is stopped.
package main

import (
	"context"
	"flag"
	"log"
	"os"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/config"
	"github.com/fergalhk-lab/apps/billsplit/internal/dependencies"
)

func main() {
	var opts options
	flag.BoolVar(&opts.dryRun, "dry-run", false, "report what would change without writing anything")
	flag.BoolVar(&opts.backupOnly, "backup-only", false, "back up the group objects without converting them")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	client, err := dependencies.NewS3Client(ctx)
	if err != nil {
		log.Fatalf("s3 client: %v", err)
	}

	if _, err := run(ctx, client, cfg.S3Bucket, opts, time.Now(), os.Stdout); err != nil {
		log.Fatalf("migrate: %v", err)
	}
}
