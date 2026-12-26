package backgammon

import "testing"

// ========== تست‌های پایه ==========

func TestNewBoard(t *testing.T) {
	b := NewBoard()
	if err := b.Validate(); err != nil {
		t.Fatalf("invalid board: %v", err)
	}
	if b[0] != 2 || b[11] != 5 || b[23] != -2 {
		t.Fatal("initial setup wrong")
	}
}

func TestRollDice(t *testing.T) {
	g := NewGame(Player1)
	dice, err := g.RollDice()
	if err != nil {
		t.Fatal(err)
	}
	if len(dice) < 2 {
		t.Fatalf("expected 2+ dice, got %d", len(dice))
	}
}

func TestBasicMove(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}
	before := g.Board[16]
	result, err := g.ApplyMove(Player1, 16, 13)
	if err != nil {
		t.Fatalf("move failed: %v", err)
	}
	if g.Board[16] != before-1 {
		t.Fatal("source not decremented")
	}
	if result == nil {
		t.Fatal("no result")
	}
}

// ========== تست‌های Undo ==========

func TestUndoMove(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}

	_, err := g.ApplyMove(Player1, 16, 13)
	if err != nil {
		t.Fatalf("move1 failed: %v", err)
	}
	if !g.CanUndo(Player1) {
		t.Fatal("should be able to undo after first move")
	}

	entry, err := g.UndoMove(Player1)
	if err != nil {
		t.Fatalf("undo failed: %v", err)
	}
	if entry.From != 16 || entry.To != 13 {
		t.Fatalf("undo entry wrong: %+v", entry)
	}
	if len(g.Dice) != 2 {
		t.Fatalf("dice should be [3,5], got %v", g.Dice)
	}
	if g.Board[16] != 3 {
		t.Fatalf("board not restored: Board[16]=%d", g.Board[16])
	}

	// هر دو تاس را بازی کنیم
	_, err = g.ApplyMove(Player1, 16, 13)
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.ApplyMove(Player1, 18, 13)
	if err != nil {
		t.Fatal(err)
	}

	if g.CanUndo(Player1) {
		t.Fatal("should NOT be able to undo after both dice used")
	}
	if _, err := g.UndoMove(Player1); err == nil {
		t.Fatal("undo should fail")
	}
}

func TestUndoAfterHitNotAllowed(t *testing.T) {
	g := NewGame(Player1)
	g.Board[5] = -1
	g.Board[16] = 1
	g.Dice = []int{11, 3}

	_, err := g.ApplyMove(Player1, 16, 5)
	if err != nil {
		t.Fatalf("hit move failed: %v", err)
	}

	if g.CanUndo(Player1) {
		t.Fatal("should NOT be able to undo after hit")
	}
}

func TestUndoAfterBearOffNotAllowed(t *testing.T) {
	g := NewGame(Player1)
	g.Board = Board{}
	g.Board[0] = 15
	g.Board[23] = -15
	g.Dice = []int{1, 3}

	_, err := g.ApplyMove(Player1, 0, -1)
	if err != nil {
		t.Fatalf("bearoff move failed: %v", err)
	}

	if g.CanUndo(Player1) {
		t.Fatal("should NOT be able to undo after bearoff")
	}
}

func TestUndoAfterBothDiceAndEndTurn(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}

	_, err := g.ApplyMove(Player1, 16, 13)
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.ApplyMove(Player1, 18, 13)
	if err != nil {
		t.Fatal(err)
	}

	g.EndTurn()

	if g.CurrentTurn != Player2 {
		t.Fatalf("turn should be Player2, got %d", g.CurrentTurn)
	}
	if g.CanUndo(Player1) {
		t.Fatal("P1 should NOT undo after both dice + EndTurn")
	}
	if g.CanUndo(Player2) {
		t.Fatal("P2 should NOT undo P1's move")
	}
	if _, err := g.UndoMove(Player1); err == nil {
		t.Fatal("UndoMove should fail")
	}
}

