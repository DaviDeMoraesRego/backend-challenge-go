package money

import (
	"math"
)

func addChecked(a, b int64) (int64, bool) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, false
	}
	if b < 0 && a < math.MinInt64-b {
		return 0, false
	}
	return a + b, true
}

// subChecked calcula a-b devolvendo ok=false se houver overflow.
func subChecked(a, b int64) (int64, bool) {
	// a - b == a + (-b); valida os dois sinais de `b`.
	if b > 0 && a < math.MinInt64+b {
		return 0, false
	}
	if b < 0 && a > math.MaxInt64+b {
		return 0, false
	}
	return a - b, true
}

// mulChecked multiplica a*b devolvendo ok=false se houver overflow.
// Usa a reconstrução (product/b != a) mais os dois casos extremos que a divisão não cobre.
func mulChecked(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	if a == math.MinInt64 && b == -1 {
		return 0, false
	}
	if b == math.MinInt64 && a == -1 {
		return 0, false
	}
	product := a * b
	if product/b != a {
		return 0, false
	}
	return product, true
}

// negChecked nega o valor detectando o caso não representável MinInt64.
func negChecked(a int64) (int64, bool) {
	if a == math.MinInt64 {
		return 0, false
	}
	return -a, true
}

// absUint64 devolve o valor absoluto como uint64. (-(a+1))+1 é seguro mesmo em MinInt64.
func absUint64(a int64) uint64 {
	if a < 0 {
		return uint64(-(a + 1)) + 1
	}
	return uint64(a)
}
