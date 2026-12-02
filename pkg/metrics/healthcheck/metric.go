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

	statusValue := 1.0
	ip := ""
	errMsg := ""

	if err != nil {
		statusValue = 0.0
		errMsg = err.Error()
	} else {
		bytes, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			statusValue = 0.0
			errMsg = readErr.Error()
		} else {
			ip = string(bytes)
		}
	}

	stableLabels := map[string]string{"metrics_url": c.metricsUrl}
	infoLabels := map[string]string{
		"metrics_url": c.metricsUrl,
		"ip":          ip,
		"error":       errMsg,
	}

	return []metrics.Sample{
		{Metric: "xmonitor_healthcheck_status", Value: statusValue, Labels: stableLabels},
		{Metric: "xmonitor_healthcheck_latency_ms", Value: float64(time.Since(start).Milliseconds()), Labels: stableLabels},
		{Metric: "xmonitor_healthcheck_info", Value: 1.0, Labels: infoLabels},
	}, nil
}
