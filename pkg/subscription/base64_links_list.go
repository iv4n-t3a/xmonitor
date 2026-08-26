package subscription

import (
	"encoding/base64"
	"strings"
)

func decodeBase64Subscription(url string) ([]string, error) {
	raw, err := base64.StdEncoding.DecodeString(url)

  if err != nil {
    return nil, err
  }

	lines := strings.Split(string(raw), "\n")
	links := make([]string, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		links = append(links, line)
	}

	return links, nil
}

