package config

import "time"

// TODO: env and config file configuration

const (
	ExporterRoundTimeout = 2 * time.Minute

	MetricsListenAddr = ":9102"
	MetricsPath       = "/metrics"
	CollectInterval   = 300 * time.Second

	EnablePingChecker    = true
	EnableGREChecker     = true
	EnablePassiveChecker = true

	// maxSeenConns caps the FIN-WAIT-1 tracking map so a connection storm can not
	// grow memory without bound.
	PassiveMaxSeenConns = 10_000

	IpcDialProbeTimeout = 100 * time.Millisecond
	IpcMsgQueueSize = 1024
	IpcMaxMsgSize = 1 << 20
)

var (
	MetricDescriptions = map[string]string{
		"xmonitor_proxy_status":             "Whether the check through the proxy succeeded (1) or failed (0).",
		"xmonitor_proxy_latency_ms":         "Latency of the check through the proxy in milliseconds (-1 on failure).",
		"xmonitor_gre_errspan_ok":           "GRE/ERSPAN encapsulation MTU test result: 1 if every tested packet size passed, 0 otherwise.",
		"xmonitor_gre_errspan_mtu_failed":   "Packet size the GRE/ERSPAN test failed on (largest tested size on full success, 0 when no size passed).",
		"xmonitor_tcp_connections":          "Number of TCP connections to the proxy server per state, from the kernel socket table.",
		"xmonitor_tcp_send_queue_bytes":     "Bytes waiting in the Send-Q of a TCP connection to the proxy server.",
		"xmonitor_tcp_finwait1_age_seconds": "Seconds a connection to the proxy server has been stuck in FIN_WAIT1.",
	}

	PingURL = "https://www.api.ipify.org"

	GRETimeout  = 2 * time.Second
	GREAttempts = 2
	GRETarget   = "1.1.1.1"
	GRESizes    = []int{1500, 1472, 1420, 1400, 1360, 1280}
)
