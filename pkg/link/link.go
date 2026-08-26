package link

import (
	"fmt"

	xray_knife_pkg "github.com/lilendian0x00/xray-knife/v3/pkg"
)

type ProxyMetadata struct {
	RemoteIp      string
	RemotePort    string
	RemoteAddress string
	Link          string
  Protocol      string
  Id            string
}

func ParseLink(link string) (*ProxyMetadata, error) {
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
	}, nil
}
