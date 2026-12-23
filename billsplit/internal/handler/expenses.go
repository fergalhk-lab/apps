// billsplit/internal/handler/expenses.go
package handler

import (
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/fxrates"
	"github.com/fergalhk-lab/apps/billsplit/internal/middleware"
	"github.com/fergalhk-lab/apps/billsplit/internal/service"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"go.uber.org/zap"
)

func addExpenseHandler(expenses *service.ExpenseService, groups *service.GroupService, fxCache *fxrates.Cache, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groupID := r.PathValue("id")
		var req struct {
			Description string                 `json:"description"`
			Amount      money.Money            `json:"amount"`
			PaidBy      string                 `json:"paidBy"`
			Splits      map[string]money.Money `json:"splits"`
		}
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, http.StatusBadRequest, "invalid request body")
			return
		}
		if err := req.Amount.Validate(); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		g, err := groups.ReadGroup(r.Context(), groupID)
		if err != nil {
			if errors.Is(err, store.ErrNotFound) {
				writeError(w, http.StatusNotFound, "group not found")
				return
			}
			logger.Error("read group failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to read group")
			return
		}
		// Checked before conversion, which would otherwise hide a bad sum by
		// reallocating the converted total.
		if err := domain.ValidateSplits(req.Amount, req.Splits, g.Members); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		amount := req.Amount
		splits := req.Splits
		var originalExpense *money.Money
		if req.Amount.Currency != g.Currency {
			rates, err := fxCache.Get(r.Context())
			if err != nil {
				logger.Error("exchange rates unavailable", zap.Error(err))
				writeError(w, http.StatusServiceUnavailable, "exchange rates unavailable")
				return
			}
			amount, err = rates.Convert(req.Amount, g.Currency)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			splits, err = allocateSplits(amount, req.Splits)
			if err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			originalExpense = &req.Amount
		}

		userID := middleware.UserIDFromCtx(r)
		eventID, err := expenses.AddExpense(r.Context(), groupID, userID, req.Description, req.PaidBy, amount, splits, originalExpense)
		if err != nil {
			if errors.Is(err, service.ErrDuplicateExpense) {
				writeError(w, http.StatusTooManyRequests, err.Error())
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]string{"id": eventID})
	}
}

// allocateSplits divides total between the members of splits in proportion to
// their shares, so that the results sum to total.
func allocateSplits(total money.Money, splits map[string]money.Money) (map[string]money.Money, error) {
	members := slices.Sorted(maps.Keys(splits))
	weights := make([]float64, len(members))
	for i, member := range members {
		weights[i] = float64(splits[member].Amount)
	}
	parts, err := money.Allocate(total, weights)
	if err != nil {
		return nil, err
	}
	allocated := make(map[string]money.Money, len(members))
	for i, member := range members {
		allocated[member] = parts[i]
	}
	return allocated, nil
}

func listEventsHandler(expenses *service.ExpenseService, logger *zap.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groupID := r.PathValue("id")
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if limit <= 0 {
			limit = 20
		}
		// Cancelled expenses are hidden by default; an unparseable value falls
		// back to false, matching how limit and offset treat bad input above.
		includeReversed, _ := strconv.ParseBool(r.URL.Query().Get("reversed"))
		events, total, err := expenses.ListEvents(r.Context(), groupID, limit, offset, includeReversed)
		if err != nil {
			logger.Error("list events failed", zap.Error(err))
			writeError(w, http.StatusInternalServerError, "failed to list events")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"events": events,
			"total":  total,
		})
	}
}

func cancelExpenseHandler(expenses *service.ExpenseService) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groupID := r.PathValue("id")
		eventID := r.PathValue("eventId")
		userID := middleware.UserIDFromCtx(r)
		if err := expenses.CancelExpense(r.Context(), groupID, userID, eventID); err != nil {
			if errors.Is(err, service.ErrEventNotFound) {
				writeError(w, http.StatusNotFound, "event not found")
				return
			}
			if errors.Is(err, service.ErrNotExpenseCreator) {
				writeError(w, http.StatusForbidden, err.Error())
				return
			}
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
