package proxy

import (
	"context"
)

type Proxy interface {
	Connect() error
	Disconnect(ctx context.Context) error
}

func NewProxy(link string) (Proxy, error) {
	return newXrayProxy(link)
}

