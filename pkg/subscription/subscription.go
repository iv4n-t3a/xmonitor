package subscription

func GetUrlsFromSubscription(url string) ([]string, error) {
	// TODO: Other subscription types
	return decodeBase64Subscription(url)
}
