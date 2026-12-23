// billsplit/cmd/fxrates-sync/main.go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/config"
	"github.com/fergalhk-lab/apps/billsplit/internal/dependencies"
	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates/provider"
)

const apiURL = "https://open.er-api.com/v6/latest/USD"

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	st, err := dependencies.NewStore(ctx, cfg)
	if err != nil {
		log.Fatalf("%v", err)
	}

	resp, err := http.Get(apiURL)
	if err != nil {
		log.Fatalf("fetch rates: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Fatalf("fetch rates: unexpected status %s", resp.Status)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Fatalf("read response body: %v", err)
	}

	rates, err := provider.Parse(body)
	if err != nil {
		log.Fatalf("parse rates: %v", err)
	}
	rates.SyncedAt = time.Now().UTC()

	data, err := json.Marshal(rates)
	if err != nil {
		log.Fatalf("marshal rates: %v", err)
	}

	if err := st.ForceWriteObject(ctx, fxrates.S3Key, data); err != nil {
		log.Fatalf("write rates: %v", err)
	}

	fmt.Printf("synced %d exchange rates (provider updated %s)\n",
		len(rates.Rates), rates.ProviderUpdatedAt.Format(time.RFC3339))
}
