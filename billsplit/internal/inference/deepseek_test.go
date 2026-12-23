package inference

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newTestDeepSeek returns a client that talks to a fake server running handler.
func newTestDeepSeek(t *testing.T, handler http.HandlerFunc) *DeepSeek {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return NewDeepSeek("test-key", server.URL, "test-model", nil)
}

func replyWith(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

func TestInferExpense_SendsImageAndParsesReply(t *testing.T) {
	image := []byte("fake image bytes")
	d := newTestDeepSeek(t, func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer test-key", r.Header.Get("Authorization"))

		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		assert.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "test-model", body.Model)
		if assert.Len(t, body.Messages, 2) {
			assert.Equal(t, "user", body.Messages[1].Role)
			assert.JSONEq(t,
				`[{"type":"image_url","image_url":{"url":"data:image/png;base64,`+base64.StdEncoding.EncodeToString(image)+`"}}]`,
				string(body.Messages[1].Content))
		}

		replyWith(http.StatusOK, `{"choices":[{"message":{"content":"{\"amount\":\"4.5\",\"currency\":\"GBP\"}"}}]}`)(w, r)
	})

	got, err := d.InferExpense(context.Background(), image, "image/png")

	require.NoError(t, err)
	assert.Equal(t, Result{Amount: "4.50", Currency: "GBP"}, got)
}

func TestInferExpense_UpstreamStatusError(t *testing.T) {
	// The body is otherwise valid, so only the status can cause the error.
	d := newTestDeepSeek(t, replyWith(http.StatusInternalServerError, `{"choices":[{"message":{"content":"{}"}}]}`))

	_, err := d.InferExpense(context.Background(), []byte("img"), "image/png")

	assert.ErrorContains(t, err, "500")
}

func TestInferExpense_UpstreamErrorMessage(t *testing.T) {
	d := newTestDeepSeek(t, replyWith(http.StatusBadRequest, `{"error":{"message":"model not found"}}`))

	_, err := d.InferExpense(context.Background(), []byte("img"), "image/png")

	assert.ErrorContains(t, err, "400")
	assert.ErrorContains(t, err, "model not found")
}

func TestInferExpense_CutsUpstreamErrorMessage(t *testing.T) {
	d := newTestDeepSeek(t, replyWith(http.StatusBadRequest, `{"error":{"message":"`+strings.Repeat("é", 400)+`"}}`))

	_, err := d.InferExpense(context.Background(), []byte("img"), "image/png")

	require.Error(t, err)
	assert.Equal(t, 300, strings.Count(err.Error(), "é"))
}

func TestInferExpense_UpstreamNonJSONError(t *testing.T) {
	d := newTestDeepSeek(t, replyWith(http.StatusInternalServerError, `<html><body>Bad gateway</body></html>`))

	_, err := d.InferExpense(context.Background(), []byte("img"), "image/png")

	require.Error(t, err)
	assert.Contains(t, err.Error(), "500")
	assert.NotContains(t, err.Error(), "<html")
}

func TestInferExpense_BaseURLTrailingSlash(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		replyWith(http.StatusOK, `{"choices":[{"message":{"content":"{}"}}]}`)(w, r)
	}))
	t.Cleanup(server.Close)
	d := NewDeepSeek("test-key", server.URL+"/", "test-model", nil)

	_, err := d.InferExpense(context.Background(), []byte("img"), "image/png")

	require.NoError(t, err)
}

func TestInferExpense_EmptyChoices(t *testing.T) {
	d := newTestDeepSeek(t, replyWith(http.StatusOK, `{"choices":[]}`))

	_, err := d.InferExpense(context.Background(), []byte("img"), "image/png")

	assert.Error(t, err)
}

func TestInferExpense_ContextCancelled(t *testing.T) {
	d := newTestDeepSeek(t, replyWith(http.StatusOK, `{"choices":[{"message":{"content":"{}"}}]}`))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := d.InferExpense(ctx, []byte("img"), "image/png")

	assert.ErrorIs(t, err, context.Canceled)
}
