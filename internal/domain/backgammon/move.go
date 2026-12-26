package backgammon

import "errors"

var (
	ErrNotYourChecker    = errors.New("not your checker")
	ErrNoCheckerAtPoint  = errors.New("no checker at source point")
	ErrBlocked           = errors.New("destination is blocked")
	ErrInvalidDirection  = errors.New("invalid direction")
	ErrNoMatchingDie     = errors.New("no die matches this move")
	ErrMustEnterFromBar  = errors.New("must enter checkers from bar first")
	ErrCannotBearOff     = errors.New("cannot bear off yet")
	ErrInvalidBearOff    = errors.New("invalid bear off")
	ErrInvalidCoordinate = errors.New("invalid coordinate")
)

// MoveResult نتیجه‌ی یک حرکت معتبر.
type MoveResult struct {
	Board       Board
	Dice        []int // تاس‌های باقی‌مانده پس از مصرف
	Hit         bool  // آیا حریف به میله فرستاده شد؟
	BorneOff    bool  // آیا مهره خارج شد؟
}

// ApplyMove یک حرکت را اعتبارسنجی و اعمال می‌کند.
// player: 1 برای سفید، -1 برای سیاه
// from: شاخص مبدأ (0-23)، یا BarIndex برای ورود از میله
// to: شاخص مقصد (0-23)، یا -1 برای bear off
// dice: آرایه‌ی تاس‌های موجود
func (b Board) ApplyMove(player int, from, to int, dice []int) (*MoveResult, error) {
	if len(dice) == 0 {
		return nil, ErrNoMatchingDie
	}

	// بررسی میله: اگر مهره روی میله دارید، اول باید وارد کنید
	if b[BarIndex]*player > 0 && from != BarIndex {
		return nil, ErrMustEnterFromBar
	}

	// ورود از میله
	if from == BarIndex {
		return applyBarEntry(b, player, to, dice)
	}

	// bear off
	if to == -1 {
		return applyBearOff(b, player, from, dice)
	}

	// حرکت عادی
	return applyRegularMove(b, player, from, to, dice)
}

func applyRegularMove(b Board, player, from, to int, dice []int) (*MoveResult, error) {
	if from < 0 || from >= BoardSize || to < 0 || to >= BoardSize {
		return nil, ErrInvalidCoordinate
	}
	// مالکیت مبدأ
	if b[from]*player <= 0 {
		return nil, ErrNoCheckerAtPoint
	}
	// جهت: سفید از بالا به پایین، سیاه از پایین به بالا
	distance := to - from
	if player == 1 && distance >= 0 {
		return nil, ErrInvalidDirection
	}
	if player == -1 && distance <= 0 {
		return nil, ErrInvalidDirection
	}
	absDistance := distance
	if absDistance < 0 {
		absDistance = -absDistance
	}
	// تطبیق تاس
	dieIdx := -1
	for i, d := range dice {
		if d == absDistance {
			dieIdx = i
			break
		}
	}
	if dieIdx == -1 {
		return nil, ErrNoMatchingDie
	}
	// مقصد: نمی‌توان روی ۲+ مهره حریف نشست
	if b[to]*player < -1 {
		return nil, ErrBlocked
	}

	// اعمال
	newBoard := b
	hit := false
	if b[to]*player == -1 {
		// ضربه: فرستادن حریف به میله
		newBoard[to] = 0
		if player == 1 {
			newBoard[BarIndex]--
		} else {
			newBoard[BarIndex]++
		}
		hit = true
	}
	newBoard[from] -= player
	newBoard[to] += player

	newDice := removeDie(dice, dieIdx)
	return &MoveResult{Board: newBoard, Dice: newDice, Hit: hit}, nil
}

func applyBarEntry(b Board, player, to int, dice []int) (*MoveResult, error) {
	if b[BarIndex]*player <= 0 {
		return nil, ErrNoCheckerAtPoint
	}
	if to < 0 || to >= BoardSize {
		return nil, ErrInvalidCoordinate
	}
	// سفید وارد خانه 18-23 می‌شود، سیاه وارد 0-5
	if player == 1 && (to < 18 || to > 23) {
		return nil, ErrInvalidCoordinate
	}
	if player == -1 && (to < 0 || to > 5) {
		return nil, ErrInvalidCoordinate
	}
	// فاصله = تاس
		// فاصله = تاس
	// سفید: die = 24 - to (چون to = 24 - die)
	// سیاه: die = to + 1 (چون to = die - 1)
	var absDistance int
	if player == 1 {
		absDistance = 24 - to
	} else {
		absDistance = to + 1
	}
	
	dieIdx := -1
	for i, d := range dice {
		if d == absDistance {
			dieIdx = i
			break
		}
	}
	if dieIdx == -1 {
		return nil, ErrNoMatchingDie
	}
	if b[to]*player < -1 {
		return nil, ErrBlocked
	}

	newBoard := b
	hit := false
	if b[to]*player == -1 {
		newBoard[to] = 0
		if player == 1 {
			newBoard[BarIndex]--
		} else {
			newBoard[BarIndex]++
		}
		hit = true
	}
	newBoard[BarIndex] -= player
	newBoard[to] += player

	return &MoveResult{Board: newBoard, Dice: removeDie(dice, dieIdx), Hit: hit}, nil
}

func applyBearOff(b Board, player, from int, dice []int) (*MoveResult, error) {
	if !b.AllInHome(player) {
		return nil, ErrCannotBearOff
	}
	if b[from]*player <= 0 {
		return nil, ErrNoCheckerAtPoint
	}
	// بررسی اینکه from در محدوده‌ی خانه‌ی خودی باشد
	if player == 1 && from >= 6 {
		return nil, ErrInvalidBearOff
	}
	if player == -1 && from < 18 {
		return nil, ErrInvalidBearOff
	}

	// فاصله‌ی دقیق یا بالاتر از تاس (اگر بالاترین مهره در آن نقطه باشد)
	var exactDistance int
	if player == 1 {
		exactDistance = from + 1
	} else {
		exactDistance = 24 - from
	}

	dieIdx := -1
	for i, d := range dice {
		if d == exactDistance {
			dieIdx = i
			break
		}
	}
	// اگر تاس دقیق نبود، از تاس بالاتر می‌توان استفاده کرد اگر بالاترین مهره باشد
	if dieIdx == -1 {
		// بررسی اینکه آیا from بالاترین مهره است
		isHighest := true
		if player == 1 {
			for i := 0; i < from; i++ {
				if b[i] > 0 {
					isHighest = false
					break
				}
			}
		} else {
			for i := from + 1; i < BoardSize; i++ {
				if b[i] < 0 {
					isHighest = false
					break
				}
			}
		}
		if isHighest {
			for i, d := range dice {
				if d > exactDistance {
					dieIdx = i
					break
				}
			}
		}
	}
	if dieIdx == -1 {
		return nil, ErrNoMatchingDie
	}

	newBoard := b
	newBoard[from] -= player
	newBoard[BorneOffIndex] += player

	return &MoveResult{Board: newBoard, Dice: removeDie(dice, dieIdx), BorneOff: true}, nil
}

func removeDie(dice []int, idx int) []int {
	if idx < 0 || idx >= len(dice) {
		return dice
	}
	result := make([]int, 0, len(dice)-1)
	result = append(result, dice[:idx]...)
	result = append(result, dice[idx+1:]...)
	return result
}
