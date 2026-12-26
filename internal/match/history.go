package match

import (
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"
)

const historyCollection = "match_history"

// buildHistoryWrites — effective مقدار واقعیِ برد/باخت است (ممکن است cap شده باشد).
func buildHistoryWrites(
	matchID, winnerID, loserID string,
	betAmount int64,
	cubeValue int,
	gammonType int,
	reason string,
	startedAt int64,
	endedAt int64,
	effective int64,
) []*runtime.StorageWrite {
	if gammonType < 1 {
		gammonType = 1
	}
	if cubeValue < 1 {
		cubeValue = 1
	}
	winnerDelta := effective
	loserDelta := -effective

	duration := endedAt - startedAt
	if duration < 0 {
		duration = 0
	}

	winnerHistory := map[string]interface{}{
		"match_id":    matchID,
		"opponent_id": loserID,
		"won":         true,
		"bet":         betAmount,
		"cube_value":  cubeValue,
		"gammon_type": gammonType,
		"reason":      reason,
		"delta_coins": winnerDelta,
		"duration_s":  duration,
		"ended_at":    endedAt,
	}
	loserHistory := map[string]interface{}{
		"match_id":    matchID,
		"opponent_id": winnerID,
		"won":         false,
		"bet":         betAmount,
		"cube_value":  cubeValue,
		"gammon_type": gammonType,
		"reason":      reason,
		"delta_coins": loserDelta,
		"duration_s":  duration,
		"ended_at":    endedAt,
	}

	winnerJSON, _ := json.Marshal(winnerHistory)
	loserJSON, _ := json.Marshal(loserHistory)

	return []*runtime.StorageWrite{
		{
			Collection:      historyCollection,
			Key:             matchID,
			UserID:          winnerID,
			Value:           string(winnerJSON),
			Version:         "*",
			PermissionRead:  1,
			PermissionWrite: 0,
		},
		{
			Collection:      historyCollection,
			Key:             matchID,
			UserID:          loserID,
			Value:           string(loserJSON),
			Version:         "*",
			PermissionRead:  1,
			PermissionWrite: 0,
		},
	}
}
