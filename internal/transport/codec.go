package transport

import (
	"encoding/json"
	"errors"

	"github.com/akftes/nakama_server/internal/config"
)

var ErrMessageTooLarge = errors.New("message exceeds size limit")

// DecodeClientMessage ورودی خام را با محدودیت اندازه و whitelist اکشن دیکد می‌کند.
func DecodeClientMessage(raw []byte) (*ClientMessage, error) {
	if len(raw) > config.MaxMessageBytes {
		return nil, ErrMessageTooLarge
	}
	var m ClientMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, errors.New("invalid json")
	}
	if !m.Action.IsValid() {
		return nil, errors.New("unknown action")
	}
	return &m, nil
}

// Encode پیام خروجی به JSON.
func Encode(msg *ServerMessage) ([]byte, error) {
	return json.Marshal(msg)
}
