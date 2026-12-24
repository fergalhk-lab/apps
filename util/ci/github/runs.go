package github

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
)

// LastSuccessfulSHA returns the head SHA of the newest successful run of workflowFile on
// branch whose event is push or workflow_dispatch. It returns "" if there is no such run.
func (c *Client) LastSuccessfulSHA(ctx context.Context, repo, workflowFile, branch string) (string, error) {
	q := url.Values{}
	q.Set("branch", branch)
	q.Set("status", "success")
	q.Set("per_page", "50")
	var out struct {
		WorkflowRuns []struct {
			Event   string `json:"event"`
			HeadSHA string `json:"head_sha"`
		} `json:"workflow_runs"`
	}
	path := fmt.Sprintf("/repos/%s/actions/workflows/%s/runs", repo, workflowFile)
	if err := c.do(ctx, http.MethodGet, path, q, nil, &out); err != nil {
		return "", err
	}
	// The API returns runs newest first.
	for _, run := range out.WorkflowRuns {
		if run.Event == "push" || run.Event == "workflow_dispatch" {
			return run.HeadSHA, nil
		}
	}
	return "", nil
}
