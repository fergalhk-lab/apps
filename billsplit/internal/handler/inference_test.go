// billsplit/internal/handler/inference_test.go
package handler_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/handler"
	"github.com/fergalhk-lab/apps/billsplit/internal/inference"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap/zaptest"
)

const expenseImagePath = "/api/inference/expense-image"

var seededRates = map[string]float64{"USD": 1, "EUR": 0.9, "GBP": 0.8}

type fakeInferrer struct {
	result inference.Result
	err    error

	gotImage    []byte
	gotMIMEType string
}

func (f *fakeInferrer) InferExpense(_ context.Context, image []byte, mimeType string) (inference.Result, error) {
	f.gotImage = image
	f.gotMIMEType = mimeType
	return f.result, f.err
}

// newInferenceRouter registers alice and returns a router with a session cookie
// for her. A nil rates map means no exchange rates are stored.
func newInferenceRouter(t *testing.T, rates map[string]float64, inferrer handler.ExpenseInferrer) (http.Handler, *http.Cookie) {
	t.Helper()
	st := testutil.NewTestStore(t)
	ctx := context.Background()

	auth := service.NewAuthService(st, testutil.NewFakeGoogleVerifier(), "test-secret", testAuthExpiry, zaptest.NewLogger(t))
	invites := service.NewInviteService(st, zaptest.NewLogger(t))
	code, err := invites.GenerateInvite(ctx, false)
	require.NoError(t, err)
	_, err = auth.RegisterWithGoogle(ctx, "alice", "alice", code)
	require.NoError(t, err)

	if rates != nil {
		raw, err := json.Marshal(fxrates.Rates{Base: "USD", Rates: rates})
		require.NoError(t, err)
		require.NoError(t, st.ForceWriteObject(ctx, fxrates.S3Key, raw))
	}

	svc := handler.Services{
		Auth:        auth,
		Groups:      service.NewGroupService(st, zaptest.NewLogger(t)),
		Expenses:    service.NewExpenseService(st, time.Hour, zaptest.NewLogger(t)),
		Settlements: service.NewSettlementService(st, zaptest.NewLogger(t)),
		Invites:     invites,
		AuthZ:       service.NewAuthZService(st, zaptest.NewLogger(t)),
		Users:       service.NewUserService(st, zaptest.NewLogger(t)),
		FXRates:     fxrates.NewCache(st, zaptest.NewLogger(t)),
		Inference:   inferrer,
	}
	router := handler.NewRouter(svc, zaptest.NewLogger(t), false, "test-client-id")
	cookie, _ := loginAs(t, router, "alice")
	return router, cookie
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	return buf.Bytes()
}

func imageBody(t *testing.T, value string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"image": value})
	require.NoError(t, err)
	return string(body)
}

func pngBody(t *testing.T) string {
	t.Helper()
	return imageBody(t, base64.StdEncoding.EncodeToString(testPNG(t)))
}

// postImage posts body to the inference endpoint. A nil cookie sends no session.
func postImage(router http.Handler, cookie *http.Cookie, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, expenseImagePath, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if cookie != nil {
		req.AddCookie(cookie)
	}
	rr := httptest.NewRecorder()
	router.ServeHTTP(rr, req)
	return rr
}

func TestExpenseImage_ReturnsInference(t *testing.T) {
	fake := &fakeInferrer{result: inference.Result{Amount: "4.50", Currency: "GBP", Title: "Coffee"}}
	router, cookie := newInferenceRouter(t, seededRates, fake)

	rr := postImage(router, cookie, pngBody(t))

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	assert.JSONEq(t, `{"amount":"4.50","currency":"GBP","title":"Coffee"}`, rr.Body.String())
	assert.Equal(t, testPNG(t), fake.gotImage)
	assert.Equal(t, "image/png", fake.gotMIMEType)
}

