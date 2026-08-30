package metrics

import "context"

type Sample struct {
	Metric string
	Value  float64
	Labels map[string]string
}

type Metric interface {
	Collect(ctx context.Context) ([]Sample, error)
}
