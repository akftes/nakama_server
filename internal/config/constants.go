package config

import (
	"os"
	"strconv"
)

const (
	OpGameStart          int64 = 1
	OpGameAborted        int64 = 2
	OpDiceRolled         int64 = 3
	OpMoveApplied        int64 = 4
	OpGameEnded          int64 = 5
	OpError              int64 = 6
	OpPlayerDisconnected int64 = 7
	OpMoveUndone         int64 = 8
	OpDoubleOffered      int64 = 9
	OpDoubleAccepted     int64 = 10
	OpDoubleDropped      int64 = 11
	OpTurnTimedOut       int64 = 12
	OpChatMessage        int64 = 13
)

const (
	MaxBetAmount          int64 = 10_000
	MinBetAmount          int64 = 0
	MaxMessageBytes             = 4096
	MatchTickRate               = 1
	DisconnectGraceSeconds      = 30
	PreGameGraceSeconds         = 60
	MaxConsecutiveAutoPass      = 3
	StartBalanceMultiplier      = 3
	GammonMaxMultiplier         = 3
)

// 🔒 AllowedBetAmounts — میزهای مجاز (whitelist)
// هر بازیکن فقط با این مبالغ می‌تواند وارد matchmaking شود.
// - 0 = Free Play (میز تمرین، بدون شرط)
// - 1-10 = میزهای کوچک
// - 100-1000 (گام ۱۰۰) = میزهای بزرگ
// برای حذف Free Play، 0 را از این لیست پاک کنید.
var AllowedBetAmounts = []int64{
	0, // Free Play / تمرین
	1, 2, 3, 4, 5, 6, 7, 8, 9, 10,20,30,40,50,60,70,80,90,
	100, 200, 300, 400, 500, 600, 700, 800, 900, 1000,
}

// IsAllowedBet بررسی می‌کند آیا مبلغ شرط در لیست میزهای مجاز است.
func IsAllowedBet(amount int64) bool {
	for _, b := range AllowedBetAmounts {
		if b == amount {
			return true
		}
	}
	return false
}

// MinBalanceForBet حداقل موجودی لازم برای ورود به میز.
// = bet × 3 (پوشش بدترین باخت: Backgammon در cube=1)
func MinBalanceForBet(bet int64) int64 {
	return bet * StartBalanceMultiplier
}

// BetLabel نام نمایشی برای هر میز.
func BetLabel(bet int64) string {
	if bet == 0 {
		return "Free Play"
	}
	if bet == 1 {
		return "1 Coin"
	}
	return strconv.FormatInt(bet, 10) + " Coins"
}

var TurnTimerSeconds = getEnvInt("TURN_TIMER_SECONDS", 60)

func getEnvInt(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return defaultVal
}
