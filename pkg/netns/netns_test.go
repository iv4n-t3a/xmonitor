//go:build linux

package netns_test

import (
	"net/http"
	"os"
	"testing"

	"github.com/iv4n-t3a/xmonitor/pkg/netns"
	probing "github.com/prometheus-community/pro-bing"
	"github.com/stretchr/testify/require"
	"github.com/vishvananda/netlink"
)

func TestCommandRunsInNetworkNamespace(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("requires root privileges")
	}

	tracker := netns.NewNetNSTracker()
	t.Cleanup(func() { require.NoError(t, tracker.CloseAll()) })

	ns, err := tracker.CreateAndConfigureNetNS()
	require.NoError(t, err)

	cmd := ns.Command("/proc/self/exe", "-test.run", "TestNetNSHelperProcess")
	cmd.Env = append(os.Environ(),
		"netnsTestHelper=1",
		"netnsTestExpectedIP="+ns.GuestIP().String(),
	)

	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
}

func TestNetNSHelperProcess(t *testing.T) {
	if os.Getenv("netnsTestHelper") != "1" {
		t.Skip("helper process spawned by TestCommandRunsInNetworkNamespace")
	}

	if expected := os.Getenv("netnsTestExpectedIP"); expected != "" {
		require.True(t, hasAddr(t, expected), "namespace should have address %s", expected)
	}

	pinger, err := probing.NewPinger("127.0.0.1")
	require.NoError(t, err)
	pinger.Count = 1
	require.NoError(t, pinger.Run())
	require.Equal(t, 1, pinger.Statistics().PacketsRecv)

	resp, err := http.Get("https://api.ipify.org")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
}

func hasAddr(t *testing.T, expected string) bool {
	t.Helper()

	links, err := netlink.LinkList()
	require.NoError(t, err)

	for _, link := range links {
		addrs, err := netlink.AddrList(link, netlink.FAMILY_V4)
		require.NoError(t, err)

		for _, addr := range addrs {
			if addr.IP.String() == expected {
				return true
			}
		}
	}

	return false
}
