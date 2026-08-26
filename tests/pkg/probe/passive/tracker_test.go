package passive_test

import (
	"context"
	"testing"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/probe/passive"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy"
	"github.com/stretchr/testify/require"
)

func newProxyMetadata() proxy.ProxyMetadata {
	return proxy.ProxyMetadata{
		RemoteIp:      "203.0.113.1",
		RemotePort:    "443",
		RemoteAddress: "203.0.113.1:443",
	}
}

func TestTracker(t *testing.T) {
	tracker := passive.NewTracker()
	base := time.Unix(1000, 0)

	finwait := passive.TCPConnInfo{State: "FIN_WAIT1", Inode: 1}
	estab := passive.TCPConnInfo{State: "ESTABLISHED", Inode: 2}

	ages := tracker.Update(base, []passive.TCPConnInfo{finwait, estab})
	require.Len(t, ages, 1)
	require.Zero(t, ages[1])

	ages = tracker.Update(base.Add(30*time.Second), []passive.TCPConnInfo{finwait, estab})
	require.Len(t, ages, 1)
	require.Equal(t, 30*time.Second, ages[1])

	finwait.State = "TIME_WAIT"
	ages = tracker.Update(base.Add(60*time.Second), []passive.TCPConnInfo{finwait, estab})
	require.Empty(t, ages)

	finwait.State = "FIN_WAIT1"
	ages = tracker.Update(base.Add(60*time.Second), []passive.TCPConnInfo{finwait, estab})
	require.Len(t, ages, 1)
	require.Zero(t, ages[1])

	ages = tracker.Update(base.Add(90*time.Second), []passive.TCPConnInfo{estab})
	require.Empty(t, ages)
}

func TestTracker_OldestHalfOfTrackedConnectionsIsPrunnedIfCountReachesLimit(t *testing.T) {
	tracker := passive.NewTracker()
	base := time.Unix(2000, 0)

	conns := make([]passive.TCPConnInfo, config.PassiveMaxSeenConns+100)
	for i := 0; i < config.PassiveMaxSeenConns+100; i++ {
		conns[i] = passive.TCPConnInfo{State: "FIN_WAIT1", Inode: uint64(i)}
	}

	ages := tracker.Update(base, conns)
	require.Less(t, len(ages), config.PassiveMaxSeenConns)
}

func TestChecker_Samples(t *testing.T) {
	checker := passive.NewChecker()

	conns := []passive.TCPConnInfo{
		{Local: "192.0.2.2:55555", Remote: "203.0.113.1:443", State: "ESTABLISHED", SendQ: 0, Inode: 1},
		{Local: "192.0.2.2:55556", Remote: "203.0.113.1:443", State: "FIN_WAIT1", SendQ: 42, Inode: 2},
		{Local: "192.0.2.2:55557", Remote: "203.0.113.1:443", State: "FIN_WAIT1", SendQ: 10, Inode: 3},
		{Local: "192.0.2.2:55558", Remote: "203.0.113.3:80", State: "ESTABLISHED", SendQ: 0, Inode: 4}, // wrong remote
		{Local: "192.0.2.2:55559", Remote: "203.0.113.3:8443", State: "FIN_WAIT1", SendQ: 0, Inode: 5}, // wrong remote
	}

	round := time.Unix(5000, 0)
	result := checker.Samples(round, conns, newProxyMetadata())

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

	result = checker.Samples(round.Add(30*time.Second), conns, newProxyMetadata())
	require.Equal(t, 30.0, result["xmonitor_tcp_finwait1_age_seconds"][0].Value)
	require.Equal(t, 30.0, result["xmonitor_tcp_finwait1_age_seconds"][1].Value)

	result = checker.Samples(round.Add(60*time.Second), []passive.TCPConnInfo{}, newProxyMetadata())
	require.Empty(t, result["xmonitor_tcp_send_queue_bytes"])
	require.Empty(t, result["xmonitor_tcp_finwait1_age_seconds"])
	require.Empty(t, result["xmonitor_tcp_connections"])
}

func TestChecker_CheckerUnsupportedOrProbeNotFailing(t *testing.T) {
	checker := passive.NewChecker()

	result, err := checker.ProbeProxy(context.Background(), proxy.ProxyMetadata{})
	if err != nil {
		require.ErrorContains(t, err, "unsupported")
		require.Nil(t, result)

		return
	}
	require.NotNil(t, result)
}
