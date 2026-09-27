package link

import (
	"fmt"

	xray_knife_pkg "github.com/lilendian0x00/xray-knife/v3/pkg"
)

func parseXrayLink(link string) (*ProxyMetadata, error) {
	return &ProxyMetadata{
		RemoteIp:      "127.0.0.1",
		RemotePort:    "443",
		RemoteAddress: "127.0.0.1:443",
		Link:          link,
		Protocol:      "vless",
		Id:            "id",
		Name:          "name",
	}, nil

	protocol, err := xray_knife_pkg.NewAutomaticCore(false, true).CreateProtocol(link)

	if err != nil {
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
