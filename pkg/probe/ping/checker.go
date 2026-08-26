package ping

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/link"
	"github.com/iv4n-t3a/xmonitor/pkg/probe"
)

type Checker struct {
	probeUrl string
}

func NewChecker(probeUrl string) *Checker {
	return &Checker{}
}

func (c *Checker) ProbeProxy(ctx context.Context, md link.ProxyMetadata) ([]probe.Sample, error) {
	start := time.Now()

	_, err := http.Get(c.probeUrl)

	value := 1.0
	latencyValue := float64(time.Since(start).Milliseconds())

	if err != nil {
		value = 0.0
		slog.Debug("check failed", "url", c.probeUrl, "error", err)
	}

	labels := map[string]string{"probe_url": c.probeUrl}

	result := []probe.Sample{
		{Metric: "xmonitor_proxy_status", Value: value, Labels: labels},
		{Metric: "xmonitor_proxy_latency_ms", Value: latencyValue, Labels: labels},
	}

	return result, nil
}
