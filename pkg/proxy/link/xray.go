package link

import (
	"fmt"

	xray_knife_core "github.com/lilendian0x00/xray-knife/v11/pkg/core"
)

func parseXrayLink(link string) (*ProxyMetadata, error) {
	protocol, err := xray_knife_core.NewAutomaticCore(false, true).CreateProtocol(link)

	if err != nil {
		return nil, fmt.Errorf("Xray-knife error: %w", err)
	}

	if err := protocol.Parse(); err != nil {
		return nil, fmt.Errorf("Xray-knife error: %w", err)
	}

	config := protocol.ConvertToGeneralConfig()

	return &ProxyMetadata{
		RemoteIp:      config.Address,
		RemotePort:    config.Port,
		RemoteAddress: fmt.Sprintf("%s:%s", config.Address, config.Port),
		Link:          link,
		Protocol:      config.Protocol,
		Id:            config.ID,
		Name:          config.ServiceName,
	}, nil
}
