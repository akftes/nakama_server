package match

import (
	"context"
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"
)

const settlementCollection = "match_settlements"

func settleIdempotent(
	ctx context.Context,
	logger runtime.Logger,
	nk runtime.NakamaModule,
	matchID, winnerID, loserID string,
	betAmount int64,
	cubeValue int,
	gammonType int,
	reason string,
	effective int64, // 🔒 NEW: actual effective (may be capped)
	extraWrites []*runtime.StorageWrite,
) error {
	// Free play — no coin movement, but still write history
	if betAmount == 0 {
		if len(extraWrites) > 0 {
			if _, err := nk.StorageWrite(ctx, extraWrites); err != nil {
				logger.Warn("History write failed for free play match %s: %v", matchID, err)
				return err
			}
		}
		logger.Info("Free play match %s — no payout (history recorded)", matchID)
		return nil
	}

	if cubeValue < 1 {
		cubeValue = 1
	}
	if gammonType < 1 {
		gammonType = 1
	}
	if effective <= 0 {
		// Safety: invalid effective → skip
		logger.Warn("Settlement skipped: effective=%d (match=%s)", effective, matchID)
		return nil
	}

	settlementKey := matchID
	winnerPayout := effective + betAmount
	loserPayment := effective - betAmount

	payload, _ := json.Marshal(map[string]interface{}{
		"winner":       winnerID,
		"loser":        loserID,
		"bet":          betAmount,
		"cube_value":   cubeValue,
		"gammon_type":  gammonType,
		"reason":       reason,
		"effective":    effective,
		"winner_payout": winnerPayout,
		"loser_payment": loserPayment,
	})

	walletUpdates := []*runtime.WalletUpdate{
		{
			UserID:    winnerID,
			Changeset: map[string]int64{"coins": winnerPayout},
			Metadata: map[string]interface{}{
				"reason":      "backgammon_win",
				"match":       matchID,
				"bet":         betAmount,
				"cube_value":  cubeValue,
				"gammon_type": gammonType,
			},
		},
	}
	if loserPayment > 0 && loserID != "" {
		walletUpdates = append(walletUpdates, &runtime.WalletUpdate{
			UserID:    loserID,
			Changeset: map[string]int64{"coins": -loserPayment},
			Metadata: map[string]interface{}{
				"reason":      "backgammon_loss",
				"match":       matchID,
				"bet":         betAmount,
				"cube_value":  cubeValue,
				"gammon_type": gammonType,
			},
		})
	}

	writes := []*runtime.StorageWrite{
		{
			Collection:      settlementCollection,
			Key:             settlementKey,
			UserID:          "",
			Value:           string(payload),
			Version:         "*",
			PermissionRead:  0,
			PermissionWrite: 0,
		},
	}
	writes = append(writes, extraWrites...)

	_, _, err := nk.MultiUpdate(
		ctx, nil,
		writes,
		nil,
		walletUpdates,
		true,
	)
	if err != nil {
		logger.Warn("Settlement skipped (match=%s, winner=%s, effective=%d): %v",
			matchID, winnerID, effective, err)
		return err
	}
	logger.Info("Settled: match=%s, winner=%s, effective=%d, payout=%d, loser_pay=%d",
		matchID, winnerID, effective, winnerPayout, loserPayment)
	return nil
}
