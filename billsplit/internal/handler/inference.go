// billsplit/internal/handler/inference.go
package handler

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/inference"
	"go.uber.org/zap"
)

const (
	maxImageRequestBytes = 8 << 20
	maxImageBytes        = 5 << 20
)

// ExpenseInferrer reads an expense from an image.
type ExpenseInferrer interface {
	InferExpense(ctx context.Context, image []byte, mimeType string) (inference.Result, error)
}

// expenseImageHandler never logs or stores the image. A nil inferrer means the
// feature is not configured.
func expenseImageHandler(inferrer ExpenseInferrer, fxCache *fxrates.Cache, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if inferrer == nil {
			writeError(w, http.StatusServiceUnavailable, "image inference is not configured")
			return
		}

		var req struct {
			Image string `json:"image"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxImageRequestBytes)
		if err := decodeJSON(r, &req); err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeError(w, http.StatusRequestEntityTooLarge, "image is too large")
				return
			}
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}

		image, err := base64.StdEncoding.DecodeString(stripDataURLPrefix(req.Image))
		if err != nil || len(image) == 0 {
			writeError(w, http.StatusBadRequest, "image must be base64 encoded")
			return
		}
		if len(image) > maxImageBytes {
			writeError(w, http.StatusRequestEntityTooLarge, "image is too large")
			return
		}

		mimeType := http.DetectContentType(image)
		switch mimeType {
		case "image/jpeg", "image/png", "image/webp":
		default:
			writeError(w, http.StatusBadRequest, "image must be JPEG, PNG or WebP")
			return
		}

		result, err := inferrer.InferExpense(r.Context(), image, mimeType)
		if err != nil {
			logger.Error("image inference failed", zap.Error(err))
			writeError(w, http.StatusBadGateway, "image inference failed")
			return
		}

		// Without rates the currency cannot be checked, so it is kept.
		if result.Currency != "" {
			if rates, err := fxCache.Get(r.Context()); err == nil {
				if _, ok := rates.Rates[result.Currency]; !ok {
					result.Currency = ""
				}
			}
		}
		writeJSON(w, http.StatusOK, result)
	}
}

// stripDataURLPrefix removes a leading "data:...;base64," from value.
func stripDataURLPrefix(value string) string {
	if !strings.HasPrefix(value, "data:") {
		return value
	}
	if _, encoded, found := strings.Cut(value, ";base64,"); found {
		return encoded
	}
	return value
}
