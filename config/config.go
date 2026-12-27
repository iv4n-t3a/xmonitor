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

	SubscriptionMaxBodySize  = 8 << 20
	SubscriptionFetchTimeout = 30 * time.Second

	// TUNAddress is assigned to the TUN device after it comes up so that
	// packets routed through it have a real source address. This xray-core
	// fork takes TUN addresses from the inbound's `gateway` setting, which
	// xray-knife's NewTun does not set; without an address raw sockets send
	// from 0.0.0.0 and the kernel drops their replies as martians. The TUN
	// lives only inside the slave netns, so every link reuses the address.
	TUNAddress = "10.200.0.1/32"
)

var (
	MetricDescriptions = map[string]string{
		"xmonitor_healthcheck_check_status":             "Result of the check through the proxy. Exactly one of the result series (ok, dns_error, connection_refused, network_is_unreachable, dial_timeout, timeout, tls_handshake_error, connection_reset_by_peer, other) is 1 per collection round; the rest are 0.",
		"xmonitor_healthcheck_latency_ms":               "Latency of the check through the proxy in milliseconds.",
		"xmonitor_mtu":                                  "MTU value for proxy interface: largest probe size that gets a reply (0 when none does)",
		"xmonitor_tcp_connections":                      "Number of TCP connections to the proxy server per state, from the kernel socket table.",
		"xmonitor_tcp_connections_send_queue_bytes":     "Bytes waiting in the Send-Q of a TCP connection to the proxy server.",
		"xmonitor_tcp_connections_finwait1_age_seconds": "Seconds a connection to the proxy server has been stuck in FIN_WAIT1.",
	}

	HealthcheckURL     = "https://api.ipify.org"
	HealthcheckTimeout = 20 * time.Second

	Nameservers = []string{"1.1.1.1", "8.8.8.8"}

	MTUProbeTimeout  = 2 * time.Second
	MTUProbeAttempts = 2
	MTUProbeTarget   = "1.1.1.1"

	// MTUProbeMin and MTUProbeMax bound the binary search for the largest
	// probe size that still gets a reply. 576 is the IPv4 minimum MTU; when
	// even MTUProbeMin fails, the metric reads 0.
	MTUProbeMin = 576
	MTUProbeMax = 1500
)
