// billsplit/internal/handler/helpers.go
package handler

import (
	"encoding/json"
	"net/http"

	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
)

func writeError(w http.ResponseWriter, status int, msg string) {
	middleware.WriteError(w, status, msg)
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func decodeJSON(r *http.Request, v interface{}) error {
	return json.NewDecoder(r.Body).Decode(v)
}

// decodeOrBadRequest decodes the JSON request body into dst. On failure it
// writes a 400 response and reports false.
func decodeOrBadRequest(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	if err := decodeJSON(r, dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return false
	}
	return true
}
