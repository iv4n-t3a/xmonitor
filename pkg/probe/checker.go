package probe

import (
	"context"

	"github.com/iv4n-t3a/xmonitor/pkg/link"
)

type Sample struct {
	Metric string
	Value  float64
	Labels map[string]string
}

type ClientChecker interface {
	ProbeProxy(ctx context.Context, p link.ProxyMetadata) ([]Sample, error)
}
