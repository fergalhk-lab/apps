//go:build evals

package evals_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// The request and response shapes follow https://docs.typesafe.ai/api/system-one.
const (
	// jevModel is a versioned ID, not an alias, so that the 0.8 pass threshold
	// is not applied to a model that changes without notice.
	jevModel          = "jev-1.16.0"
	jevDefaultBaseURL = "https://api.typesafe.ai"
	jevQuestionName   = "satisfies"
	jevTimeout        = 30 * time.Second
)

type jevRequest struct {
	Model     string                 `json:"model"`
	State     string                 `json:"state"`
	Questions map[string]jevQuestion `json:"questions"`
}

type jevQuestion struct {
	Type         string `json:"type"`
	Instructions string `json:"instructions"`
}

type jevResponse struct {
	Answers map[string]struct {
		// Noul is the probability of yes, from 0 to 1.
		Noul *float64 `json:"noul"`
	} `json:"answers"`
}

// jevYesProbability asks Jev one yes/no question about state and returns the
// probability that the answer is yes.
func jevYesProbability(ctx context.Context, apiKey, state, question string) (float64, error) {
	body, err := json.Marshal(jevRequest{
		Model: jevModel,
		State: state,
		Questions: map[string]jevQuestion{
			jevQuestionName: {Type: "noul", Instructions: question},
		},
	})
	if err != nil {
		return 0, fmt.Errorf("encode jev request: %w", err)
	}

	baseURL := jevDefaultBaseURL
	if v := os.Getenv("TYPESAFE_BASE_URL"); v != "" {
		baseURL = v
	}
	ctx, cancel := context.WithTimeout(ctx, jevTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/systemone", bytes.NewReader(body))
	if err != nil {
		return 0, fmt.Errorf("build jev request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, fmt.Errorf("send jev request: %w", err)
	}
	defer resp.Body.Close()

	reply, err := io.ReadAll(resp.Body)
	if err != nil {
		return 0, fmt.Errorf("read jev response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return 0, fmt.Errorf("jev request returned status %d: %s", resp.StatusCode, reply)
	}
	var decoded jevResponse
	if err := json.Unmarshal(reply, &decoded); err != nil {
		return 0, fmt.Errorf("decode jev response: %w", err)
	}
	answer, ok := decoded.Answers[jevQuestionName]
	if !ok || answer.Noul == nil {
		return 0, fmt.Errorf("jev response has no noul answer: %s", reply)
	}
	return *answer.Noul, nil
}
