package passive

import (
	"testing"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/stretchr/testify/require"
)

func TestTracker(t *testing.T) {
	tracker := NewTracker()
	base := time.Unix(1000, 0)

	finwait := TCPConnInfo{State: "FIN_WAIT1", Inode: 1}
	estab := TCPConnInfo{State: "ESTABLISHED", Inode: 2}

	ages := tracker.Update(base, []TCPConnInfo{finwait, estab})
	require.Len(t, ages, 1)
	require.Zero(t, ages[1])

	ages = tracker.Update(base.Add(30*time.Second), []TCPConnInfo{finwait, estab})
	require.Len(t, ages, 1)
	require.Equal(t, 30*time.Second, ages[1])

	finwait.State = "TIME_WAIT"
	ages = tracker.Update(base.Add(60*time.Second), []TCPConnInfo{finwait, estab})
	require.Empty(t, ages)

	finwait.State = "FIN_WAIT1"
	ages = tracker.Update(base.Add(60*time.Second), []TCPConnInfo{finwait, estab})
	require.Len(t, ages, 1)
	require.Zero(t, ages[1])

	ages = tracker.Update(base.Add(90*time.Second), []TCPConnInfo{estab})
	require.Empty(t, ages)
}

func TestTracker_OldestHalfOfTrackedConnectionsIsPrunnedIfCountReachesLimit(t *testing.T) {
	tracker := NewTracker()
	base := time.Unix(2000, 0)

	conns := make([]TCPConnInfo, config.PassiveMaxSeenConns+100)
	for i := 0; i < config.PassiveMaxSeenConns+100; i++ {
		conns[i] = TCPConnInfo{State: "FIN_WAIT1", Inode: uint64(i)}
	}

	ages := tracker.Update(base, conns)
	require.Less(t, len(ages), config.PassiveMaxSeenConns)
}
