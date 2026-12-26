package backgammon

import (
	"crypto/rand"
	"math/big"
)

// SecureRoll یک تاس ۶ وجهی با crypto/rand تولید می‌کند.
// 🔒 هرگز از math/rand استفاده نکنید: قابل پیش‌بینی است.
func SecureRoll() (int, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(6))
	if err != nil {
		return 0, err
	}
	return int(n.Int64()) + 1, nil
}

// SecureRollPair دو تاس می‌ریزد. اگر دابل بود، ۴ مقدار برمی‌گرداند
// (طبق قوانین تخته نرد، دابل چهار بار قابل استفاده است).
func SecureRollPair() ([]int, error) {
	d1, err := SecureRoll()
	if err != nil {
		return nil, err
	}
	d2, err := SecureRoll()
	if err != nil {
		return nil, err
	}
	if d1 == d2 {
		return []int{d1, d1, d1, d1}, nil
	}
	return []int{d1, d2}, nil
}