func TestUndoEntryHasPlayer(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}

	g.ApplyMove(Player1, 16, 13)

	if g.LastMove == nil {
		t.Fatal("LastMove should be set")
	}
	if g.LastMove.Player != Player1 {
		t.Fatalf("LastMove.Player = %d, want %d", g.LastMove.Player, Player1)
	}
}

// ========== تست‌های Auto-Pass ==========

func TestNoMovesScenario(t *testing.T) {
	// سفید ۱ مهره روی میله، ۱۴ مهره خارج. همه‌ی ورودی‌های سفید (18-23) بلاک.
	g := NewGame(Player1)
	g.Board = Board{}
	g.Board[BarIndex] = 1
	g.Board[BorneOffIndex] = 14
	for i := 18; i <= 23; i++ {
		g.Board[i] = -2
	}
	g.Board[0] = -3

	g.CurrentTurn = Player1
	g.Dice = []int{1, 2}

	if g.HasMovesLeft() {
		t.Fatal("white should have no valid moves (on bar, all entries blocked)")
	}

	g.EndTurn()

	if g.CurrentTurn != Player2 {
		t.Fatalf("turn should be Player2 after auto-pass, got %d", g.CurrentTurn)
	}
	if len(g.Dice) != 0 {
		t.Fatalf("dice should be cleared, got %v", g.Dice)
	}
}

func TestNoMovesWhenBlocked(t *testing.T) {
	// 🔒 سناریوی واقعاً بلاک‌شده: 15 مهره سفید در خانه 5، 3 مهره سیاه در هر یک
	// از 5 خانه‌ی مقابل (0-4). تاس [1,2] — نه bear-off (exact=6)، نه حرکت عادی.
	g := NewGame(Player1)
	g.Board = Board{}
	g.Board[5] = 15
	for i := 0; i < 5; i++ {
		g.Board[i] = -3
	}
	g.CurrentTurn = Player1
	g.Dice = []int{1, 2}

	if g.HasMovesLeft() {
		t.Fatal("white should have no valid moves")
	}
}

func TestHasMovesLeftNormal(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}

	if !g.HasMovesLeft() {
		t.Fatal("white should have moves in initial setup with dice [3,5]")
	}
}

func TestHasMovesLeftAfterDoubleExhausted(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 3, 3, 3}

	_, err := g.ApplyMove(Player1, 18, 15)
	if err != nil {
		t.Fatal(err)
	}
	_, err = g.ApplyMove(Player1, 15, 12)
	if err == nil {
		t.Fatal("move should be blocked")
	}

	if !g.HasMovesLeft() {
		t.Fatal("should still have moves (16→13 or 11→8)")
	}
}

// ========== تست Bear-Off با Excess Die (باگ FIX شده) ==========

func TestBearOffWithExcessDie(t *testing.T) {
	// 🔒 تست باگ FIX شده: 1 مهره سفید در 0، 14 مهره bear-off شده.
	// die=6 (excess، چون exact=1) باید bear-off را مجاز کند.
	g := NewGame(Player1)
	g.Board = Board{}
	g.Board[0] = 1
	g.Board[BorneOffIndex] = 14
	g.CurrentTurn = Player1
	g.Dice = []int{6, 5}

	if !g.HasMovesLeft() {
		t.Fatal("should have bear-off move (excess die from position 0)")
	}

	result, err := g.ApplyMove(Player1, 0, -1)
	if err != nil {
		t.Fatalf("bear-off with excess die failed: %v", err)
	}
	if !result.BorneOff {
		t.Fatal("expected BorneOff=true")
	}
	if g.Board[BorneOffIndex] != 15 {
		t.Fatalf("expected 15 borne off, got %d", g.Board[BorneOffIndex])
	}
}

// ========== تست‌های Doubling Cube ==========

