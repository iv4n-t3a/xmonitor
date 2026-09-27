package healtcheck

import (
	"context"
	"io"
	"net/http"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
)

type Metric struct {
	metricsUrl string
}

func NewMetric(metricsUrl string) *Metric {
	return &Metric{metricsUrl: metricsUrl}
}

func (c *Metric) Collect(ctx context.Context) ([]metrics.Sample, error) {
	start := time.Now()

	resp, err := http.Get(c.metricsUrl)

	value := 1.0
	latencyValue := float64(time.Since(start).Milliseconds())

	labels := map[string]string{"metrics_url": c.metricsUrl, "error": "", "ip": ""}

	if err != nil {
		value = 0.0
		labels["error"] = err.Error()
	} else {
		if bytes, err := io.ReadAll(resp.Body); err == nil {
			labels["ip"] = string(bytes)
		}
	}

	result := []metrics.Sample{
		{Metric: "xmonitor_healthcheck_status", Value: value, Labels: labels},
		{Metric: "xmonitor_healthcheck_latency_ms", Value: latencyValue, Labels: labels},
	}

	return result, nil
}
