package transport

import "encoding/json"

type ActionType string

const (
	ActionRollDice     ActionType = "roll_dice"
	ActionMovePiece    ActionType = "move_piece"
	ActionForfeit      ActionType = "forfeit"
	ActionUndoMove     ActionType = "undo_move"
	ActionOfferDouble  ActionType = "offer_double"
	ActionAcceptDouble ActionType = "accept_double"
	ActionDropDouble   ActionType = "drop_double"
	ActionChat         ActionType = "chat" // 🔒 NEW
)

func (a ActionType) IsValid() bool {
	switch a {
	case ActionRollDice, ActionMovePiece, ActionForfeit, ActionUndoMove,
		ActionOfferDouble, ActionAcceptDouble, ActionDropDouble, ActionChat:
		return true
	}
	return false
}

type ClientMessage struct {
	Action ActionType      `json:"action"`
	Data   json.RawMessage `json:"data,omitempty"`
}

type MovePieceData struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// 🔒 Chat input
type ChatActionData struct {
	Text string `json:"text"`
}

// 🔒 Chat output
type ChatMessageData struct {
	SenderID   string `json:"sender_id"`
	SenderName string `json:"sender_name"`
	Text       string `json:"text"`
	Timestamp  int64  `json:"timestamp"`
}

type ServerMessage struct {
	Type string      `json:"type"`
	Data interface{} `json:"data,omitempty"`
}

type GameStartData struct {
	PlayerIDs   []string `json:"player_ids"`
	CurrentTurn string   `json:"current_turn"`
	Board       [26]int  `json:"board"`
	BetAmount   int64    `json:"bet_amount"`
	CubeValue   int      `json:"cube_value"`
	CubeOwner   string   `json:"cube_owner"`
}

type DiceRolledData struct {
	Dice       []int    `json:"dice"`
	NextTurn   string   `json:"next_turn"`
	Roller     string   `json:"roller"`
	NoMoves    bool     `json:"no_moves,omitempty"`
	ValidMoves []MoveDto `json:"valid_moves,omitempty"` // 🔒 لیست حرکت‌های مجاز
}

// MoveDto ساختار ساده برای انتقال در JSON.
type MoveDto struct {
	From int `json:"from"`
	To   int `json:"to"`
}

type MoveAppliedData struct {
	From     int     `json:"from"`
	To       int     `json:"to"`
	DieUsed  int     `json:"die_used"`
	Board    [26]int `json:"board"`
	NextTurn string  `json:"next_turn"`
	CanUndo  bool    `json:"can_undo"`
}

type MoveUndoneData struct {
	From     int     `json:"from"`
	To       int     `json:"to"`
	Board    [26]int `json:"board"`
	Dice     []int   `json:"dice"`
	NextTurn string  `json:"next_turn"`
}

type GameEndedData struct {
	Winner     string `json:"winner"`
	Reason     string `json:"reason"`
	CubeValue  int    `json:"cube_value"`
	GammonType int    `json:"gammon_type"` // 🔒 NEW: 1=normal, 2=gammon, 3=backgammon
}

type ErrorData struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type DoubleOfferedData struct {
	OfferedBy string `json:"offered_by"`
	CubeValue int    `json:"cube_value"`
	NewValue  int    `json:"new_value"`
}

type DoubleAcceptedData struct {
	AcceptedBy string `json:"accepted_by"`
	CubeValue  int    `json:"cube_value"`
	CubeOwner  string `json:"cube_owner"`
	NextTurn   string `json:"next_turn"`
}

type TurnTimedOutData struct {
	TimedOutUser   string `json:"timed_out_user"`
	NextTurn       string `json:"next_turn"`
	AutoPassStreak int    `json:"auto_pass_streak"`
	MaxAutoPass    int    `json:"max_auto_pass"`
}
