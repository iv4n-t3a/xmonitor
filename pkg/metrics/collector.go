package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/link"
)

type Collector struct {
	proxy        link.ProxyMetadata
	checkers     []Metric
	roundRunning atomic.Bool
	producer     *ipc.Producer
}

func NewCollector(p link.ProxyMetadata, checkers []Metric, producer *ipc.Producer) *Collector {
	return &Collector{
		proxy:    p,
		checkers: checkers,
		producer: producer,
	}
}

func (e *Collector) Run(ctx context.Context) {
	e.CollectOnce(ctx)

	ticker := time.NewTicker(config.CollectInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			e.CollectOnce(ctx)
		}
	}
}

func (e *Collector) CollectOnce(ctx context.Context) {
	if !e.roundRunning.CompareAndSwap(false, true) {
		slog.Warn("collection round skipped: previous round still running", "proxy", e.proxy.RemoteAddress)
		return
	}
	defer e.roundRunning.Store(false)

	slog.Info("New collection round started", "proxy", e.proxy.RemoteAddress)

	roundCtx, cancel := context.WithTimeout(ctx, config.ExporterRoundTimeout)
	defer cancel()

	var checkers_wg sync.WaitGroup

	for _, checker := range e.checkers {
		checkers_wg.Add(1)
		go func(checker Metric) {
			defer checkers_wg.Done()
			e.runMetric(roundCtx, checker)
		}(checker)
	}

	checkers_wg.Wait()

	if err := e.producer.Flush(); err != nil {
		slog.Error("Failed to flush samples", "error", err)
	}

	slog.Info("Collection round finished", "proxy", e.proxy.RemoteAddress)
}

func (e *Collector) runMetric(ctx context.Context, checker Metric) {
	result, err := checker.Collect(ctx)

	if err != nil {
		slog.Error("Metric failed", "checker", fmt.Sprintf("%T", checker), "error", err)
		return
	}

	slog.Info("Metric finished", "checker", fmt.Sprintf("%T", checker), "proxy", e.proxy.RemoteAddress, "samples", len(result))

	e.pushSamples(result, proxyLabels(e.proxy))
}

func (e *Collector) pushSamples(samples []Sample, additionalLabels map[string]string) {
	for _, sample := range samples {
		e.pushSample(
			Sample{
				Metric: sample.Metric,
				Value:  sample.Value,
				Labels: mergeLabels(sample.Labels, additionalLabels),
			},
		)
	}
}

func (e *Collector) pushSample(sample Sample) {
	if err := e.producer.Send(sample); err != nil {
		slog.Error("Failed to send sample", "error", err)
	}
}

func proxyLabels(m link.ProxyMetadata) map[string]string {
	return map[string]string{
		"proxy_address": m.RemoteAddress,
		"proxy_port":    m.RemotePort,
		"protocol":      m.Protocol,
		"stable_id":     m.Id,
	}
}

func mergeLabels(a, b map[string]string) map[string]string {
	out := make(map[string]string, len(a)+len(b))
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}

	return out
}
