package matchmaking

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"time"

	"github.com/heroiclabs/nakama-common/runtime"
)

const idempotencyCollection = "match_idempotency"

func idempotencyKey(ticketA, ticketB string) string {
	keys := []string{ticketA, ticketB}
	sort.Strings(keys)
	h := sha256.Sum256([]byte(keys[0] + "|" + keys[1]))
	return hex.EncodeToString(h[:])
}

func atomicDeductAndCreateMatch(
	ctx context.Context,
	logger runtime.Logger,
	nk runtime.NakamaModule,
	userA, userB, ticketA, ticketB string,
	betAmount int64,
) (string, error) {
	key := idempotencyKey(ticketA, ticketB)

	payload, _ := json.Marshal(map[string]interface{}{
		"user_a":     userA,
		"user_b":     userB,
		"bet_amount": betAmount,
		"status":     "matched",
		"match_id":   "",
	})

	// Step 1: ثبت اولیه + کسر اتمیک
	_, _, err := nk.MultiUpdate(
		ctx,
		nil,
		[]*runtime.StorageWrite{
			{
				Collection:      idempotencyCollection,
				Key:             key,
				UserID:          "",
				Value:           string(payload),
				Version:         "*",
				PermissionRead:  0,
				PermissionWrite: 0,
			},
		},
		nil,
		[]*runtime.WalletUpdate{
			{
				UserID:    userA,
				Changeset: map[string]int64{"coins": -betAmount},
				Metadata:  map[string]interface{}{"reason": "backgammon_bet", "match_key": key},
			},
			{
				UserID:    userB,
				Changeset: map[string]int64{"coins": -betAmount},
				Metadata:  map[string]interface{}{"reason": "backgammon_bet", "match_key": key},
			},
		},
		true,
	)
	if err != nil {
		logger.Warn("Atomic deduct failed (key=%s, bet=%d): %v", key, betAmount, err)
		return "", err
	}

	// Step 2: ساخت Match — با پاس دادن player_a, player_b, idempotency
	matchID, err := nk.MatchCreate(ctx, "backgammon", map[string]interface{}{
		"bet_amount":  betAmount,
		"idempotency": key,
		"player_a":    userA, // 🔒 NEW
		"player_b":    userB, // 🔒 NEW
	})
	if err != nil {
		logger.Error("MatchCreate failed: %v — refunding atomically", err)
		refundAtomic(ctx, logger, nk, userA, userB, betAmount, key)
		return "", err
	}

	// Step 3: به‌روزرسانی key با match_id (با retry)
	updatedPayload, _ := json.Marshal(map[string]interface{}{
		"user_a":     userA,
		"user_b":     userB,
		"bet_amount": betAmount,
		"status":     "match_created",
		"match_id":   matchID,
	})

	var uerr error
	for attempt := 1; attempt <= 3; attempt++ {
		_, uerr = nk.StorageWrite(ctx, []*runtime.StorageWrite{
			{
				Collection:      idempotencyCollection,
				Key:             key,
				UserID:          "",
				Value:           string(updatedPayload),
				Version:         "",
				PermissionRead:  0,
				PermissionWrite: 0,
			},
		})
		if uerr == nil {
			break
		}
		logger.Warn("Step 3 attempt %d failed: %v", attempt, uerr)
		if attempt < 3 {
			time.Sleep(time.Duration(attempt) * 500 * time.Millisecond)
		}
	}
	if uerr != nil {
		logger.Error("CRITICAL: failed to record match_id after 3 retries (key=%s, match=%s): %v",
			key, matchID, uerr)
		// Note: reconcile checks MatchList; match exists so no refund will happen
	}

	return matchID, nil
}

func refundAtomic(
	ctx context.Context,
	logger runtime.Logger,
	nk runtime.NakamaModule,
	userA, userB string,
	betAmount int64,
	key string,
) {
	refundPayload, _ := json.Marshal(map[string]interface{}{
		"user_a":     userA,
		"user_b":     userB,
		"bet_amount": betAmount,
		"status":     "refunded",
		"match_id":   "",
	})
	_, _, err := nk.MultiUpdate(
		ctx,
		nil,
		[]*runtime.StorageWrite{
			{
				Collection:      idempotencyCollection,
				Key:             key,
				UserID:          "",
				Value:           string(refundPayload),
				Version:         "",
				PermissionRead:  0,
				PermissionWrite: 0,
			},
		},
		nil,
		[]*runtime.WalletUpdate{
			{
				UserID:    userA,
				Changeset: map[string]int64{"coins": betAmount},
				Metadata:  map[string]interface{}{"reason": "backgammon_refund", "key": key},
			},
			{
				UserID:    userB,
				Changeset: map[string]int64{"coins": betAmount},
				Metadata:  map[string]interface{}{"reason": "backgammon_refund", "key": key},
			},
		},
		true,
	)
	if err != nil {
		logger.Error("CRITICAL: atomic refund failed (key=%s): %v", key, err)
	}
}
