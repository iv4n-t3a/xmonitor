package passive

import (
	"context"
	"testing"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/link"
	"github.com/iv4n-t3a/xmonitor/pkg/probe"
	"github.com/stretchr/testify/require"
)

func samplesListToMap(samples []probe.Sample) map[string][]probe.Sample {
	metricToSamples := make(map[string][]probe.Sample)

	for _, sample := range samples {
		if metricToSamples[sample.Metric] == nil {
			metricToSamples[sample.Metric] = []probe.Sample{sample}
		} else {
			metricToSamples[sample.Metric] = append(metricToSamples[sample.Metric], sample)
		}
	}

	return metricToSamples
}

func makeSamples(checker *Checker, round time.Time, cons []TCPConnInfo) map[string][]probe.Sample {
	samples := checker.makeSamples(round, cons, link.ProxyMetadata{
		RemoteIp:      "203.0.113.1",
		RemotePort:    "443",
		RemoteAddress: "203.0.113.1:443",
	})
	return samplesListToMap(samples)
}

func TestChecker_makeSamples(t *testing.T) {
	checker := NewChecker()

	conns := []TCPConnInfo{
		{Local: "192.0.2.2:55555", Remote: "203.0.113.1:443", State: "ESTABLISHED", SendQ: 0, Inode: 1},
		{Local: "192.0.2.2:55556", Remote: "203.0.113.1:443", State: "FIN_WAIT1", SendQ: 42, Inode: 2},
		{Local: "192.0.2.2:55557", Remote: "203.0.113.1:443", State: "FIN_WAIT1", SendQ: 10, Inode: 3},
		{Local: "192.0.2.2:55558", Remote: "203.0.113.3:80", State: "ESTABLISHED", SendQ: 0, Inode: 4}, // wrong remote
		{Local: "192.0.2.2:55559", Remote: "203.0.113.3:8443", State: "FIN_WAIT1", SendQ: 0, Inode: 5}, // wrong remote
	}

	round := time.Unix(5000, 0)

	result := makeSamples(checker, round, conns)

	per_state_results := map[string]float64{}
	for _, s := range result["xmonitor_tcp_connections"] {
		require.Len(t, s.Labels, 1)
		per_state_results[s.Labels["state"]] = s.Value
	}
	require.Equal(t, 1.0, per_state_results["ESTABLISHED"])
	require.Equal(t, 2.0, per_state_results["FIN_WAIT1"])

	require.Len(t, result["xmonitor_tcp_send_queue_bytes"], 3)
	sendQ := map[string]float64{}
	for _, s := range result["xmonitor_tcp_send_queue_bytes"] {
		require.Len(t, s.Labels, 2)
		sendQ[s.Labels["state"]+":"+s.Labels["local"]] = s.Value
	}
	require.Equal(t, 0.0, sendQ["ESTABLISHED:192.0.2.2:55555"])
	require.Equal(t, 42.0, sendQ["FIN_WAIT1:192.0.2.2:55556"])
	require.Equal(t, 0.0, sendQ["ESTABLISHED:192.0.2.2:55557"])

	require.Len(t, result["xmonitor_tcp_finwait1_age_seconds"], 2)
	require.Equal(t, 0.0, result["xmonitor_tcp_finwait1_age_seconds"][0].Value)
	require.Equal(t, 0.0, result["xmonitor_tcp_finwait1_age_seconds"][1].Value)

	result = makeSamples(checker, round.Add(30*time.Second), conns)
	require.Equal(t, 30.0, result["xmonitor_tcp_finwait1_age_seconds"][0].Value)
	require.Equal(t, 30.0, result["xmonitor_tcp_finwait1_age_seconds"][1].Value)

	result = makeSamples(checker, round.Add(60*time.Second), []TCPConnInfo{})
	require.Empty(t, result["xmonitor_tcp_send_queue_bytes"])
	require.Empty(t, result["xmonitor_tcp_finwait1_age_seconds"])
	require.Empty(t, result["xmonitor_tcp_connections"])
}

func TestChecker_CheckerUnsupportedOrProbeNotFailing(t *testing.T) {
	checker := NewChecker()

	result, err := checker.ProbeProxy(context.Background(), link.ProxyMetadata{})
	if err != nil {
		require.ErrorContains(t, err, "unsupported")
		require.Nil(t, result)

		return
	}
	require.NotNil(t, result)
}
