package subscription

import "strings"

func GetUrlsFromSubscription(url string) ([]string, error) {
	url = strings.TrimSpace(url)
	if isHTTPURL(url) {
		return fetchHTTPSubscription(url)
	}
	return decodeBase64Subscription(url)
}

func isHTTPURL(url string) bool {
	lower := strings.ToLower(url)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
