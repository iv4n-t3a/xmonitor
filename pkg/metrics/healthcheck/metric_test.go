package healtcheck

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
)

func TestCollectStableLabelsOnSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("1.2.3.4"))
	}))
	defer srv.Close()

	samples, err := NewMetric(srv.URL).Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, samples, 3)

	status := findByMetric(t, samples, "xmonitor_healthcheck_status")
	require.Equal(t, 1.0, status.Value)
	require.Equal(t, map[string]string{"metrics_url": srv.URL}, status.Labels)

	latency := findByMetric(t, samples, "xmonitor_healthcheck_latency_ms")
	require.Equal(t, map[string]string{"metrics_url": srv.URL}, latency.Labels)

	info := findByMetric(t, samples, "xmonitor_healthcheck_info")
	require.Equal(t, 1.0, info.Value)
	require.Equal(t, map[string]string{
		"metrics_url": srv.URL,
		"ip":          "1.2.3.4",
		"error":       "",
	}, info.Labels)
}

func TestCollectStableLabelsOnFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	samples, err := NewMetric(url).Collect(context.Background())
	require.NoError(t, err)

	status := findByMetric(t, samples, "xmonitor_healthcheck_status")
	require.Equal(t, 0.0, status.Value)
	require.Equal(t, map[string]string{"metrics_url": url}, status.Labels)

	info := findByMetric(t, samples, "xmonitor_healthcheck_info")
	require.NotEmpty(t, info.Labels["error"])
	require.Empty(t, info.Labels["ip"])
}

func findByMetric(t *testing.T, samples []metrics.Sample, name string) metrics.Sample {
	t.Helper()
	for _, sample := range samples {
		if sample.Metric == name {
			return sample
		}
	}
	t.Fatalf("sample %q not found", name)
	return metrics.Sample{}
}
