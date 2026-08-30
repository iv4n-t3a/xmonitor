package subscription

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestParse_Empty(t *testing.T) {
	links, err := decodeBase64Subscription("")
	require.NoError(t, err)
	require.Equal(t, []string{}, links)
}

func TestBase64LinksList_DecodeVariants(t *testing.T) {
	raw := "vless://uuid-1@example.com:443#one\nvmess://example.com:443#two"

	tests := map[string]string{
		"std padded":    base64.StdEncoding.EncodeToString([]byte(raw)),
		"with newlines": base64.StdEncoding.EncodeToString([]byte(raw)) + "\n\n",
	}

	for name, encoded := range tests {
		t.Run(name, func(t *testing.T) {
			links, err := decodeBase64Subscription(encoded)
			require.NoError(t, err)
			require.Equal(t, []string{
				"vless://uuid-1@example.com:443#one",
				"vmess://example.com:443#two",
			}, links)
		})
	}
}
