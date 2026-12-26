package backgammon

const (
	Player1 = 1
	Player2 = -1
)

type UndoEntry struct {
	Player      int
	BoardBefore Board
	DiceBefore  []int
	From        int
	To          int
	Hit         bool
	BorneOff    bool
}

type Game struct {
	Board       Board
	CurrentTurn int
	Dice        []int
	Winner      int
	LastMove    *UndoEntry

	CubeValue     int
	CubeOwner     int
	DoubleOffered int
}

func NewGame(firstPlayer int) *Game {
	return &Game{
		Board:         NewBoard(),
		CurrentTurn:   firstPlayer,
		Dice:          nil,
		Winner:        0,
		LastMove:      nil,
		CubeValue:     1,
		CubeOwner:     0,
		DoubleOffered: 0,
	}
}

func (g *Game) RollDice() ([]int, error) {
	if g.DoubleOffered != 0 {
		return nil, ErrWaitingDoubleResponse
	}
	if len(g.Dice) > 0 {
		return nil, ErrDiceAlreadyRolled
	}
	if g.Winner != 0 {
		return nil, ErrGameOver
	}
	g.LastMove = nil
	dice, err := SecureRollPair()
	if err != nil {
		return nil, err
	}
	g.Dice = dice
	return dice, nil
}

func (g *Game) ApplyMove(player, from, to int) (*MoveResult, error) {
	if g.Winner != 0 {
		return nil, ErrGameOver
	}
	if player != g.CurrentTurn {
		return nil, ErrNotYourTurn
	}
	if len(g.Dice) == 0 {
		return nil, ErrNoMatchingDie
	}

	boardBefore := g.Board
	diceBefore := append([]int(nil), g.Dice...)

	result, err := g.Board.ApplyMove(player, from, to, g.Dice)
	if err != nil {
		return nil, err
	}

	g.Board = result.Board
	g.Dice = result.Dice

	g.LastMove = &UndoEntry{
		Player:      player,
		BoardBefore: boardBefore,
		DiceBefore:  diceBefore,
		From:        from,
		To:          to,
		Hit:         result.Hit,
		BorneOff:    result.BorneOff,
	}

	// 🔒 FIX: reliable win check via OnBoardCount (works when both have borne off)
	if g.Board.AllBorneOff(Player1) {
		g.Winner = Player1
	} else if g.Board.AllBorneOff(Player2) {
		g.Winner = Player2
	}

	return result, nil
}

func (g *Game) CanUndo(player int) bool {
	if g.Winner != 0 {
		return false
	}
	if g.LastMove == nil {
		return false
	}
	if g.LastMove.Player != player {
		return false
	}
	if g.LastMove.Hit || g.LastMove.BorneOff {
		return false
	}
	if len(g.Dice) == 0 {
		return false
	}
	return true
}

func (g *Game) UndoMove(player int) (*UndoEntry, error) {
	if !g.CanUndo(player) {
		return nil, ErrCannotUndo
	}
	entry := g.LastMove
	g.Board = entry.BoardBefore
	g.Dice = entry.DiceBefore
	g.LastMove = nil
	return entry, nil
}

func (g *Game) CanOfferDouble(player int) bool {
	if g.Winner != 0 {
		return false
	}
	if player != g.CurrentTurn {
		return false
	}
	if len(g.Dice) > 0 {
		return false
	}
	if g.DoubleOffered != 0 {
		return false
	}
	if g.CubeOwner != 0 && g.CubeOwner != player {
		return false
	}
	if g.CubeValue >= 64 {
		return false
	}
	return true
}

func (g *Game) OfferDouble(player int) error {
	if !g.CanOfferDouble(player) {
		return ErrCannotDouble
	}
	g.DoubleOffered = player
	return nil
}

func (g *Game) CanRespondDouble(player int) bool {
	if g.Winner != 0 {
		return false
	}
	if g.DoubleOffered == 0 {
		return false
	}
	if g.DoubleOffered == player {
		return false
	}
	return true
}

func (g *Game) AcceptDouble(player int) error {
	if !g.CanRespondDouble(player) {
		return ErrNoDoubleOffered
	}
	g.CubeValue *= 2
	g.CubeOwner = player
	g.DoubleOffered = 0
	return nil
}

func (g *Game) DropDouble(player int) (winner int, cubeValue int, err error) {
	if !g.CanRespondDouble(player) {
		return 0, 0, ErrNoDoubleOffered
	}
	winner = g.DoubleOffered
	cubeValue = g.CubeValue
	g.Winner = winner
	g.DoubleOffered = 0
	return winner, cubeValue, nil
}

func (g *Game) EndTurn() {
	if g.Winner == 0 {
		g.endTurn()
	}
}

func (g *Game) endTurn() {
	g.Dice = nil
	if g.CurrentTurn == Player1 {
		g.CurrentTurn = Player2
	} else {
		g.CurrentTurn = Player1
	}
}

