package rpc

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/heroiclabs/nakama-common/runtime"
)

const historyCollection = "match_history"

type MatchHistoryRequest struct {
	Limit int `json:"limit,omitempty"`
}

func MatchHistoryRPC(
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

	var req MatchHistoryRequest
	if payload != "" {
		_ = json.Unmarshal([]byte(payload), &req)
	}
	limit := req.Limit
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	// 🔒 FIX: StorageList با ownerID="" فقط آبجکت‌های Global را برمی‌گرداند.
	// برای خواندن آبجکت‌های user-owned، باید ownerID=userID باشد.
	// callerID="" (server-level، بدون permission filter) + ownerID=userID (فقط این user)
	objs, _, err := nk.StorageList(ctx, "", userID, historyCollection, limit, "")
	if err != nil {
		logger.Error("StorageList failed: %v", err)
		return "", runtime.NewError("failed to list history", 13)
	}

	logger.Info("MatchHistoryRPC: user=%s objs=%d", userID, len(objs))

	records := make([]map[string]interface{}, 0, len(objs))
	for _, obj := range objs {
		var data map[string]interface{}
		if err := json.Unmarshal([]byte(obj.Value), &data); err != nil {
			continue
		}
		data["_key"] = obj.Key
		data["_created"] = obj.CreateTime.AsTime().Unix()
		records = append(records, data)
	}

	result, _ := json.Marshal(map[string]interface{}{
		"count":   len(records),
		"records": records,
	})
	return string(result), nil
}
