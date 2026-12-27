package utils

import "testing"

func TestBinsearch(t *testing.T) {
	const min, max = 576, 1500

	cases := []struct {
		name  string
		limit int
		want  int
	}{
		{"whole range fits", 1500, 1500},
		{"just below max", 1499, 1499},
		{"pppoe", 1492, 1492},
		{"gre", 1476, 1476},
		{"minimum exactly", 576, 576},
		{"below minimum", 575, 0},
		{"nothing fits", 0, 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			got := Binsearch(func(size int) bool {
				calls++
				return size <= c.limit
			}, min, max)

			if got != c.want {
				t.Fatalf("Binsearch = %d, want %d", got, c.want)
			}

			// The range spans 925 values; a binary search probes a
			// logarithmic number of them plus the initial max probe.
			if calls > 12 {
				t.Fatalf("probed %d values, want at most 12", calls)
			}
		})
	}
}
