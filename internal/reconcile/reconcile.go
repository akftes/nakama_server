package reconcile

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/heroiclabs/nakama-common/runtime"
)

const (
	idempotencyCollection  = "match_idempotency"
	orphanThresholdSeconds = 120
	matchModuleName        = "backgammon"
)

func ReconcileRPC(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	payload string,
) (string, error) {
	now := time.Now().Unix()

	objs, _, err := nk.StorageList(ctx, "", "", idempotencyCollection, 1000, "")
	if err != nil {
		return "", runtime.NewError("storage list failed", 13)
	}

	refunded := 0
	matchedExists := 0
	for _, obj := range objs {
		// Skip legacy prefix records
		if strings.HasPrefix(obj.Key, "matched:") ||
			strings.HasPrefix(obj.Key, "refund:") ||
			strings.HasPrefix(obj.Key, "refunded:") {
			continue
		}

		var data map[string]interface{}
		if err := json.Unmarshal([]byte(obj.Value), &data); err != nil {
			continue
		}

		// Skip if match was recorded
		if matchID, hasMatch := data["match_id"]; hasMatch && matchID != "" {
			continue
		}

		// Skip if already refunded
		if status, _ := data["status"].(string); strings.HasPrefix(status, "refund") {
			continue
		}

		createdAt := obj.CreateTime.AsTime().Unix()
		if now-createdAt < orphanThresholdSeconds {
			continue
		}

		userA, _ := data["user_a"].(string)
		userB, _ := data["user_b"].(string)
		betAmount, _ := data["bet_amount"].(float64)
		if userA == "" || userB == "" || betAmount <= 0 {
			continue
		}

		// 🔒 CRITICAL: چک کنید آیا match با این idempotency key وجود دارد
		// این جلوی double-credit را در سناریوی Step 3 failure می‌گیرد
		query := fmt.Sprintf("+idempotency:%s", obj.Key)
		matches, merr := nk.MatchList(ctx, 10, true, "", nil, nil, query)
		if merr != nil {
			// نمی‌توانیم تأیید کنیم — skip refund (safe)
			logger.Warn("Reconcile: MatchList failed for key %s: %v, skipping", obj.Key, merr)
			continue
		}
		if len(matches) > 0 {
			// Match وجود دارد ولی Step 3 failed → علامت‌گذاری، بدون refund
			logger.Info("Reconcile: match exists for key %s, updating status, skipping refund",
				obj.Key)
			matchedPayload, _ := json.Marshal(map[string]interface{}{
				"user_a":     userA,
				"user_b":     userB,
				"bet_amount": betAmount,
				"status":     "match_created",
				"match_id":   "recovered_by_reconcile",
			})
			_, _ = nk.StorageWrite(ctx, []*runtime.StorageWrite{
				{
					Collection:      idempotencyCollection,
					Key:             obj.Key,
					UserID:          "",
					Value:           string(matchedPayload),
					Version:         "",
					PermissionRead:  0,
					PermissionWrite: 0,
				},
			})
			matchedExists++
			continue
		}

		// Match واقعاً وجود ندارد → refund
		refundPayload, _ := json.Marshal(map[string]interface{}{
			"user_a":     userA,
			"user_b":     userB,
			"bet_amount": betAmount,
			"status":     "refunded_by_reconcile",
			"match_id":   "",
		})

		_, _, err := nk.MultiUpdate(
			ctx, nil,
			[]*runtime.StorageWrite{
				{
					Collection:      idempotencyCollection,
					Key:             obj.Key,
					UserID:          "",
					Value:           string(refundPayload),
					Version:         "",
					PermissionRead:  0,
					PermissionWrite: 0,
				},
			},
			nil,
			[]*runtime.WalletUpdate{
				{UserID: userA, Changeset: map[string]int64{"coins": int64(betAmount)},
					Metadata: map[string]interface{}{"reason": "backgammon_reconcile_refund"}},
				{UserID: userB, Changeset: map[string]int64{"coins": int64(betAmount)},
					Metadata: map[string]interface{}{"reason": "backgammon_reconcile_refund"}},
			},
			true,
		)
		if err != nil {
			logger.Warn("Reconcile refund failed for key %s: %v", obj.Key, err)
			continue
		}
		refunded++
		logger.Info("Reconcile refunded key=%s, users=[%s,%s], amount=%d",
			obj.Key, userA, userB, int64(betAmount))
	}

	result, _ := json.Marshal(map[string]interface{}{
		"refunded":       refunded,
		"matched_exists": matchedExists,
	})
	return string(result), nil
}
