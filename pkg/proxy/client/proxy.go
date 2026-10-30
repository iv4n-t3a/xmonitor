//go:build linux

package proxy

import (
	"context"

	"github.com/iv4n-t3a/xmonitor/pkg/proxy/client/xray"
)

type Proxy interface {
	Connect() error
	Disconnect(ctx context.Context) error
}

func NewProxy(link string) (Proxy, error) {
	return xray.New(link)
}
