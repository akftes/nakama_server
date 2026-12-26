package backgammon

import "errors"

var (
	ErrInvalidMove            = errors.New("invalid move")
	ErrNotYourTurn            = errors.New("not your turn")
	ErrGameOver               = errors.New("game is over")
	ErrDiceAlreadyRolled      = errors.New("dice already rolled this turn")
	ErrCannotUndo             = errors.New("cannot undo move")
	// 🔒 Doubling cube errors
	ErrCannotDouble           = errors.New("cannot offer double")
	ErrNoDoubleOffered        = errors.New("no double offer pending")
	ErrNotYourResponse        = errors.New("not your response")
	ErrWaitingDoubleResponse  = errors.New("waiting for double response")
)
