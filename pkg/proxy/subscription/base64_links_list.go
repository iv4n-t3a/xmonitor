package subscription

import (
	"encoding/base64"
	"errors"
	"strings"
	"unicode"
)

func decodeBase64Subscription(url string) ([]string, error) {
	decoded, err := decodeBase64Content(url)
	if err != nil {
		return nil, err
	}

	return parsePlainLinks(decoded), nil
}

func decodeBase64Content(s string) (string, error) {
	compact := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, s)

	padded := compact + strings.Repeat("=", (4-len(compact)%4)%4)

	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.URLEncoding} {
		raw, err := enc.DecodeString(padded)
		if err == nil {
			return string(raw), nil
		}
	}

	return "", errors.New("not a valid base64 subscription")
}

func parsePlainLinks(content string) []string {
	lines := strings.Split(content, "\n")
	links := make([]string, 0, len(lines))

	for _, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		links = append(links, line)
	}

	return links
}
