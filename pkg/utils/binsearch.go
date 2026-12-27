package utils

func Binsearch(pass func(int) bool, min, max int) int {
	if pass(max) {
		return max
	}

	lo, hi := min-1, max
	for lo+1 < hi {
		mid := (lo + hi) / 2
		if pass(mid) {
			lo = mid
		} else {
			hi = mid
		}
	}

	if lo < min {
		return 0
	}

	return lo
}
