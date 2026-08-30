package link

type ProxyMetadata struct {
	RemoteIp      string
	RemotePort    string
	RemoteAddress string
	Link          string
	Protocol      string
	Id            string
  Name          string
}

func ParseLink(link string) (*ProxyMetadata, error) {
  return parseXrayLink(link)
}
