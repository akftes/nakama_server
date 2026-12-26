package rpc

import (
	"github.com/heroiclabs/nakama-common/runtime"

	"github.com/akftes/nakama_server/internal/reconcile"
)

func Register(initializer runtime.Initializer) error {
	if err := initializer.RegisterRpc("start_game", StartGameRPC); err != nil {
		return err
	}
	if err := initializer.RegisterRpc("list_tables", ListTablesRPC); err != nil {
		return err
	}
	if err := initializer.RegisterRpc("reconcile", reconcile.ReconcileRPC); err != nil {
		return err
	}
	if err := initializer.RegisterRpc("match_history", MatchHistoryRPC); err != nil {
		return err
	}
	if err := initializer.RegisterRpc("leaderboard", LeaderboardRPC); err != nil {
		return err
	}
	return nil
}
