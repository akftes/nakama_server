package telegram

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/heroiclabs/nakama-common/runtime"
)

type authRequest struct {
	InitData string `json:"init_data"`
}

type authResponse struct {
	Token    string `json:"token"`
	UserID   string `json:"user_id"`
	Username string `json:"username"`
	Created  bool   `json:"created"`
}

// extractUserIDFromJWT — user_id را از payload توکن JWT استخراج می‌کند.
// Nakama REST API گاهی user.id را در JSON برنمی‌گرداند ولی uid در JWT هست.
func extractUserIDFromJWT(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return ""
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return ""
	}
	var claims struct {
		UID string `json:"uid"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil {
		return ""
	}
	return claims.UID
}

func authenticateCustomViaREST(customID, serverKey string) (userID, token string, created bool, err error) {
	body := map[string]interface{}{
		"id":     customID,
		"create": true,
	}
	bodyJSON, err := json.Marshal(body)
	if err != nil {
		return "", "", false, err
	}

	req, err := http.NewRequest("POST",
		"http://127.0.0.1:7350/v2/account/authenticate/custom",
		bytes.NewReader(bodyJSON))
	if err != nil {
		return "", "", false, err
	}
	req.Header.Set("Content-Type", "application/json")
	auth := base64.StdEncoding.EncodeToString([]byte(serverKey + ":"))
	req.Header.Set("Authorization", "Basic "+auth)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", "", false, err
	}
	defer resp.Body.Close()

	rawBody, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return "", "", false, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(rawBody))
	}

	var result struct {
		Token   string `json:"token"`
		Created bool   `json:"created"`
		UserID  string `json:"user_id"`
		User    struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	if err := json.Unmarshal(rawBody, &result); err != nil {
		return "", "", false, err
	}

	// Try multiple paths for userID
	uid := result.User.ID
	if uid == "" {
		uid = result.UserID
	}
	if uid == "" {
		// 🔒 Fallback: extract from JWT
		uid = extractUserIDFromJWT(result.Token)
	}

	return uid, result.Token, result.Created, nil
}

func RegisterHttp(initializer runtime.Initializer, logger runtime.Logger, nk runtime.NakamaModule) error {
	botToken := os.Getenv("TELEGRAM_BOT_TOKEN")
	if botToken == "" {
		logger.Warn("TELEGRAM_BOT_TOKEN not set — /telegram_auth endpoint disabled")
		return nil
	}

	serverKey := os.Getenv("NAKAMA_SOCKET_SERVER_KEY")
	if serverKey == "" {
		logger.Error("NAKAMA_SOCKET_SERVER_KEY not set — /telegram_auth endpoint disabled")
		return nil
	}

	return initializer.RegisterHttp("/telegram_auth", func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		var req authRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, `{"error":"invalid json"}`, http.StatusBadRequest)
			return
		}
		if req.InitData == "" {
			http.Error(w, `{"error":"init_data required"}`, http.StatusBadRequest)
			return
		}

		initData, err := ValidateInitData(req.InitData, botToken, 24*time.Hour)
		if err != nil {
			logger.Warn("Telegram initData invalid: %v", err)
			http.Error(w, `{"error":"invalid init_data"}`, http.StatusUnauthorized)
			return
		}

		customID := fmt.Sprintf("tg:%d", initData.User.ID)

		userID, token, created, err := authenticateCustomViaREST(customID, serverKey)
		if err != nil {
			logger.Error("authenticateCustomViaREST failed: %v", err)
			http.Error(w, `{"error":"auth failed"}`, http.StatusInternalServerError)
			return
		}

		if !strings.HasPrefix(token, "eyJ") {
			logger.Error("CRITICAL: REST auth returned non-JWT token: len=%d", len(token))
			http.Error(w, `{"error":"invalid token"}`, http.StatusInternalServerError)
			return
		}

		if userID == "" {
			logger.Error("CRITICAL: empty userID after auth (token len=%d)", len(token))
			http.Error(w, `{"error":"invalid user id"}`, http.StatusInternalServerError)
			return
		}

		logger.Info("REST auth OK: userID=%s token_len=%d created=%v", userID, len(token), created)

		desiredUsername := strings.TrimSpace(initData.User.Username)
		if desiredUsername == "" {
			desiredUsername = strings.TrimSpace(initData.User.FirstName)
		}

		meta := map[string]interface{}{
			"telegram_id":       initData.User.ID,
			"telegram_username": initData.User.Username,
			"first_name":        initData.User.FirstName,
			"last_name":         initData.User.LastName,
			"language_code":     initData.User.LanguageCode,
			"is_premium":        initData.User.IsPremium,
			"photo_url":         initData.User.PhotoURL,
			"start_param":       initData.StartParam,
		}

		finalUsername := ""
		if desiredUsername != "" {
			if err := nk.AccountUpdateId(ctx, userID, desiredUsername, meta,
				initData.User.FirstName, "", "", initData.User.LanguageCode, initData.User.PhotoURL); err != nil {
				logger.Warn("AccountUpdateId with username=%q failed: %v", desiredUsername, err)
				if err2 := nk.AccountUpdateId(ctx, userID, "", meta,
					initData.User.FirstName, "", "", initData.User.LanguageCode, initData.User.PhotoURL); err2 != nil {
					logger.Warn("AccountUpdateId (meta only) failed: %v", err2)
				}
			} else {
				finalUsername = desiredUsername
				logger.Info("AccountUpdateId OK: userID=%s username=%q", userID, desiredUsername)
			}
		} else {
			if err := nk.AccountUpdateId(ctx, userID, "", meta,
				initData.User.FirstName, "", "", initData.User.LanguageCode, initData.User.PhotoURL); err != nil {
				logger.Warn("AccountUpdateId (meta only) failed: %v", err)
			}
		}

		resp := authResponse{
			Token:    token,
			UserID:   userID,
			Username: finalUsername,
			Created:  created,
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(resp)
	}, http.MethodPost)
}
