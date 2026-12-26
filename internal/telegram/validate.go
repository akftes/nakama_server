package telegram

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"time"
)

// User — آبجکت user داخل initData.
type User struct {
	ID           int64  `json:"id"`
	FirstName    string `json:"first_name"`
	LastName     string `json:"last_name"`
	Username     string `json:"username"`
	LanguageCode string `json:"language_code"`
	IsPremium    bool   `json:"is_premium"`
	PhotoURL     string `json:"photo_url"`
}

// InitData — initData پارس‌شده.
type InitData struct {
	QueryID      string
	AuthDate     int64
	User         User
	StartParam   string
	ChatType     string
	ChatInstance string
	Hash         string
}

// ValidateInitData امضای HMAC-SHA256 را بررسی می‌کند.
// maxAge > 0 → تازگی auth_date چک می‌شود (مثلاً 24h).
func ValidateInitData(initData, botToken string, maxAge time.Duration) (*InitData, error) {
	if initData == "" {
		return nil, errors.New("initData is empty")
	}
	if botToken == "" {
		return nil, errors.New("bot token not configured")
	}

	q, err := url.ParseQuery(initData)
	if err != nil {
		return nil, fmt.Errorf("parse initData: %w", err)
	}

	hash := q.Get("hash")
	if hash == "" {
		return nil, errors.New("hash missing")
	}

	// data_check_string: sort remaining key=value pairs, join with \n
	pairs := make([]string, 0, len(q))
	for k, vals := range q {
		if k == "hash" || k == "signature" {
			continue
		}
		if len(vals) == 0 {
			continue
		}
		pairs = append(pairs, k+"="+vals[0])
	}
	sort.Strings(pairs)
	dataCheckString := strings.Join(pairs, "\n")

	// secret_key = HMAC-SHA256("WebAppData", bot_token)
	secretKey := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	// expected_hash = HMAC-SHA256(secret_key, data_check_string)
	expectedHash := hex.EncodeToString(hmacSHA256(secretKey, []byte(dataCheckString)))

	if !hmac.Equal([]byte(expectedHash), []byte(hash)) {
		return nil, errors.New("invalid signature")
	}

	result := &InitData{
		QueryID:      q.Get("query_id"),
		StartParam:   q.Get("start_param"),
		ChatType:     q.Get("chat_type"),
		ChatInstance: q.Get("chat_instance"),
		Hash:         hash,
	}

	if authDateStr := q.Get("auth_date"); authDateStr != "" {
		var authDate int64
		if _, err := fmt.Sscanf(authDateStr, "%d", &authDate); err != nil {
			return nil, fmt.Errorf("parse auth_date: %w", err)
		}
		result.AuthDate = authDate
	}

	// تازگی (اختیاری)
	if maxAge > 0 && result.AuthDate > 0 {
		age := time.Since(time.Unix(result.AuthDate, 0))
		if age > maxAge {
			return nil, fmt.Errorf("initData too old: %v", age)
		}
	}

	if userJSON := q.Get("user"); userJSON != "" {
		if err := json.Unmarshal([]byte(userJSON), &result.User); err != nil {
			return nil, fmt.Errorf("parse user: %w", err)
		}
	}
	if result.User.ID == 0 {
		return nil, errors.New("user.id missing")
	}

	return result, nil
}

func hmacSHA256(key, msg []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(msg)
	return mac.Sum(nil)
}
