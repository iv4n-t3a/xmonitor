package subscription

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
)

func fetchHTTPSubscription(url string) ([]string, error) {
	return fetchHTTPSubscriptionWithTimeout(url, config.SubscriptionFetchTimeout)
}

func fetchHTTPSubscriptionWithTimeout(url string, timeout time.Duration) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create subscription request: %w", err)
	}
	req.Header.Set("User-Agent", "xmonitor-exporter")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch subscription from %s: %w", url, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("subscription request to %s failed with status %s", url, resp.Status)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, config.SubscriptionMaxBodySize))
	if err != nil {
		return nil, fmt.Errorf("failed to read subscription body from %s: %w", url, err)
	}

	return parsePlainLinks(unwrapBase64Body(string(body))), nil
}

func unwrapBase64Body(text string) string {
	if strings.Contains(text, "://") {
		return text
	}
	if decoded, err := decodeBase64Content(text); err == nil && strings.Contains(decoded, "://") {
		return decoded
	}
	return text
}
