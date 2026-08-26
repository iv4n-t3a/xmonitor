package passive

import (
	"context"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/link"
	"github.com/iv4n-t3a/xmonitor/pkg/probe"
)

// Checker is the passive TCP monitoring probe: it scans the kernel socket
// table and reports per-state connection counts, per-connection Send-Q values
// and FIN-WAIT-1 ages.
type Checker struct {
	tracker Tracker
}

func NewChecker() *Checker {
	return &Checker{
		tracker: *NewTracker(),
	}
}

func (c *Checker) ProbeProxy(ctx context.Context, md link.ProxyMetadata) ([]probe.Sample, error) {
	conns, err := Scan()
	if err != nil {
		return nil, err
	}

	return c.makeSamples(time.Now(), conns, md), nil
}

func (c *Checker) makeSamples(round time.Time, conns []TCPConnInfo, md link.ProxyMetadata) []probe.Sample {
	result := []probe.Sample{}
	ages := c.tracker.Update(round, conns)
	counts := make(map[string]int)

	for _, conn := range conns {
		if conn.Remote != md.RemoteAddress {
			continue
		}

		counts[conn.State]++

		connLabels := map[string]string{
			"state": conn.State,
			"local": conn.Local,
		}

		result = append(result,
			probe.Sample{
				Metric: "xmonitor_tcp_send_queue_bytes",
				Labels: connLabels,
				Value:  float64(conn.SendQ),
			},
		)

		if age, ok := ages[conn.Inode]; ok {
			result = append(result,
				probe.Sample{
					Metric: "xmonitor_tcp_finwait1_age_seconds",
					Labels: connLabels,
					Value:  age.Seconds(),
				},
			)
		}
	}

	for state, count := range counts {
		result = append(result,
			probe.Sample{
				Metric: "xmonitor_tcp_connections",
				Labels: map[string]string{"state": state},
				Value:  float64(count),
			},
		)
	}

	return result
}
