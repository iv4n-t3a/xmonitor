package healtcheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
)

func TestCollectOnSuccess(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("1.2.3.4"))
	}))
	defer srv.Close()

	samples, err := NewMetric(srv.URL).Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, samples, len(resultSeries)+1)

	assertCheckStatus(t, samples, srv.URL, ResultOK)

	latency := findByMetric(t, samples, "xmonitor_healthcheck_latency_ms")
	require.Equal(t, map[string]string{"metrics_url": srv.URL}, latency.Labels)
}

func TestCollectOnConnectionRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := srv.URL
	srv.Close()

	samples, err := NewMetric(url).Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, samples, len(resultSeries)+1)

	assertCheckStatus(t, samples, url, ResultConnectionRefused)
}

func TestCollectOnTimeout(t *testing.T) {
	oldTimeout := config.HealthcheckTimeout
	config.HealthcheckTimeout = 50 * time.Millisecond
	t.Cleanup(func() { config.HealthcheckTimeout = oldTimeout })

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(time.Second)
	}))
	defer srv.Close()

	samples, err := NewMetric(srv.URL).Collect(context.Background())
	require.NoError(t, err)
	require.Len(t, samples, len(resultSeries)+1)

	assertCheckStatus(t, samples, srv.URL, ResultTimeout)
}

func TestClassifyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{
			name: "dns lookup failure",
			err:  &net.DNSError{Err: "no such host", Name: "host.invalid", IsNotFound: true},
			want: ResultDNSError,
		},
		{
			name: "dns lookup timeout",
			err:  &net.DNSError{Err: "lookup timeout", Name: "host.invalid", IsTimeout: true},
			want: ResultDNSError,
		},
		{
			name: "connection refused",
			err:  &net.OpError{Op: "dial", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ECONNREFUSED}},
			want: ResultConnectionRefused,
		},
		{
			name: "network is unreachable",
			err:  &net.OpError{Op: "dial", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ENETUNREACH}},
			want: ResultNetworkIsUnreachable,
		},
		{
			name: "connection reset by peer",
			err:  &net.OpError{Op: "read", Err: &os.SyscallError{Syscall: "read", Err: syscall.ECONNRESET}},
			want: ResultConnectionResetByPeer,
		},
		{
			name: "dial timeout (ETIMEDOUT)",
			err:  &net.OpError{Op: "dial", Err: &os.SyscallError{Syscall: "connect", Err: syscall.ETIMEDOUT}},
			want: ResultDialTimeout,
		},
		{
			name: "dial timeout (deadline exceeded)",
			err:  &net.OpError{Op: "dial", Err: os.ErrDeadlineExceeded},
			want: ResultDialTimeout,
		},
		{
			name: "whole-check timeout",
			err:  &url.Error{Op: "Get", Err: errors.New("context deadline exceeded (Client.Timeout exceeded while awaiting headers)")},
			want: ResultTimeout,
		},
		{
			name: "round context deadline exceeded",
			err:  &url.Error{Op: "Get", Err: context.DeadlineExceeded},
			want: ResultTimeout,
		},
		{
			name: "tls handshake failure from remote",
			err:  &url.Error{Op: "Get", Err: errors.New("remote error: tls: handshake failure")},
			want: ResultTLSHandshakeError,
		},
		{
			name: "tls handshake timeout",
			err:  &url.Error{Op: "Get", Err: errors.New("net/http: TLS handshake timeout")},
			want: ResultTLSHandshakeError,
		},
		{
			name: "tls unexpected eof",
			err:  &url.Error{Op: "Get", Err: errors.New("tls: unexpected EOF")},
			want: ResultTLSHandshakeError,
		},
		{
			name: "non-tls server on tls port",
			err:  &tls.RecordHeaderError{Msg: "first record does not look like a TLS handshake"},
			want: ResultTLSHandshakeError,
		},
		{
			name: "x509 certificate error",
			err:  x509.UnknownAuthorityError{Cert: &x509.Certificate{}},
			want: ResultTLSHandshakeError,
		},
		{
			name: "unclassified error",
			err:  errors.New("some other failure"),
			want: ResultOther,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, classifyError(tt.err))
		})
	}
}

func assertCheckStatus(t *testing.T, samples []metrics.Sample, url, active string) {
	t.Helper()

	series := getSeries(t, samples, checkStatusMetricName)
	require.Len(t, series, len(resultSeries))

	for _, sample := range series {
		result := sample.Labels["result"]

		expected := 0.0
		if result == active {
			expected = 1.0
		}

		require.Equal(t, expected, sample.Value, "unexpected value for result %q", result)
		require.Equal(t, map[string]string{"metrics_url": url, "result": result}, sample.Labels)
	}
}

func getSeries(t *testing.T, samples []metrics.Sample, name string) []metrics.Sample {
	t.Helper()

	var series []metrics.Sample
	for _, sample := range samples {
		if sample.Metric == name {
			series = append(series, sample)
		}
	}

	require.NotEmpty(t, series, "no samples for metric %q", name)
	return series
}

func findByMetric(t *testing.T, samples []metrics.Sample, name string) metrics.Sample {
	t.Helper()
	return getSeries(t, samples, name)[0]
}