func TestDoublingCubeInitial(t *testing.T) {
	g := NewGame(Player1)
	if g.CubeValue != 1 {
		t.Fatalf("CubeValue should be 1, got %d", g.CubeValue)
	}
	if g.CubeOwner != 0 {
		t.Fatalf("CubeOwner should be 0 (centered), got %d", g.CubeOwner)
	}
	if g.DoubleOffered != 0 {
		t.Fatalf("DoubleOffered should be 0, got %d", g.DoubleOffered)
	}
}

func TestOfferDouble(t *testing.T) {
	g := NewGame(Player1)
	if !g.CanOfferDouble(Player1) {
		t.Fatal("Player1 should be able to offer at start of turn")
	}
	if err := g.OfferDouble(Player1); err != nil {
		t.Fatalf("OfferDouble failed: %v", err)
	}
	if g.DoubleOffered != Player1 {
		t.Fatalf("DoubleOffered should be Player1, got %d", g.DoubleOffered)
	}
}

func TestCannotOfferAfterRoll(t *testing.T) {
	g := NewGame(Player1)
	g.Dice = []int{3, 5}
	if g.CanOfferDouble(Player1) {
		t.Fatal("should NOT offer after rolling")
	}
}

func TestCannotOfferWhenOpponentOwnsCube(t *testing.T) {
	g := NewGame(Player1)
	g.CubeOwner = Player2
	if g.CanOfferDouble(Player1) {
		t.Fatal("Player1 should NOT offer when Player2 owns cube")
	}
}

func TestCanOfferWhenOwnsCube(t *testing.T) {
	g := NewGame(Player1)
	g.CubeOwner = Player1
	if !g.CanOfferDouble(Player1) {
		t.Fatal("Player1 SHOULD offer when owns cube")
	}
}

func TestAcceptDouble(t *testing.T) {
	g := NewGame(Player1)
	g.OfferDouble(Player1)
	if err := g.AcceptDouble(Player2); err != nil {
		t.Fatalf("AcceptDouble failed: %v", err)
	}
	if g.CubeValue != 2 {
		t.Fatalf("CubeValue should be 2, got %d", g.CubeValue)
	}
	if g.CubeOwner != Player2 {
		t.Fatalf("CubeOwner should be Player2, got %d", g.CubeOwner)
	}
	if g.DoubleOffered != 0 {
		t.Fatalf("DoubleOffered should be cleared, got %d", g.DoubleOffered)
	}
}

func TestDropDouble(t *testing.T) {
	g := NewGame(Player1)
	g.OfferDouble(Player1)
	winner, cubeValue, err := g.DropDouble(Player2)
	if err != nil {
		t.Fatalf("DropDouble failed: %v", err)
	}
	if winner != Player1 {
		t.Fatalf("Winner should be Player1, got %d", winner)
	}
	if cubeValue != 1 {
		t.Fatalf("CubeValue should stay 1, got %d", cubeValue)
	}
	if g.Winner != Player1 {
		t.Fatalf("Game.Winner should be Player1, got %d", g.Winner)
	}
}

func TestDropAfterAcceptedDouble(t *testing.T) {
	g := NewGame(Player1)
	g.OfferDouble(Player1)
	g.AcceptDouble(Player2) // cube=2, owner=P2
	g.EndTurn()
	g.OfferDouble(Player2)
	winner, cubeValue, err := g.DropDouble(Player1)
	if err != nil {
		t.Fatalf("DropDouble failed: %v", err)
	}
	if winner != Player2 {
		t.Fatalf("Winner should be Player2, got %d", winner)
	}
	if cubeValue != 2 {
		t.Fatalf("CubeValue should stay 2, got %d", cubeValue)
	}
}

func TestCannotAcceptOwnOffer(t *testing.T) {
	g := NewGame(Player1)
	g.OfferDouble(Player1)
	if err := g.AcceptDouble(Player1); err == nil {
		t.Fatal("Player1 should NOT accept own offer")
	}
}

func TestCannotOfferTwice(t *testing.T) {
	g := NewGame(Player1)
	g.OfferDouble(Player1)
	if g.CanOfferDouble(Player1) {
		t.Fatal("Player1 should NOT offer twice in a row")
	}
}
