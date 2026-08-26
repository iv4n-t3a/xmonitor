package gre

type GRETestResult struct {
	OK        bool
	MTUFailed int
}

func SummarizeGRETestResult(sizes []int, results map[int]bool) GRETestResult {
	if len(sizes) == 0 {
		return GRETestResult{}
	}

	largest := sizes[0]
	firstFail := 0
	anyPass := false
	allPass := true

	for _, size := range sizes {
		if results[size] {
			anyPass = true
			continue
		}
		allPass = false
		if firstFail == 0 {
			firstFail = size
		}
	}

	switch {
	case allPass:
		return GRETestResult{OK: true, MTUFailed: largest}
	case !anyPass:
		return GRETestResult{OK: false, MTUFailed: 0}
	default:
		return GRETestResult{OK: false, MTUFailed: firstFail}
	}
}
