package gre

import (
	"context"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/link"
	"github.com/iv4n-t3a/xmonitor/pkg/probe"
)

type Checker struct{}

func NewChecker() *Checker {
	return &Checker{}
}

func (c *Checker) ProbeProxy(ctx context.Context, md link.ProxyMetadata) ([]probe.Sample, error) {
	results, err := runGRETest(ctx, config.GRETarget, config.GRESizes, config.GREAttempts, config.GRETimeout)

	if err != nil {
		return nil, err
	}

	outcome := SummarizeGRETestResult(config.GRESizes, results)
	ok := 0.0
	if outcome.OK {
		ok = 1.0
	}

	labels := map[string]string{"probe_target": config.GRETarget}

	return []probe.Sample{
		{Metric: "xmonitor_gre_errspan_ok", Labels: labels, Value: ok},
		{Metric: "xmonitor_gre_errspan_mtu_failed", Labels: labels, Value: float64(outcome.MTUFailed)},
	}, nil
}
