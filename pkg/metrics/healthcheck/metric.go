package healtcheck

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
)

type Metric struct {
	metricsUrl string
}

func NewMetric(metricsUrl string) *Metric {
	return &Metric{}
}

func (c *Metric) Collect(ctx context.Context) ([]metrics.Sample, error) {
	start := time.Now()

	_, err := http.Get(c.metricsUrl)

	value := 1.0
	latencyValue := float64(time.Since(start).Milliseconds())

	if err != nil {
		value = 0.0
		slog.Debug("check failed", "url", c.metricsUrl, "error", err)
	}

	labels := map[string]string{"metrics_url": c.metricsUrl}

	result := []metrics.Sample{
		{Metric: "xmonitor_healthcheck_status", Value: value, Labels: labels},
		{Metric: "xmonitor_healthcheck_latency_ms", Value: latencyValue, Labels: labels},
	}

	return result, nil
}