func (g *Game) HasMovesLeft() bool {
	if len(g.Dice) == 0 {
		return false
	}
	player := g.CurrentTurn
	allInHome := g.Board.AllInHome(player)
	for from := 0; from <= BarIndex; from++ {
		for _, die := range g.Dice {
			if allInHome && from < BoardSize {
				inHome := (player == Player1 && from < 6) || (player == Player2 && from >= 18)
				if inHome {
					if _, err := g.Board.ApplyMove(player, from, -1, []int{die}); err == nil {
						return true
					}
				}
			}
			var to int
			if from == BarIndex {
				if player == Player1 {
					to = 24 - die
				} else {
					to = die - 1
				}
			} else {
				to = from - die*player
			}
			if to >= 0 && to < BoardSize {
				if _, err := g.Board.ApplyMove(player, from, to, []int{die}); err == nil {
					return true
				}
			}
		}
	}
	return false
}
// Move یک حرکت مجاز از مبدأ به مقصد.
type Move struct {
	From int `json:"from"`
	To   int `json:"to"`
}

// GetValidMoves تمام حرکت‌های مجاز بازیکن را با تاس‌های فعلی برمی‌گرداند.
// - اگر بازیکن روی میله مهره دارد، فقط ورود از میله مجاز است.
// - اگر تاس‌های فعلی خالی باشد، لیست خالی برمی‌گرداند.
// - حرکات Bear-off با `To = -1` نمایش داده می‌شوند.
func (g *Game) GetValidMoves(player int) []Move {
	if g.Winner != 0 || len(g.Dice) == 0 || player != g.CurrentTurn {
		return nil
	}
	
	// اگر روی میله مهره داریم، فقط ورود از میله مجاز است
	if g.Board[BarIndex]*player > 0 {
		return g.validBarEntries(player)
	}
	
	// اول حرکات عادی
	moves := g.validRegularMoves(player)
	
	// اگر بازیکن می‌تواند bear-off کند، آن‌ها را هم اضافه کن
	if g.Board.AllInHome(player) {
		bearOffs := g.validBearOffs(player)
		moves = append(moves, bearOffs...)
	}
	
	return moves
}

// validBarEntries حرکات مجاز برای ورود از میله.
func (g *Game) validBarEntries(player int) []Move {
	var result []Move
	seen := make(map[int]bool) // جلوگیری از تکرار تاس یکسان
	
	for _, die := range g.Dice {
		if seen[die] {
			continue
		}
		seen[die] = true
		
		var to int
		if player == 1 {
			to = 24 - die
		} else {
			to = die - 1
		}
		if to < 0 || to >= BoardSize {
			continue
		}
		// مقصد نباید ۲+ مهره حریف داشته باشد
		if g.Board[to]*player < -1 {
			continue
		}
		result = append(result, Move{From: BarIndex, To: to})
	}
	return result
}

// validRegularMoves حرکات عادی روی صفحه (بدون میله).
func (g *Game) validRegularMoves(player int) []Move {
	var result []Move
	
	for from := 0; from < BoardSize; from++ {
		if g.Board[from]*player <= 0 {
			continue // مهره‌ی خودمان نیست
		}
		
		seen := make(map[int]bool)
		for _, die := range g.Dice {
			if seen[die] {
				continue
			}
			seen[die] = true
			
			var to int
			if player == 1 {
				to = from - die
			} else {
				to = from + die
			}
			if to < 0 || to >= BoardSize {
				continue
			}
			// مقصد نباید ۲+ مهره حریف داشته باشد
			if g.Board[to]*player < -1 {
				continue
			}
			result = append(result, Move{From: from, To: to})
		}
	}
	return result
}

// validBearOffs حرکات مجاز برای خروج مهره از صفحه.
func (g *Game) validBearOffs(player int) []Move {
	var result []Move
	
	// محدوده‌ی خانه‌ی خودی
	start, end := 0, 6
	if player == -1 {
		start, end = 18, 24
	}
	
	for from := start; from < end; from++ {
		if g.Board[from]*player <= 0 {
			continue
		}
		
		seen := make(map[int]bool)
		for _, die := range g.Dice {
			if seen[die] {
				continue
			}
			seen[die] = true
			
			// فاصله‌ی دقیق
			var exactDistance int
			if player == 1 {
				exactDistance = from + 1
			} else {
				exactDistance = 24 - from
			}
			
			canBearOff := false
			if die == exactDistance {
				canBearOff = true
			} else if die > exactDistance {
				// مجاز به شرطی که بالاترین مهره باشیم
				isHighest := true
				if player == 1 {
					for i := 0; i < from; i++ {
						if g.Board[i] > 0 {
							isHighest = false
							break
						}
					}
				} else {
					for i := from + 1; i < BoardSize; i++ {
						if g.Board[i] < 0 {
							isHighest = false
							break
						}
					}
				}
				if isHighest {
					canBearOff = true
				}
			}
			
			if canBearOff {
				result = append(result, Move{From: from, To: -1})
			}
		}
	}
	return result
}
