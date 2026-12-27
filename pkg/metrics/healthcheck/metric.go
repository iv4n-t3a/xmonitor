package healtcheck

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
)

const (
	ResultOK                    = "ok"
	ResultDNSError              = "dns_error"
	ResultConnectionRefused     = "connection_refused"
	ResultNetworkIsUnreachable  = "network_is_unreachable"
	ResultDialTimeout           = "dial_timeout"
	ResultTimeout               = "timeout"
	ResultTLSHandshakeError     = "tls_handshake_error"
	ResultConnectionResetByPeer = "connection_reset_by_peer"
	ResultOther                 = "other"
)

const checkStatusMetricName = "xmonitor_healthcheck_check_status"

var resultSeries = []string{
	ResultOK,
	ResultDNSError,
	ResultConnectionRefused,
	ResultNetworkIsUnreachable,
	ResultDialTimeout,
	ResultTimeout,
	ResultTLSHandshakeError,
	ResultConnectionResetByPeer,
	ResultOther,
}

type Metric struct {
	metricsUrl string
	client     *http.Client
}

func NewMetric(metricsUrl string) *Metric {
	return &Metric{
		metricsUrl: metricsUrl,
		client:     &http.Client{Timeout: config.HealthcheckTimeout},
	}
}

func (c *Metric) Collect(ctx context.Context) ([]metrics.Sample, error) {
	start := time.Now()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.metricsUrl, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.client.Do(req)

	result := ResultOK
	if err != nil {
		result = classifyError(err)
	} else {
		_, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			result = classifyError(readErr)
		}
	}

	stableLabels := map[string]string{"metrics_url": c.metricsUrl}

	samples := make([]metrics.Sample, 0, len(resultSeries)+1)
	for _, series := range resultSeries {
		labels := make(map[string]string, len(stableLabels)+1)
		for k, v := range stableLabels {
			labels[k] = v
		}
		labels["result"] = series

		value := 0.0
		if series == result {
			value = 1.0
		}

		samples = append(samples, metrics.Sample{
			Metric: checkStatusMetricName,
			Value:  value,
			Labels: labels,
		})
	}

	samples = append(samples, metrics.Sample{
		Metric: "xmonitor_healthcheck_latency_ms",
		Value:  float64(time.Since(start).Milliseconds()),
		Labels: stableLabels,
	})

	return samples, nil
}

func classifyError(err error) string {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ResultDNSError
	}

	if errors.Is(err, syscall.ECONNREFUSED) {
		return ResultConnectionRefused
	}
	if errors.Is(err, syscall.ENETUNREACH) {
		return ResultNetworkIsUnreachable
	}
	if errors.Is(err, syscall.ECONNRESET) {
		return ResultConnectionResetByPeer
	}

	if isTLSHandshakeError(err) {
		return ResultTLSHandshakeError
	}

	if errors.Is(err, context.DeadlineExceeded) ||
		strings.Contains(err.Error(), "Client.Timeout exceeded") {
		return ResultTimeout
	}

	if isTimeout(err) {
		return ResultDialTimeout
	}

	return ResultOther
}

func isTLSHandshakeError(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		switch e.(type) {
		case *tls.RecordHeaderError, *tls.CertificateVerificationError,
			x509.UnknownAuthorityError, *x509.UnknownAuthorityError,
			x509.HostnameError, *x509.HostnameError,
			x509.CertificateInvalidError, *x509.CertificateInvalidError,
			x509.SystemRootsError, *x509.SystemRootsError:
			return true
		}
	}

	msg := err.Error()
	return strings.Contains(msg, "tls:") ||
		strings.Contains(msg, "TLS handshake") ||
		strings.Contains(msg, "x509:")
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}
