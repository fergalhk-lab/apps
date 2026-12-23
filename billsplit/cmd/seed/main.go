// billsplit/cmd/seed/main.go
package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/fergalhk-lab/apps/billsplit/internal/config"
	"github.com/fergalhk-lab/apps/billsplit/internal/dependencies"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"go.uber.org/zap"
)

func main() {
	initial := flag.Bool("initial", false, "only create an invite token if no tokens have ever been created (including used ones)")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	st, err := dependencies.NewStore(ctx, cfg)
	if err != nil {
		log.Fatalf("%v", err)
	}
	invites := service.NewInviteService(st, zap.NewNop())

	if *initial {
		has, err := invites.HasInvites(ctx)
		if err != nil {
			log.Fatalf("check invites: %v", err)
		}
		if has {
			log.Println("invites already exist, skipping")
			return
		}
	}

	code, err := invites.GenerateInvite(ctx, true)
	if err != nil {
		log.Fatalf("generate invite: %v", err)
	}
	fmt.Println(code)
}
