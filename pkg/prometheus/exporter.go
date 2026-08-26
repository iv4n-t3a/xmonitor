package prometheus

import (
	"context"
	"log/slog"
	"net/http"

	promclient "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/iv4n-t3a/xmonitor/pkg/probe"
)

type Exporter struct {
	reg      *promclient.Registry
	metrics  map[string]*promclient.GaugeVec
	consumer *ipc.Consumer
}

func NewExporter(consumer *ipc.Consumer) *Exporter {
	return &Exporter{
		reg:      promclient.NewRegistry(),
    metrics:  make(map[string]*promclient.GaugeVec),
		consumer: consumer,
	}
}

func (e *Exporter) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.Handle(config.MetricsPath, promhttp.HandlerFor(e.reg, promhttp.HandlerOpts{}))

	return mux
}

func (e *Exporter) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		default:
			if err := e.collectNextSample(ctx); err != nil {
				slog.Error("Failed to collect sample", "error", err)
			}
		}
	}
}

func (e *Exporter) collectNextSample(ctx context.Context) error {
	var sample probe.Sample

	if err := e.consumer.PollNextMessage(&sample, ctx); err != nil {
		return err
	}

  labelNames := collectLabelNames(sample)

  vec, err := e.getOrRegisterMetric(sample.Metric, labelNames)

  if err != nil {
    return err
  }

  vec.With(sample.Labels).Add(sample.Value)

	return nil
}

func (e *Exporter) getOrRegisterMetric(metric string, labelNames []string) (*promclient.GaugeVec, error) {
  if err := e.registerMetricIfNeeded(metric, labelNames); err != nil {
    return nil, err
  }

  return e.metrics[metric], nil
}

func (e *Exporter) registerMetricIfNeeded(metric string, labelNames []string) error {
  if !e.isRegistredMetric(metric) {
    return e.registerMetric(metric, labelNames)
  }

  return nil
}

func (e *Exporter) isRegistredMetric(metric string) bool {
	_, ok := e.metrics[metric]
	return ok
}

func (e *Exporter) registerMetric(metric string, labelNames []string) error {
	help, _ := config.MetricDescriptions[metric]

	vec := promclient.NewGaugeVec(promclient.GaugeOpts{Name: metric, Help: help}, labelNames)
	if err := e.reg.Register(vec); err != nil {
		return err
	}
	vec.Reset()

	e.metrics[metric] = vec
	return nil
}

func collectLabelNames(sample probe.Sample) []string {
	labels := []string{}

	for label := range sample.Labels {
		labels = append(labels, label)
	}

	return labels
}

func contains(haystack []string, needle string) bool {
	for _, s := range haystack {
		if s == needle {
			return true
		}
	}

	return false
}

func slicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}
