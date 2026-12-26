package telegram

import (
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strings"
	"testing"
	"time"
)

const testBotToken = "123456:TEST_TOKEN"

func signInitData(botToken string, fields map[string]string) string {
	pairs := make([]string, 0, len(fields))
	for k, v := range fields {
		pairs = append(pairs, k+"="+v)
	}
	sort.Strings(pairs)
	dataCheckString := strings.Join(pairs, "\n")

	secretKey := hmacSHA256([]byte("WebAppData"), []byte(botToken))
	hash := hex.EncodeToString(hmacSHA256(secretKey, []byte(dataCheckString)))

	q := url.Values{}
	for k, v := range fields {
		q.Set(k, v)
	}
	q.Set("hash", hash)
	return q.Encode()
}

func TestValidateInitData_Valid(t *testing.T) {
	userJSON := `{"id":123456789,"first_name":"Test","username":"testuser","language_code":"en"}`
	initData := signInitData(testBotToken, map[string]string{
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"user":      userJSON,
		"auth_date": fmt.Sprintf("%d", time.Now().Unix()),
	})

	result, err := ValidateInitData(initData, testBotToken, 24*time.Hour)
	if err != nil {
		t.Fatalf("expected valid, got: %v", err)
	}
	if result.User.ID != 123456789 {
		t.Fatalf("user id = %d", result.User.ID)
	}
	if result.User.Username != "testuser" {
		t.Fatalf("username = %q", result.User.Username)
	}
}

func TestValidateInitData_InvalidHash(t *testing.T) {
	userJSON := `{"id":123456789,"first_name":"Test"}`
	initData := signInitData("wrong-token", map[string]string{
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"user":      userJSON,
		"auth_date": fmt.Sprintf("%d", time.Now().Unix()),
	})
	if _, err := ValidateInitData(initData, testBotToken, 24*time.Hour); err == nil {
		t.Fatal("expected error for wrong token")
	}
}

func TestValidateInitData_Expired(t *testing.T) {
	userJSON := `{"id":123456789,"first_name":"Test"}`
	initData := signInitData(testBotToken, map[string]string{
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"user":      userJSON,
		"auth_date": fmt.Sprintf("%d", time.Now().Add(-48*time.Hour).Unix()),
	})
	if _, err := ValidateInitData(initData, testBotToken, 24*time.Hour); err == nil {
		t.Fatal("expected error for expired initData")
	}
}

func TestValidateInitData_MissingUser(t *testing.T) {
	initData := signInitData(testBotToken, map[string]string{
		"query_id":  "AAHdF6IQAAAAAN0XohDhrOrc",
		"auth_date": fmt.Sprintf("%d", time.Now().Unix()),
	})
	if _, err := ValidateInitData(initData, testBotToken, 24*time.Hour); err == nil {
		t.Fatal("expected error for missing user")
	}
}
