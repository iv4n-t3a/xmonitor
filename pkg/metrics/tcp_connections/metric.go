package tcp_connections

import (
	"context"
	"net"
	"time"

	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/link"
)

type Metric struct {
	tracker Tracker
	proxy   link.ProxyMetadata
}

func NewMetric(proxy link.ProxyMetadata) *Metric {
	return &Metric{
		tracker: *NewTracker(),
		proxy:   proxy,
	}
}

func (c *Metric) Collect(ctx context.Context) ([]metrics.Sample, error) {
	conns, err := Scan()
	if err != nil {
		return nil, err
	}

	return c.makeSamples(time.Now(), conns, c.proxy), nil
}

func (c *Metric) makeSamples(round time.Time, conns []TCPConnInfo, md link.ProxyMetadata) []metrics.Sample {
	result := []metrics.Sample{}
	ages := c.tracker.Update(round, conns)
	counts := make(map[string]int)

	for _, conn := range conns {
		if conn.Remote != md.RemoteAddress {
			continue
		}

		counts[conn.State]++

		connLabels := map[string]string{
			"state": conn.State,
			"local": localIP(conn.Local),
		}

		result = append(result,
			metrics.Sample{
				Metric: "xmonitor_tcp_connections_send_queue_bytes",
				Labels: connLabels,
				Value:  float64(conn.SendQ),
			},
		)

		if age, ok := ages[conn.Inode]; ok {
			result = append(result,
				metrics.Sample{
					Metric: "xmonitor_tcp_connections_finwait1_age_seconds",
					Labels: connLabels,
					Value:  age.Seconds(),
				},
			)
		}
	}

	for state, count := range counts {
		result = append(result,
			metrics.Sample{
				Metric: "xmonitor_tcp_connections",
				Labels: map[string]string{"state": state},
				Value:  float64(count),
			},
		)
	}

	return result
}

func localIP(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return addr
	}

	return host
}
