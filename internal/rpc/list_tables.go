package rpc

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"

	"github.com/akftes/nakama_server/internal/config"
)

type TableInfo struct {
	BetAmount  int64  `json:"bet_amount"`
	MinBalance int64  `json:"min_balance"`
	Label      string `json:"label"`
	CanAfford  bool   `json:"can_afford"`
	IsFree     bool   `json:"is_free"`
}

type ListTablesResponse struct {
	UserBalance int64       `json:"user_balance"`
	Tables      []TableInfo `json:"tables"`
}

// ListTablesRPC لیست میزهای قابل بازی + وضعیت دسترسی کاربر را برمی‌گرداند.
// Client این را در startup صدا می‌زند تا UI جدول‌ها را بسازد.
func ListTablesRPC(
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

	// خواندن موجودی فعلی کاربر
	account, err := nk.AccountGetId(ctx, userID)
	if err != nil {
		logger.Error("AccountGetId failed for %s: %v", userID, err)
		return "", runtime.NewError("failed to read account", 13)
	}
	var wallet map[string]int64
	if account.Wallet != "" {
		_ = json.Unmarshal([]byte(account.Wallet), &wallet)
	}
	userBalance := wallet["coins"]

	// ساخت لیست میزها
	tables := make([]TableInfo, 0, len(config.AllowedBetAmounts))
	for _, bet := range config.AllowedBetAmounts {
		minBal := config.MinBalanceForBet(bet)
		tables = append(tables, TableInfo{
			BetAmount:  bet,
			MinBalance: minBal,
			Label:      config.BetLabel(bet),
			CanAfford:  userBalance >= minBal,
			IsFree:     bet == 0,
		})
	}

	result, _ := json.Marshal(ListTablesResponse{
		UserBalance: userBalance,
		Tables:      tables,
	})
	return string(result), nil
}