func TestExpenseImage_AcceptsDataURLPrefix(t *testing.T) {
	fake := &fakeInferrer{result: inference.Result{Amount: "4.50"}}
	router, cookie := newInferenceRouter(t, seededRates, fake)

	rr := postImage(router, cookie, imageBody(t, "data:image/png;base64,"+base64.StdEncoding.EncodeToString(testPNG(t))))

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	assert.Equal(t, testPNG(t), fake.gotImage)
}

func TestExpenseImage_ReturnsUserError(t *testing.T) {
	fake := &fakeInferrer{result: inference.Result{UserError: "Two transactions."}}
	router, cookie := newInferenceRouter(t, seededRates, fake)

	rr := postImage(router, cookie, pngBody(t))

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	assert.JSONEq(t, `{"userError":"Two transactions."}`, rr.Body.String())
}

func TestExpenseImage_DropsUnknownCurrency(t *testing.T) {
	fake := &fakeInferrer{result: inference.Result{Amount: "4.50", Currency: "XXQ"}}
	router, cookie := newInferenceRouter(t, seededRates, fake)

	rr := postImage(router, cookie, pngBody(t))

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	assert.JSONEq(t, `{"amount":"4.50"}`, rr.Body.String())
}

func TestExpenseImage_KeepsCurrencyWithoutRates(t *testing.T) {
	fake := &fakeInferrer{result: inference.Result{Amount: "4.50", Currency: "GBP"}}
	router, cookie := newInferenceRouter(t, nil, fake)

	rr := postImage(router, cookie, pngBody(t))

	require.Equal(t, http.StatusOK, rr.Code, rr.Body.String())
	assert.JSONEq(t, `{"amount":"4.50","currency":"GBP"}`, rr.Body.String())
}

func TestExpenseImage_BadRequests(t *testing.T) {
	router, cookie := newInferenceRouter(t, seededRates, &fakeInferrer{})

	tests := []struct {
		name string
		body string
	}{
		{name: "not JSON", body: "not json"},
		{name: "empty image", body: `{"image":""}`},
		{name: "not base64", body: `{"image":"!!!"}`},
		{name: "not an image", body: imageBody(t, base64.StdEncoding.EncodeToString([]byte("hello")))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := postImage(router, cookie, tt.body)
			assert.Equal(t, http.StatusBadRequest, rr.Code, rr.Body.String())
		})
	}
}

func TestExpenseImage_TooLarge(t *testing.T) {
	router, cookie := newInferenceRouter(t, seededRates, &fakeInferrer{})

	oversized := make([]byte, 5<<20+1)
	copy(oversized, "\x89PNG\r\n\x1a\n")

	tests := []struct {
		name string
		body string
	}{
		{name: "decoded image over 5 MiB", body: imageBody(t, base64.StdEncoding.EncodeToString(oversized))},
		{name: "request body over 8 MiB", body: imageBody(t, strings.Repeat("A", 8<<20))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rr := postImage(router, cookie, tt.body)
			assert.Equal(t, http.StatusRequestEntityTooLarge, rr.Code, rr.Body.String())
		})
	}
}

func TestExpenseImage_UpstreamFailure(t *testing.T) {
	router, cookie := newInferenceRouter(t, seededRates, &fakeInferrer{err: errors.New("boom")})

	rr := postImage(router, cookie, pngBody(t))

	require.Equal(t, http.StatusBadGateway, rr.Code)
	assert.JSONEq(t, `{"error":"image inference failed"}`, rr.Body.String())
}

func TestExpenseImage_NotConfigured(t *testing.T) {
	router, cookie := newInferenceRouter(t, seededRates, nil)

	rr := postImage(router, cookie, pngBody(t))

	require.Equal(t, http.StatusServiceUnavailable, rr.Code)
	assert.JSONEq(t, `{"error":"image inference is not configured"}`, rr.Body.String())
}

func TestExpenseImage_RequiresAuth(t *testing.T) {
	router, _ := newInferenceRouter(t, seededRates, &fakeInferrer{})

	rr := postImage(router, nil, pngBody(t))

	assert.Equal(t, http.StatusUnauthorized, rr.Code)
}
