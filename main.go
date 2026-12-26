package main

import (
	"context"
	"database/sql"

	"github.com/heroiclabs/nakama-common/runtime"

	"github.com/akftes/nakama_server/internal/match"
	"github.com/akftes/nakama_server/internal/matchmaking"
	"github.com/akftes/nakama_server/internal/rpc"
	"github.com/akftes/nakama_server/internal/security"
	"github.com/akftes/nakama_server/internal/telegram"

)

func InitModule(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	initializer runtime.Initializer,
) error {
	logger.Info("🎲 Backgammon server module loading...")

	if err := security.RegisterSecurityHooks(initializer, logger); err != nil {
		logger.Error("Security hooks failed: %v", err)
		return err
	}
	if err := match.Register(initializer); err != nil {
		logger.Error("Match handler failed: %v", err)
		return err
	}
	if err := matchmaking.Register(initializer); err != nil {
		logger.Error("Matchmaker failed: %v", err)
		return err
	}
	if err := rpc.Register(initializer); err != nil {
		logger.Error("RPCs failed: %v", err)
		return err
	}
		// 🔒 Telegram Mini App auth endpoint (public POST /telegram_auth)
	if err := telegram.RegisterHttp(initializer, logger, nk); err != nil {
		logger.Error("Telegram auth HTTP handler failed: %v", err)
		return err
	}

	// 🔒 Leaderboard: backgammon_wins (descending sort, increment operator)
	// استفاده از string literals — از وابستگی به constants غیرموجود جلوگیری می‌کند
	if err := nk.LeaderboardCreate(
		ctx,
		"backgammon_wins",
		true,   // authoritative
		"desc", // sort order
		"incr", // operator: adds to existing score
		"",     // reset schedule (none)
		nil,	//metadata
		true,	//enableRanks
	); err != nil {
		logger.Warn("LeaderboardCreate (may already exist): %v", err)
	}
	
	 // متریک‌های سفارشی بازی
    	nk.MetricsCounterAdd("backgammon_matches_started_total", map[string]string{
        "module": "backgammon",
    	}, 0)
   	 nk.MetricsGaugeSet("backgammon_active_matches", map[string]string{}, 0)
    	// ...

	logger.Info("✅ Backgammon server module loaded successfully.")
	return nil
}

func main() {}
