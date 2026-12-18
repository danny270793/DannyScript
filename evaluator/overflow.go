package evaluator

import "math"

// The helpers below do integer arithmetic and report whether the result fits
// in an int64. Dscript does not wrap around silently: an overflow is an error
// the user can see, with the position of the operator.
//
// Each one checks BEFORE computing, when that is simpler than detecting the
// wrap afterwards. A wrapped result can look valid, so checking the result
// alone is not enough.

// addInt returns a + b, and false if it does not fit.
func addInt(a, b int64) (int64, bool) {
	if b > 0 && a > math.MaxInt64-b {
		return 0, false
	}
	if b < 0 && a < math.MinInt64-b {
		return 0, false
	}
	return a + b, true
}

// subInt returns a - b, and false if it does not fit.
func subInt(a, b int64) (int64, bool) {
	if b < 0 && a > math.MaxInt64+b {
		return 0, false
	}
	if b > 0 && a < math.MinInt64+b {
		return 0, false
	}
	return a - b, true
}

// mulInt returns a * b, and false if it does not fit.
func mulInt(a, b int64) (int64, bool) {
	if a == 0 || b == 0 {
		return 0, true
	}
	// The only products that overflow in a way the check below misses are
	// with -1, because MinInt64 / -1 does not fit in an int64.
	if (a == -1 && b == math.MinInt64) || (b == -1 && a == math.MinInt64) {
		return 0, false
	}
	c := a * b
	if c/b != a {
		return 0, false
	}
	return c, true
}

// divInt returns a / b, and false if it does not fit. The caller must check
// that b is not zero first.
func divInt(a, b int64) (int64, bool) {
	// MinInt64 / -1 is the only division whose result does not fit.
	if a == math.MinInt64 && b == -1 {
		return 0, false
	}
	return a / b, true
}
