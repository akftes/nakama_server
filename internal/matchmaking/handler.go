package matchmaking

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"

	"github.com/akftes/nakama_server/internal/config"
)

func Register(initializer runtime.Initializer) error {
	return initializer.RegisterMatchmakerMatched(matchmakerMatched)
}

// matchmakerMatched وقتی Nakama دو بازیکن با معیار یکسان پیدا کرد اجرا می‌شود.
//
// 🔒 چک‌های امنیتی:
//   1. هر دو باید مبلغ شرط یکسان داشته باشند
//   2. مبلغ باید در whitelist میزهای مجاز باشد
//   3. هر دو باید موجودی کافی داشته باشند (defense in depth)
//   4. کسر اتمیک + idempotency
func matchmakerMatched(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	entries []runtime.MatchmakerEntry,
) (string, error) {
	if len(entries) != 2 {
		logger.Warn("Expected 2 entries, got %d", len(entries))
		return "", nil
	}

	betA := extractBet(entries[0])
	betB := extractBet(entries[1])
	if betA != betB {
		logger.Warn("Bet mismatch: %d vs %d", betA, betB)
		return "", nil
	}

	// 🔒 Whitelist check: مبلغ باید یکی از میزهای مجاز باشد
	if !config.IsAllowedBet(betA) {
		logger.Warn("Bet not in allowed tables: %d", betA)
		return "", nil
	}

	userA := entries[0].GetPresence().GetUserId()
	userB := entries[1].GetPresence().GetUserId()
	ticketA := entries[0].GetTicket()
	ticketB := entries[1].GetTicket()
	if userA == "" || userB == "" || userA == userB {
		logger.Warn("Invalid users: %q, %q", userA, userB)
		return "", nil
	}
	if ticketA == "" || ticketB == "" {
		logger.Warn("Invalid tickets: %q, %q", ticketA, ticketB)
		return "", nil
	}

	// 🔒 Defense in depth: چک موجودی هر دو بازیکن
	// این جلوی سناریوی «client bypass start_game» را می‌گیرد.
	if betA > 0 {
		if !checkBalancesForMatch(ctx, logger, nk, userA, userB, betA) {
			return "", nil
		}
	}

	// 🔒 کسر اتمیک + idempotency + ساخت match
	matchID, err := atomicDeductAndCreateMatch(
		ctx, logger, nk,
		userA, userB, ticketA, ticketB,
		betA,
	)
	if err != nil {
		logger.Warn("atomicDeductAndCreateMatch failed: %v", err)
		return "", nil
	}

	if betA == 0 {
		logger.Info("FREE PLAY match %s created: users=[%s,%s]", matchID, userA, userB)
	} else {
		logger.Info("Match %s created: bet=%d, users=[%s,%s], tickets=[%s,%s]",
			matchID, betA, userA, userB, ticketA, ticketB)
	}
	return matchID, nil
}

// 🔒 checkBalancesForMatch — بررسی موجودی هر دو بازیکن قبل از کسر
// از StartBalanceMultiplier (3) استفاده می‌کند تا بدترین باخت پوشش داده شود.
func checkBalancesForMatch(
	ctx context.Context,
	logger runtime.Logger,
	nk runtime.NakamaModule,
	userA, userB string,
	betAmount int64,
) bool {
	if betAmount == 0 {
		return true // Free play — نیازی به موجودی نیست
	}
	minRequired := config.MinBalanceForBet(betAmount)
	for _, uid := range []string{userA, userB} {
		acct, err := nk.AccountGetId(ctx, uid)
		if err != nil {
			logger.Warn("AccountGetId failed for %s: %v", uid, err)
			return false
		}
		var w map[string]int64
		if acct.Wallet != "" {
			_ = json.Unmarshal([]byte(acct.Wallet), &w)
		}
		if w["coins"] < minRequired {
			logger.Warn("User %s has %d coins, needs %d (bet=%d × %d)",
				uid, w["coins"], minRequired, betAmount, config.StartBalanceMultiplier)
			return false
		}
	}
	return true
}

func extractBet(e runtime.MatchmakerEntry) int64 {
	props := e.GetProperties()
	if props == nil {
		return 0
	}
	v, ok := props["bet_amount"]
	if !ok {
		return 0
	}
	switch val := v.(type) {
	case float64:
		return int64(val)
	case int64:
		return val
	}
	return 0
}
