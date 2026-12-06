package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/fergalhk-lab/apps/util/ci/config"
)

func main() {
	cfg, err := config.Load("config.yaml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "error loading config: %v\n", err)
		os.Exit(1)
	}

	matrix := buildMatrix(cfg, changedApps(cfg.Apps, nil, true))
	out, err := json.Marshal(matrix)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error encoding matrix: %v\n", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}
