// billsplit/internal/service/settlements.go
package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/fergalhk-lab/apps/billsplit/internal/domain"
	"github.com/fergalhk-lab/apps/billsplit/internal/domain/money"
	"github.com/fergalhk-lab/apps/billsplit/internal/store"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

type SettlementService struct {
	store  store.Store
	logger *zap.Logger
}

func NewSettlementService(s store.Store, logger *zap.Logger) *SettlementService {
	return &SettlementService{store: s, logger: logger.Named("service.settlements")}
}

func (ss *SettlementService) AddSettlement(ctx context.Context, groupID, createdBy, from, to string, amount money.Money) error {
	eventID := uuid.New().String()
	return withRetry(ctx, ss.store, groupKey(groupID), ss.logger, func(data []byte) ([]byte, error) {
		g, err := decodeGroup(data)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(g.Members, createdBy) {
			return nil, fmt.Errorf("user is not a member of this group")
		}
		if !slices.Contains(g.Members, from) || !slices.Contains(g.Members, to) {
			return nil, fmt.Errorf("from and to must be group members")
		}
		if from == to {
			return nil, errors.New("from and to must be different members")
		}
		if amount.Amount <= 0 {
			return nil, errors.New("amount must be positive")
		}
		if amount.Currency != g.Currency {
			return nil, fmt.Errorf("amount currency %s does not match group currency %s", amount.Currency, g.Currency)
		}
		g.Events = append(g.Events, domain.Event{
			ID:        eventID,
			Type:      domain.EventTypeSettlement,
			CreatedAt: time.Now().UTC(),
			CreatedBy: createdBy,
			From:      from,
			To:        to,
			Amount:    amount,
		})
		return json.Marshal(g)
	})
}
