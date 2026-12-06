package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

// lastGoodSHA returns the head_sha of the newest successful run of workflowFile on branch
// whose event is push or workflow_dispatch, or "" if there is none.
func lastGoodSHA(ctx context.Context, client *http.Client, apiURL, repo, workflowFile,
	branch, token string) (string, error) {
	q := url.Values{}
	q.Set("branch", branch)
	q.Set("status", "success")
	q.Set("per_page", "50")
	u := fmt.Sprintf("%s/repos/%s/actions/workflows/%s/runs?%s", apiURL, repo, workflowFile, q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("listing workflow runs: unexpected status %s", resp.Status)
	}

	var body struct {
		WorkflowRuns []struct {
			Event   string `json:"event"`
			HeadSHA string `json:"head_sha"`
		} `json:"workflow_runs"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("decoding workflow runs: %w", err)
	}
	// The API returns runs newest first.
	for _, run := range body.WorkflowRuns {
		if run.Event == "push" || run.Event == "workflow_dispatch" {
			return run.HeadSHA, nil
		}
	}
	return "", nil
}
