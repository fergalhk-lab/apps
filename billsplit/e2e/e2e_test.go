//go:build e2e

package e2e_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/fergalhk-lab/apps/billsplit/internal/e2e"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/network"
	"github.com/testcontainers/testcontainers-go/wait"
)

// runSteps are the step names that e2e.Run reports, in order.
var runSteps = []string{"availability", "auth", "cleanup-old-runs", "users", "exchange-rates", "group", "expense", "cancel",
	"fx-expense", "fx-conversion", "delete-with-balances", "settle", "leave", "delete", "logout"}

func TestE2E(t *testing.T) {
	ctx := context.Background()

	image := os.Getenv("E2E_IMAGE")
	if image == "" {
		image = "billsplit"
	}

	nw, err := network.New(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = nw.Remove(context.Background()) })

	s3inst := testutil.StartS3(t, testutil.WithNetwork(nw, "s3"))
	s3c := testutil.NewS3Client(t, s3inst)
	_, err = s3c.CreateBucket(ctx, &s3.CreateBucketInput{Bucket: aws.String("billsplit")})
	require.NoError(t, err)

	env := map[string]string{
		"S3_BUCKET":             "billsplit",
		"AWS_REGION":            "us-east-1",
		"AWS_ENDPOINT_URL_S3":   "http://s3:7070",
		"JWT_SECRET":            "e2e-test-secret",
		"AWS_ACCESS_KEY_ID":     s3inst.AccessKey,
		"AWS_SECRET_ACCESS_KEY": s3inst.SecretKey,
		"SECURE_COOKIE":         "false",
	}

	runToCompletion(t, image, nw, env, []string{"/usr/local/bin/fxrates-sync"})
	seedOut := runToCompletion(t, image, nw, env, []string{"/usr/local/bin/seed"})
	inviteCode := lastNonEmptyLine(seedOut)
	require.NotEmpty(t, inviteCode, "seed printed no invite code")

	app, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:          image,
			Env:            env,
			ExposedPorts:   []string{"8080/tcp"},
			Networks:       []string{nw.Name},
			NetworkAliases: map[string][]string{nw.Name: {"app"}},
			WaitingFor:     wait.ForHTTP("/healthz").WithPort("8080/tcp"),
		},
		Started: true,
	})
	// Cleanups run last-in first-out: the logs are written before terminate.
	testcontainers.CleanupContainer(t, app)
	t.Cleanup(func() {
		// On a create failure app can hold a nil *DockerContainer.
		if dc, ok := app.(*testcontainers.DockerContainer); ok && dc != nil && t.Failed() {
			t.Logf("app container logs:\n%s", containerLogs(app))
		}
	})
	require.NoError(t, err)

	host, err := app.Host(ctx)
	require.NoError(t, err)
	port, err := app.MappedPort(ctx, "8080/tcp")
	require.NoError(t, err)

	cfg := e2e.Config{
		BaseURL: fmt.Sprintf("http://%s:%s", host, port.Port()),
		User1:   e2e.Credentials{Username: "e2e-admin", Password: randomHex(t)},
		User2:   e2e.Credentials{Username: "e2e-user", Password: randomHex(t)},
		Out:     &testWriter{t: t},
	}

	reg := e2e.Register(ctx, cfg, inviteCode)
	require.False(t, reg.Failed(), "%+v", reg.Steps)
	requireSteps(t, reg, "register-admin", "reuse-invite", "login-admin", "create-invite",
		"register-user", "duplicate-username", "login-user", "invite-forbidden")

	// A group of an earlier run with an open balance: Run must remove it.
	jar, err := cookiejar.New(nil)
	require.NoError(t, err)
	hc := &http.Client{Jar: jar, Timeout: 15 * time.Second}
	apiCall(t, hc, http.MethodPost, cfg.BaseURL+"/api/auth/login", http.StatusOK,
		map[string]string{"username": cfg.User1.Username, "password": cfg.User1.Password}, nil)
	var created struct {
		ID string `json:"id"`
	}
	apiCall(t, hc, http.MethodPost, cfg.BaseURL+"/api/groups", http.StatusCreated,
		map[string]any{"name": "e2e-leftover", "currency": "EUR", "members": []string{cfg.User2.Username}}, &created)
	apiCall(t, hc, http.MethodPost, cfg.BaseURL+"/api/groups/"+created.ID+"/expenses", http.StatusCreated,
		map[string]any{"description": "leftover", "amount": 5, "paidBy": cfg.User1.Username,
			"splits": map[string]float64{cfg.User2.Username: 5}}, nil)

	rep := e2e.Run(ctx, cfg)
	require.False(t, rep.Failed(), "%+v", rep.Steps)
	requireSteps(t, rep, runSteps...)

	var groupsOfUser1 []struct {
		Name string `json:"name"`
	}
	apiCall(t, hc, http.MethodPost, cfg.BaseURL+"/api/auth/login", http.StatusOK,
		map[string]string{"username": cfg.User1.Username, "password": cfg.User1.Password}, nil)
	apiCall(t, hc, http.MethodGet, cfg.BaseURL+"/api/groups", http.StatusOK, nil, &groupsOfUser1)
	require.Empty(t, groupsOfUser1, "Run must leave no visible group")

	out := runToCompletion(t, image, nw, map[string]string{
		"E2E_BASE_URL":       "http://app:8080",
		"E2E_USER1_USERNAME": cfg.User1.Username,
		"E2E_USER1_PASSWORD": cfg.User1.Password,
		"E2E_USER2_USERNAME": cfg.User2.Username,
		"E2E_USER2_PASSWORD": cfg.User2.Password,
	}, []string{"/usr/local/bin/e2e-test"})
	assert.Contains(t, out, "PASS logout")
}

