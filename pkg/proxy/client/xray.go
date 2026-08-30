package proxy

import (
	"context"

	goxray_client "github.com/goxray/tun/pkg/client"
)

type xrayProxy struct {
	link   string
	client *goxray_client.Client
}

func newXrayProxy(link string) (*xrayProxy, error) {
	client, err := goxray_client.NewClient()

	if err != nil {
		return nil, err
	}

	return &xrayProxy{
		link:   link,
		client: client,
	}, nil
}

func (p *xrayProxy) Connect() error {
	return p.client.Connect(p.link)
}

func (p *xrayProxy) Disconnect(ctx context.Context) error {
	return p.client.Disconnect(ctx)
}
