package backgammon

// DetectGammonType — determines the win type based on final board state.
// Returns:
//   1 = normal win (loser has at least 1 checker borne off)
//   2 = gammon (loser has 0 borne off, all checkers in own home or higher)
//   3 = backgammon (loser has 0 borne off AND checker on bar OR in winner's home)
func DetectGammonType(g *Game) int {
	if g.Winner == 0 {
		return 1
	}
	loser := -g.Winner

	// If loser has any checker borne off → normal win
	if g.Board.OnBoardCount(loser) < CheckersPerPlayer {
		return 1
	}

	// Backgammon: loser on bar
	if g.Board[BarIndex]*loser > 0 {
		return 3
	}

	// Backgammon: loser in winner's home
	if g.Winner == Player1 {
		// winner = white; winner's home = indices 0-5
		// loser = black (negative); check for black checkers at 0-5
		for i := 0; i < 6; i++ {
			if g.Board[i] < 0 {
				return 3
			}
		}
	} else {
		// winner = black; winner's home = indices 18-23
		// loser = white (positive); check for white checkers at 18-23
		for i := 18; i < 24; i++ {
			if g.Board[i] > 0 {
				return 3
			}
		}
	}

	return 2
}
