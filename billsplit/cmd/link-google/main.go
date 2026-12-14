// billsplit/cmd/link-google/main.go
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/config"
	"github.com/fergalhk-lab/apps/billsplit/internal/dependencies"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	localstore "github.com/fergalhk-lab/apps/billsplit/internal/store"
	"go.uber.org/zap"
)

func main() {
	username := flag.String("username", "", "existing username to link (required)")
	email := flag.String("email", "", "Google account email to link to the user (required)")
	flag.Parse()

	if *username == "" || *email == "" {
		fmt.Fprintln(os.Stderr, "usage: link-google -username <username> -email <email>")
		flag.PrintDefaults()
		os.Exit(2)
	}

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	s3Client, err := dependencies.NewS3Client(context.Background())
	if err != nil {
		log.Fatalf("s3 client: %v", err)
	}

	st := localstore.NewS3Store(s3Client, cfg.S3Bucket)
	// LinkGoogleEmail does not verify tokens, so no verifier is needed.
	auth := service.NewAuthService(st, nil, cfg.JWTSecret, time.Hour, zap.NewNop())

	if err := auth.LinkGoogleEmail(context.Background(), *username, *email); err != nil {
		log.Fatalf("link google: %v", err)
	}
	fmt.Printf("linked %s to %s\n", *username, *email)
}
