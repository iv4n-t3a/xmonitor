package config

import "time"

// TODO: env and config file configuration

const (
	ExporterRoundTimeout = 2 * time.Minute

	MetricsListenAddr = ":9102"
	MetricsPath       = "/metrics"
	CollectInterval   = 300 * time.Second

	EnableHealthcheckMetric     = true
	EnableMTUMetric             = true
	EnableTCPConnectionsMetrics = true

	// maxSeenConns caps the FIN-WAIT-1 tracking map so a connection storm can not
	// grow memory without bound.
	TCPMaxSeenConns = 10_000

	IpcDialProbeTimeout = 100 * time.Millisecond
	IpcMsgQueueSize     = 1024
	IpcMaxMsgSize       = 1 << 20
)

var (
	MetricDescriptions = map[string]string{
		"xmonitor_healthcheck_status":                   "Whether the check through the proxy succeeded (1) or failed (0).",
		"xmonitor_healthcheck_latency_ms":               "Latency of the check through the proxy in milliseconds (-1 on failure).",
		"xmonitor_healthcheck_info":                     "Static info about the healthcheck target: IP returned by the check and the last error, if any.",
		"xmonitor_mtu":                                  "MTU value for proxy interface",
		"xmonitor_tcp_connections":                      "Number of TCP connections to the proxy server per state, from the kernel socket table.",
		"xmonitor_tcp_connections_send_queue_bytes":     "Bytes waiting in the Send-Q of a TCP connection to the proxy server.",
		"xmonitor_tcp_connections_finwait1_age_seconds": "Seconds a connection to the proxy server has been stuck in FIN_WAIT1.",
	}

	HealthcheckURL = "https://api.ipify.org"

	Nameservers = []string{"1.1.1.1", "8.8.8.8"}

	MTUProbeTimeout  = 2 * time.Second
	MTUProbeAttempts = 2
	MTUProbeTarget   = "1.1.1.1"
	MTUCheckedSizes  = []int{1500, 1472, 1420, 1400, 1360, 1280}
)
