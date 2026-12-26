package backgammon

import "testing"

func TestDetectGammon_Normal(t *testing.T) {
	g := NewGame(Player1)
	g.Winner = Player1
	g.Board = Board{}
	g.Board[18] = -12
	g.Board[BorneOffIndex] = -3
	if DetectGammonType(g) != 1 {
		t.Fatalf("expected normal (1), got %d", DetectGammonType(g))
	}
}

func TestDetectGammon_Gammon(t *testing.T) {
	g := NewGame(Player1)
	g.Winner = Player1
	g.Board = Board{}
	g.Board[18] = -8
	g.Board[23] = -7
	if DetectGammonType(g) != 2 {
		t.Fatalf("expected gammon (2), got %d", DetectGammonType(g))
	}
}

func TestDetectGammon_Backgammon_Bar(t *testing.T) {
	g := NewGame(Player1)
	g.Winner = Player1
	g.Board = Board{}
	g.Board[BarIndex] = -1
	g.Board[18] = -7
	g.Board[23] = -7
	if DetectGammonType(g) != 3 {
		t.Fatalf("expected backgammon (3), got %d", DetectGammonType(g))
	}
}

func TestDetectGammon_Backgammon_InWinnerHome(t *testing.T) {
	g := NewGame(Player1)
	g.Winner = Player1
	g.Board = Board{}
	g.Board[0] = -1
	g.Board[18] = -7
	g.Board[23] = -7
	if DetectGammonType(g) != 3 {
		t.Fatalf("expected backgammon (3), got %d", DetectGammonType(g))
	}
}

func TestAllBorneOff_BothHaveOff(t *testing.T) {
	// 🔒 Test OnBoardCount / AllBorneOff directly (no b[25] needed)
	// White: 0 on board → all 15 borne off
	// Black: 3 on board at 18 → not all borne off
	b := Board{}
	b[18] = -3

	if !b.AllBorneOff(Player1) {
		t.Fatalf("white should be all borne off (0 on board, got %d)", b.OnBoardCount(Player1))
	}
	if b.AllBorneOff(Player2) {
		t.Fatalf("black should NOT be all borne off (has %d on board)", b.OnBoardCount(Player2))
	}

	// Verify OnBoardCount itself
	if b.OnBoardCount(Player1) != 0 {
		t.Fatalf("OnBoardCount(Player1) should be 0, got %d", b.OnBoardCount(Player1))
	}
	if b.OnBoardCount(Player2) != 3 {
		t.Fatalf("OnBoardCount(Player2) should be 3, got %d", b.OnBoardCount(Player2))
	}
}