// apiCall sends a JSON request with hc, requires status want and decodes the
// response into out if out is not nil.
func apiCall(t *testing.T, hc *http.Client, method, url string, want int, in, out any) {
	t.Helper()
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		require.NoError(t, err)
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, body)
	require.NoError(t, err)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := hc.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, want, resp.StatusCode, "%s %s: %s", method, url, b)
	if out != nil {
		require.NoError(t, json.Unmarshal(b, out))
	}
}

// runToCompletion runs image with entrypoint on nw, waits for it to exit,
// requires exit code 0 and returns its output.
func runToCompletion(t *testing.T, image string, nw *testcontainers.DockerNetwork, env map[string]string, entrypoint []string) string {
	t.Helper()
	ctx := context.Background()

	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:      image,
			Entrypoint: entrypoint,
			Env:        env,
			Networks:   []string{nw.Name},
			WaitingFor: wait.ForExit().WithExitTimeout(2 * time.Minute),
		},
		Started: true,
	})
	testcontainers.CleanupContainer(t, c)
	require.NoError(t, err, "run %v", entrypoint)

	state, err := c.State(ctx)
	require.NoError(t, err)
	logs := containerLogs(c)
	require.Equal(t, 0, state.ExitCode, "%v exited with code %d, logs:\n%s", entrypoint, state.ExitCode, logs)
	return logs
}

func containerLogs(c testcontainers.Container) string {
	rc, err := c.Logs(context.Background())
	if err != nil {
		return fmt.Sprintf("<logs unavailable: %v>", err)
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	if err != nil {
		return fmt.Sprintf("%s\n<log read error: %v>", b, err)
	}
	return string(b)
}

func lastNonEmptyLine(s string) string {
	lines := strings.Split(s, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}

func randomHex(t *testing.T) string {
	b := make([]byte, 8)
	_, err := rand.Read(b)
	require.NoError(t, err)
	return hex.EncodeToString(b)
}

// requireSteps requires that rep has exactly the steps names, in order, and
// that each passed. fx-conversion may also be SKIP.
func requireSteps(t *testing.T, rep e2e.Report, names ...string) {
	t.Helper()
	got := make([]string, len(rep.Steps))
	for i, s := range rep.Steps {
		got[i] = s.Name
	}
	require.Equal(t, names, got)
	for _, s := range rep.Steps {
		if s.Name == "fx-conversion" {
			require.Contains(t, []e2e.Status{e2e.StatusPass, e2e.StatusSkip}, s.Status, "step %s: %s", s.Name, s.Detail)
			continue
		}
		require.Equal(t, e2e.StatusPass, s.Status, "step %s: %s", s.Name, s.Detail)
	}
}

// testWriter sends each complete line written to it to t.Log.
type testWriter struct {
	t   *testing.T
	buf bytes.Buffer
}

func (w *testWriter) Write(p []byte) (int, error) {
	w.buf.Write(p)
	for {
		line, err := w.buf.ReadString('\n')
		if err != nil {
			// Incomplete line: keep it for the next write.
			w.buf.Reset()
			w.buf.WriteString(line)
			return len(p), nil
		}
		w.t.Log(strings.TrimRight(line, "\n"))
	}
}
