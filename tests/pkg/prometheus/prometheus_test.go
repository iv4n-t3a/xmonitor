package prometheus_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sync/atomic"
	"testing"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/probe"
	"github.com/iv4n-t3a/xmonitor/pkg/prometheus"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy"
	"github.com/stretchr/testify/require"
)

func newMetadata() proxy.ProxyMetadata {
	return proxy.ProxyMetadata{
		RemoteIp:      "127.0.0.1",
		RemotePort:    "443",
		RemoteAddress: "127.0.0.1:443",
	}
}

type mockChecker struct {
	result map[string][]probe.Sample
	err    error

	calls atomic.Int32

	// If blockOn is set, Probe blocks until it is closed (after signaling started).
	blockOn chan struct{}
	started chan struct{}
}

func (f *mockChecker) Probe(_ context.Context) (map[string][]probe.Sample, error) {
	f.calls.Add(1)
	if f.started != nil {
		close(f.started)
		f.started = nil
	}
	if f.blockOn != nil {
		<-f.blockOn
	}

	return f.result, f.err
}

func (f *mockChecker) ProbeProxy(_ context.Context, _ proxy.ProxyMetadata) (map[string][]probe.Sample, error) {
	f.calls.Add(1)
	if f.started != nil {
		close(f.started)
		f.started = nil
	}
	if f.blockOn != nil {
		<-f.blockOn
	}

	return f.result, f.err
}

func scrapeBody(t *testing.T, e *prometheus.ProxyExporter) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, config.MetricsPath, nil)
	rec := httptest.NewRecorder()
	e.Handler().ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)

	return rec.Body.String()
}

func TestCollect_PerProxyCheckerGetsBaseLabels(t *testing.T) {
	checker := &mockChecker{
		result: map[string][]probe.Sample{
			"xmonitor_proxy_status": {{Labels: map[string]string{"url": "https://x"}, Value: 1}},
		},
	}

	proxies := []proxy.ProxyMetadata{newMetadata(), newMetadata()}
	e, err := prometheus.NewExporter(proxies, []probe.ClientChecker{checker}, nil, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()

	e.CollectOnce(context.Background())

	require.Equal(t, int32(len(proxies)), checker.calls.Load())

	body := scrapeBody(t, e)
	require.Contains(t, body, "xmonitor_proxy_status{")
	require.Contains(t, body, `proxy_address="127.0.0.1:443"`)
	require.Contains(t, body, `url="https://x"`)
}

func TestCollect_ServerCheckerRunsOnceWithoutBaseLabels(t *testing.T) {
	checker := &mockChecker{
		result: map[string][]probe.Sample{
			"xmonitor_gre_errspan_ok": {{Value: 1}},
		},
	}

	e, err := prometheus.NewExporter([]proxy.ProxyMetadata{newMetadata()}, nil, []probe.ServerChecker{checker}, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()

	e.CollectOnce(context.Background())

	require.Equal(t, int32(1), checker.calls.Load())
	require.Contains(t, scrapeBody(t, e), "xmonitor_gre_errspan_ok 1")
}

func TestCollect_CheckerErrorDoesNotStopOthers(t *testing.T) {
	failing := &mockChecker{err: context.DeadlineExceeded}
	ok := &mockChecker{
		result: map[string][]probe.Sample{"xmonitor_gre_errspan_ok": {{Value: 1}}},
	}

	e, err := prometheus.NewExporter(nil, nil, []probe.ServerChecker{failing, ok}, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()

	e.CollectOnce(context.Background())

	require.Equal(t, int32(1), ok.calls.Load())
	require.Contains(t, scrapeBody(t, e), "xmonitor_gre_errspan_ok 1")
}

func TestCollect_UnknownMetricIsExportedWithoutHelp(t *testing.T) {
	unknown := &mockChecker{
		result: map[string][]probe.Sample{
			"xmonitor_metric_without_description_in_config": {{Value: 1}},
		},
	}

	e, err := prometheus.NewExporter(nil, nil, []probe.ServerChecker{unknown}, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()

	require.NotPanics(t, func() { e.CollectOnce(context.Background()) })
	body := scrapeBody(t, e)
	require.Contains(t, body, "xmonitor_metric_without_description_in_config 1")
	require.Contains(t, body, "# HELP xmonitor_metric_without_description_in_config \n")
}

func TestCollectOnce_SkipsOverlappingRound(t *testing.T) {
	blocking := &mockChecker{blockOn: make(chan struct{}), started: make(chan struct{})}
	fast := &mockChecker{result: map[string][]probe.Sample{"xmonitor_gre_errspan_ok": {{Value: 1}}}}

	e, err := prometheus.NewExporter(nil, nil, []probe.ServerChecker{blocking, fast}, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()

	done := make(chan struct{})
	go func() {
		e.CollectOnce(context.Background())
		close(done)
	}()

	<-blocking.started
	e.CollectOnce(context.Background())
	require.Equal(t, int32(1), blocking.calls.Load())

	close(blocking.blockOn)
	<-done
	require.Equal(t, int32(1), fast.calls.Load())
}

func TestExporter_EmptyConfig(t *testing.T) {
	e, err := prometheus.NewExporter(nil, nil, nil, testLogger())
	require.NoError(t, err)
	defer func() { require.NoError(t, e.Close()) }()

	require.NotPanics(t, func() { e.CollectOnce(context.Background()) })
	require.NotPanics(t, func() { scrapeBody(t, e) })
}

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
}
