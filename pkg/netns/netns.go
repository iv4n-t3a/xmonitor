//go:build linux

package netns

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sync"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/netns/dns"
	"github.com/iv4n-t3a/xmonitor/pkg/netns/interfaces"
	"github.com/iv4n-t3a/xmonitor/pkg/netns/nat"
	"github.com/iv4n-t3a/xmonitor/pkg/netns/nftables"
	"github.com/vishvananda/netlink"
	vnetns "github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

const (
	reexecArg   = "netns-join"
	extraFileFd = 3
	selfExe     = "/proc/self/exe"
)

type NetNS struct {
	nsFile        *os.File
	hostVethName  string
	guestVethName string
	guestIP       net.IP
	masqChain     *nftables.Chain

	closed bool
	mu     sync.Mutex
}

func createAndConfigureNs(subnet *net.IPNet, hostIP, guestIP net.IP) (*NetNS, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hostNs, err := vnetns.Get()
	if err != nil {
		return nil, fmt.Errorf("get host network namespace: %w", err)
	}
	defer hostNs.Close()

	handle, err := vnetns.New()
	if err != nil {
		return nil, fmt.Errorf("create network namespace: %w", err)
	}

	ns := &NetNS{nsFile: os.NewFile(uintptr(handle), "xmonitor-netns")}

	defer func() {
		if err := vnetns.Set(hostNs); err != nil && !errors.Is(err, unix.EINVAL) {
			slog.Error("Failed to return to host network namespace", "error", err)
		}
	}()

	if err := interfaces.SetupLoopback(); err != nil {
		return nil, errors.Join(err, ns.close())
	}

	ns.guestIP = guestIP

	ns.hostVethName, ns.guestVethName, err = interfaces.ConfigureVethPair(hostNs, subnet, hostIP, guestIP)
	if err != nil {
		return nil, errors.Join(err, ns.close())
	}

	if err := vnetns.Set(hostNs); err != nil {
		return nil, errors.Join(err, ns.close())
	}

	ns.masqChain, err = nat.SetupNat(subnet, ns.hostVethName)
	if err != nil {
		return nil, errors.Join(err, ns.close())
	}

	return ns, nil
}

func (ns *NetNS) Command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(selfExe, reexecArg, "--", name)
	cmd.Args = append(cmd.Args, args...)
	cmd.ExtraFiles = []*os.File{ns.nsFile}
	return cmd
}

func (ns *NetNS) Run(name string, args ...string) error {
	return ns.Command(name, args...).Run()
}

func (ns *NetNS) GuestIP() net.IP {
	return ns.guestIP
}

func (ns *NetNS) Close() error {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	if ns.closed {
		return nil
	}
	ns.closed = true
	return ns.close()
}

func (ns *NetNS) close() error {
	var errs []error

	if ns.hostVethName != "" {
		if link, err := netlink.LinkByName(ns.hostVethName); err == nil {
			if err := netlink.LinkDel(link); err != nil {
				errs = append(errs, fmt.Errorf("delete veth pair: %w", err))
			}
		} else if !errors.Is(err, netlink.LinkNotFoundError{}) {
			errs = append(errs, fmt.Errorf("get veth %s: %w", ns.hostVethName, err))
		}
	}
	if ns.masqChain != nil {
		if err := ns.masqChain.Cancel(); err != nil {
			errs = append(errs, err)
		}
	}
	if ns.nsFile != nil {
		if err := ns.nsFile.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close network namespace handle: %w", err))
		}
	}

	return errors.Join(errs...)
}

func init() {
	if len(os.Args) > 1 && os.Args[1] == reexecArg {
		if err := joinNetNSAndReexec(); err != nil {
			fmt.Fprintln(os.Stderr, "netns:", err)
			os.Exit(1)
		}
	}
}

// joinNetNSAndReexec joins the network namespace the parent passed as an
// inherited file descriptor.
//
// Invoked as: <binary> netns-join -- <cmd> [args...]
func joinNetNSAndReexec() error {
	if len(os.Args) < 4 || os.Args[2] != "--" {
		return fmt.Errorf("invalid %s invocation", reexecArg)
	}

	runtime.LockOSThread()

	if err := unix.Setns(extraFileFd, unix.CLONE_NEWNET); err != nil {
		return fmt.Errorf("join network namespace: %w", err)
	}

	if err := unix.Unshare(unix.CLONE_NEWNS); err != nil {
		return fmt.Errorf("unshare mount namespace: %w", err)
	}

	if err := dns.SetupDns(config.Nameservers); err != nil {
		return err
	}

	return unix.Exec(os.Args[3], os.Args[3:], os.Environ())
}
