package subscription

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestDecodeBase64Subscription_Empty(t *testing.T) {
	for name, input := range map[string]string{
		"empty":      "",
		"whitespace": " \n\t",
	} {
		t.Run(name, func(t *testing.T) {
			links, err := decodeBase64Subscription(input)
			require.NoError(t, err)
			require.Equal(t, []string{}, links)
		})
	}
}

func TestDecodeBase64Subscription_Variants(t *testing.T) {
	raw := "vless://uuid-1@example.com:443#one\nvmess://example.com:443#two"

	want := []string{
		"vless://uuid-1@example.com:443#one",
		"vmess://example.com:443#two",
	}

	tests := map[string]string{
		"std padded":        base64.StdEncoding.EncodeToString([]byte(raw)),
		"std unpadded":      base64.RawStdEncoding.EncodeToString([]byte(raw)),
		"url-safe padded":   base64.URLEncoding.EncodeToString([]byte(raw)),
		"url-safe unpadded": base64.RawURLEncoding.EncodeToString([]byte(raw)),
		"trailing newlines": base64.StdEncoding.EncodeToString([]byte(raw)) + "\n\n",
		// "vless://uuid-1@example.com:443#one\nvmess://example.com:443#two"
		"line-wrapped": "dmxlc3M6Ly91dWlk\nLTFAZXhhbXBsZS5j\nb206NDQzI29uZQp2\nbWVzczovL2V4YW1w\nbGUuY29tOjQ0MyN0\nd28",
	}

	for name, encoded := range tests {
		t.Run(name, func(t *testing.T) {
			links, err := decodeBase64Subscription(encoded)
			require.NoError(t, err)
			require.Equal(t, want, links)
		})
	}
}

func TestDecodeBase64Subscription_DecodedContentVariants(t *testing.T) {
	raw := "vless://uuid-1@example.com:443#one\r\n\r\nvmess://example.com:443#two\n"

	links, err := decodeBase64Subscription(base64.StdEncoding.EncodeToString([]byte(raw)))
	require.NoError(t, err)
	require.Equal(t, []string{
		"vless://uuid-1@example.com:443#one",
		"vmess://example.com:443#two",
	}, links)
}

func TestDecodeBase64Subscription_Invalid(t *testing.T) {
	tests := map[string]string{
		"garbage":     "not a base64 subscription!!",
		"plain links": "vless://uuid-1@example.com:443#one",
	}

	for name, input := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := decodeBase64Subscription(input)
			require.Error(t, err)
		})
	}
}
