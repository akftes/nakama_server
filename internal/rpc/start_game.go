package rpc

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"

	"github.com/akftes/nakama_server/internal/config"
	"github.com/akftes/nakama_server/internal/security"
)

var startGameLimiter = security.NewRateLimiter(5, 10)

type StartGameRequest struct {
	BetAmount int64 `json:"bet_amount"`
}

type StartGameResponse struct {
	OK bool `json:"ok"`
}

func StartGameRPC(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	payload string,
) (string, error) {
	userID, ok := ctx.Value(runtime.RUNTIME_CTX_USER_ID).(string)
	if !ok || userID == "" {
		return "", runtime.NewError("unauthenticated", 16)
	}

	// 🔒 Rate limit
	if !startGameLimiter.Allow(userID) {
		return "", runtime.NewError("rate limit exceeded", 8)
	}

	var req StartGameRequest
	if err := json.Unmarshal([]byte(payload), &req); err != nil {
		return "", runtime.NewError("invalid payload", 3)
	}

	// 🔒 Whitelist check: فقط مبالغ میزهای مجاز
	if !config.IsAllowedBet(req.BetAmount) {
		logger.Warn("User %s requested disallowed bet=%d", userID, req.BetAmount)
		return "", runtime.NewError("bet amount not available in any table", 3)
	}

	account, err := nk.AccountGetId(ctx, userID)
	if err != nil {
		logger.Error("AccountGetId failed for %s: %v", userID, err)
		return "", runtime.NewError("failed to read account", 13)
	}
	var wallet map[string]int64
	if account.Wallet != "" {
		_ = json.Unmarshal([]byte(account.Wallet), &wallet)
	}

	// 🔒 چک موجودی: باید بتواند بدترین باخت (Backgammon در cube=1) را پوشش دهد
	// min_balance = bet × 3 (برای bet=0 → 0، پس free play همیشه مجاز)
	minRequired := config.MinBalanceForBet(req.BetAmount)
	if wallet["coins"] < minRequired {
		logger.Warn("User %s has %d coins, needs %d for bet=%d",
			userID, wallet["coins"], minRequired, req.BetAmount)
		return "", runtime.NewError("insufficient coins", 3)
	}

	out, _ := json.Marshal(StartGameResponse{OK: true})
	return string(out), nil
}
