package mtu

import (
	"context"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
)

type Metric struct{}

func NewMetric() *Metric {
	return &Metric{}
}

func (c *Metric) Collect(ctx context.Context) ([]metrics.Sample, error) {
	mtu, err := findMTU(ctx, config.MTUProbeTarget, config.MTUProbeMin, config.MTUProbeMax, config.MTUProbeAttempts, config.MTUProbeTimeout)

	if err != nil {
		return nil, err
	}

	labels := map[string]string{"metrics_target": config.MTUProbeTarget}

	return []metrics.Sample{
		{Metric: "xmonitor_mtu", Labels: labels, Value: float64(mtu)},
	}, nil
}
