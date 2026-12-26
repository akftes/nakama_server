package backgammon

import "testing"

func TestGetValidMoves_InitialSetup(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}
	
	moves := g.GetValidMoves(Player1)
	if len(moves) == 0 {
		t.Fatal("expected some valid moves in initial setup with [3,5]")
	}
	
	// بررسی: از خانه 16 (index) با تاس 3 → 13
	found := false
	for _, m := range moves {
		if m.From == 16 && m.To == 13 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected move 16→13 with die=3, moves=%+v", moves)
	}
}

func TestGetValidMoves_BarEntry(t *testing.T) {
	g := NewGame(Player1)
	g.Board[BarIndex] = 1 // یک مهره سفید روی میله
	g.Board[0] = 1        // یک مهره سفید کمتر روی خانه 0
	g.Dice = []int{3, 5}
	
	moves := g.GetValidMoves(Player1)
	if len(moves) == 0 {
		t.Fatal("expected bar entry moves")
	}
	
	// همه‌ی حرکت‌ها باید از BarIndex باشند
	for _, m := range moves {
		if m.From != BarIndex {
			t.Fatalf("all moves must be from bar, got %+v", m)
		}
	}
	
	// 24-3 = 21 و 24-5 = 19
	expected := map[int]bool{21: true, 19: true}
	for _, m := range moves {
		if !expected[m.To] {
			t.Fatalf("unexpected destination: %d", m.To)
		}
	}
}

func TestGetValidMoves_BearOff(t *testing.T) {
	g := NewGame(Player1)
	g.Board = Board{}
	g.Board[0] = 1 // یک مهره سفید در خانه 1 (نزدیک‌ترین به خروج)
	g.Board[23] = -15
	g.Dice = []int{1, 5}
	
	moves := g.GetValidMoves(Player1)
	
	// باید حرکت bear-off از 0 با تاس 1 داشته باشیم (exact)
	foundExact := false
	for _, m := range moves {
		if m.From == 0 && m.To == -1 {
			foundExact = true
			break
		}
	}
	if !foundExact {
		t.Fatalf("expected bear-off from 0 with die=1, moves=%+v", moves)
	}
}

func TestGetValidMoves_NoDice(t *testing.T) {
	g := NewGame(Player1)
	if len(g.GetValidMoves(Player1)) > 0 {
		t.Fatal("expected no moves when dice empty")
	}
}

func TestGetValidMoves_WrongTurn(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}
	if len(g.GetValidMoves(Player2)) > 0 {
		t.Fatal("expected no moves for non-current player")
	}
}
