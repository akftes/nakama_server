package backgammon

import "fmt"

const (
	BoardSize         = 24
	BarIndex          = 24
	BorneOffIndex     = 25
	CheckersPerPlayer = 15
)

type Board [26]int

func NewBoard() Board {
	var b Board
	b[0] = 2
	b[11] = 5
	b[16] = 3
	b[18] = 5
	b[23] = -2
	b[12] = -5
	b[7] = -3
	b[5] = -5
	return b
}

func (b Board) Clone() Board { return b }

func (b Board) Validate() error {
	white, black := 0, 0
	for _, v := range b[:BarIndex] {
		if v > 0 {
			white += v
		} else {
			black += -v
		}
	}
	if b[BarIndex] > 0 {
		white += b[BarIndex]
	} else {
		black += -b[BarIndex]
	}
	white += b[BorneOffIndex]
	black += -b[BorneOffIndex]

	if white != CheckersPerPlayer || black != CheckersPerPlayer {
		return fmt.Errorf("invalid board: white=%d, black=%d", white, black)
	}
	return nil
}

// CountBorneOff (legacy) — unreliable when both players have borne off.
// Use OnBoardCount for game logic.
func (b Board) CountBorneOff(player int) int {
	if player == 1 {
		return b[BorneOffIndex]
	}
	return -b[BorneOffIndex]
}

// 🔒 OnBoardCount — reliable on-board count (points 0-23 + bar 24).
// 15 - OnBoardCount(player) = actual borne-off count for that player.
func (b Board) OnBoardCount(player int) int {
	count := 0
	for i := 0; i <= BarIndex; i++ {
		if player == 1 && b[i] > 0 {
			count += b[i]
		} else if player == -1 && b[i] < 0 {
			count += -b[i]
		}
	}
	return count
}

// 🔒 AllBorneOff — true if all 15 checkers of player are borne off.
func (b Board) AllBorneOff(player int) bool {
	return b.OnBoardCount(player) == 0
}

func (b Board) AllInHome(player int) bool {
	if b[BarIndex] != 0 && ((player == 1 && b[BarIndex] > 0) || (player == -1 && b[BarIndex] < 0)) {
		return false
	}
	for i := 0; i < BoardSize; i++ {
		if player == 1 {
			if i >= 6 && b[i] > 0 {
				return false
			}
		} else {
			if i < 18 && b[i] < 0 {
				return false
			}
		}
	}
	return true
}
