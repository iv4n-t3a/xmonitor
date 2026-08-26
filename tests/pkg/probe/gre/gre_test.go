package gre_test

import (
	"context"
	"testing"

	"github.com/iv4n-t3a/xmonitor/pkg/probe/gre"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy"
	"github.com/stretchr/testify/require"
)

func TestGRETestResult(t *testing.T) {
	sizes := []int{1500, 1472, 1420, 1400, 1360, 1280}

	tests := []struct {
		name    string
		results map[int]bool
		want    gre.GRETestResult
	}{
		{
			name: "all sizes pass",
			results: map[int]bool{
				1500: true, 1472: true, 1420: true, 1400: true, 1360: true, 1280: true,
			},
			want: gre.GRETestResult{OK: true, MTUFailed: 1500},
		},
		{
			name: "multiple sizes fail, reports largest",
			results: map[int]bool{
				1500: false, 1472: false, 1420: false, 1400: true, 1360: true, 1280: true,
			},
			want: gre.GRETestResult{OK: false, MTUFailed: 1500},
		},
		{
			name: "fails only at 1280",
			results: map[int]bool{
				1500: true, 1472: true, 1420: true, 1400: true, 1360: true, 1280: false,
			},
			want: gre.GRETestResult{OK: false, MTUFailed: 1280},
		},
		{
			name: "no size passes",
			results: map[int]bool{
				1500: false, 1472: false, 1420: false, 1400: false, 1360: false, 1280: false,
			},
			want: gre.GRETestResult{OK: false, MTUFailed: 0},
		},
		{
			name:    "empty sizes",
			results: map[int]bool{},
			want:    gre.GRETestResult{},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			require.Equal(t, test.want, gre.SummarizeGRETestResult(sizes, test.results))
		})
	}
}

func TestChecker_ProbeUnsupportedForProxyWithoutInterface(t *testing.T) {
	checker := gre.NewChecker()
	_, err := checker.ProbeProxy(context.Background(), proxy.ProxyMetadata{})
	require.Errorf(t, err, "gre probe unavailable: Gre test is unsupported for proxy without interface")
}
