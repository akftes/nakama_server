package rpc

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"
)

const defaultLeaderboardID = "backgammon_wins"

type LeaderboardRequest struct {
	LeaderboardID string `json:"leaderboard_id,omitempty"`
	Limit         int    `json:"limit,omitempty"`
}

func LeaderboardRPC(
	ctx context.Context,
	logger runtime.Logger,
	db *sql.DB,
	nk runtime.NakamaModule,
	payload string,
) (string, error) {
	_, ok := ctx.Value(runtime.RUNTIME_CTX_USER_ID).(string)
	if !ok {
		return "", runtime.NewError("unauthenticated", 16)
	}

	var req LeaderboardRequest
	if payload != "" {
		_ = json.Unmarshal([]byte(payload), &req)
	}
	lbID := req.LeaderboardID
	if lbID == "" {
		lbID = defaultLeaderboardID
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 10
	}

	// 5 return values, limit is int
	records, _, _, _, err := nk.LeaderboardRecordsList(
		ctx, lbID, nil, limit, "", 0)
	if err != nil {
		logger.Error("LeaderboardRecordsList failed: %v", err)
		return "", runtime.NewError("failed to list leaderboard", 13)
	}

	out := make([]map[string]interface{}, 0, len(records))
	for _, r := range records {
		out = append(out, map[string]interface{}{
			"owner_id": r.GetOwnerId(),
			"username": r.GetUsername(),
			"score":    r.GetScore(),
			"rank":     r.GetRank(),
		})
	}

	result, _ := json.Marshal(map[string]interface{}{
		"leaderboard_id": lbID,
		"count":          len(out),
		"records":        out,
	})
	return string(result), nil
}
