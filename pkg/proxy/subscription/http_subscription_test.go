package subscription

import (
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

const testLinks = "vless://uuid-1@example.com:443#one\nvmess://example.com:443#two"

var wantLinks = []string{
	"vless://uuid-1@example.com:443#one",
	"vmess://example.com:443#two",
}

func TestFetchHTTPSubscription_BodyVariants(t *testing.T) {
	rawURLSafeUnpadded := base64.RawURLEncoding.EncodeToString([]byte(testLinks))

	tests := map[string]string{
		"plain text":                      testLinks,
		"plain text with crlf and blanks": "vless://uuid-1@example.com:443#one\r\n\r\nvmess://example.com:443#two\n",
		"base64 std":                      base64.StdEncoding.EncodeToString([]byte(testLinks)),
		"base64 url-safe unpadded":        rawURLSafeUnpadded,
		"base64 wrapped in newlines":      "\n" + base64.StdEncoding.EncodeToString([]byte(testLinks)) + "\n",
	}

	for name, body := range tests {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				require.Equal(t, http.MethodGet, r.Method)
				_, err := w.Write([]byte(body))
				require.NoError(t, err)
			}))
			defer srv.Close()

			links, err := GetUrlsFromSubscription(srv.URL)
			require.NoError(t, err)
			require.Equal(t, wantLinks, links)
		})
	}
}

func TestFetchHTTPSubscription_NonOKStatus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "not found", http.StatusNotFound)
	}))
	defer srv.Close()

	_, err := GetUrlsFromSubscription(srv.URL)
	require.ErrorContains(t, err, "404")
}

func TestFetchHTTPSubscription_Timeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer srv.Close()

	start := time.Now()
	_, err := fetchHTTPSubscriptionWithTimeout(srv.URL, 100*time.Millisecond)
	require.Error(t, err)
	require.Less(t, time.Since(start), 5*time.Second)
}

func TestFetchHTTPSubscription_EmptyBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	links, err := GetUrlsFromSubscription(srv.URL)
	require.NoError(t, err)
	require.Equal(t, []string{}, links)
}

func TestGetUrlsFromSubscription_WhitespacePaddedURL(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, err := w.Write([]byte(testLinks))
		require.NoError(t, err)
	}))
	defer srv.Close()

	links, err := GetUrlsFromSubscription(" \n" + srv.URL + "\n ")
	require.NoError(t, err)
	require.Equal(t, wantLinks, links)
}

func TestIsHTTPURL(t *testing.T) {
	tests := map[string]bool{
		"http://example.com/sub":  true,
		"https://example.com/sub": true,
		"HTTPS://example.com/sub": true,
		"dmxlc3M6Ly8...":          false,
		"":                        false,
		"ftp://example.com/sub":   false,
	}

	for url, want := range tests {
		require.Equal(t, want, isHTTPURL(url), url)
	}
}
