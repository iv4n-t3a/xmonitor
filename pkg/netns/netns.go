//go:build linux

// Package netns runs commands inside a fresh network namespace connected to
// the host network through a veth pair. Traffic leaving the namespace is
// masqueraded on the host, so processes inside have full internet access.
// DNS queries from inside the namespace are relayed to the host's own
// resolvers; when the network blocks plain DNS, queries are escalated to
// DNS-over-HTTPS. Both lists are overridable with the XMONITOR_NETNS_DNS env
// var.
//
// Requires root privileges (CAP_NET_ADMIN for the veth pair and routes,
// CAP_SYS_ADMIN for joining namespaces). The host firewall must also allow
// forwarding from the namespace.
package netns

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/miekg/dns"
	"github.com/sagernet/nftables"
	"github.com/sagernet/nftables/expr"
	"github.com/vishvananda/netlink"
	vnetns "github.com/vishvananda/netns"
	"golang.org/x/sys/unix"
)

const (
	// reexecArg selects the helper mode registered in init: any binary
	// importing this package run as `<binary> netns-join -- <cmd> [args...]`
	// joins the network namespace inherited from the parent and execs cmd.
	reexecArg = "netns-join"

	netnsFdEnv        = "XMONITOR_NETNS_FD"
	resolvConfPathEnv = "XMONITOR_NETNS_RESOLV_CONF"

	// extraFileFd is the child-side descriptor of the network namespace
	// handle passed through cmd.ExtraFiles (the first slot after
	// stdin/stdout/stderr).
	extraFileFd = 3

	vethMTU = 1500

	ipForwardPath = "/proc/sys/net/ipv4/ip_forward"
)

// NetNS is a network namespace connected to the host network through a veth
// pair. Close releases its resources; the namespace itself disappears once
// Close is called and every command spawned from it has exited.
type NetNS struct {
	nsFile         *os.File      // handle that keeps the anonymous namespace alive
	resolvConfPath string        // resolv.conf generated for the namespace
	hostVethName   string        // veth end living in the host namespace
	guestVethName  string        // veth end living inside the namespace
	guestIP        net.IP        // address assigned to the guest end
	nftChain       string        // nftables chain carrying the masquerade rule
	dnsServers     []*dns.Server // relays DNS to the host's resolvers
	releaseForward func()        // restores ip_forward once the last namespace closes

	closed bool
	mu     sync.Mutex
}

// newNS creates a network namespace with internet access through a veth
// pair. The guest end of the pair is configured inside the new namespace
// with the default route pointed at the host end; the host end is
// masqueraded so the namespace reaches the internet through the host.
func newNS() (*NetNS, error) {
	// The setup switches the calling thread between namespaces, so pin the
	// goroutine to one OS thread for the whole setup.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hostNs, err := vnetns.Get()
	if err != nil {
		return nil, fmt.Errorf("get host network namespace: %w", err)
	}
	defer hostNs.Close()

	// Unshare the current thread into a fresh, anonymous namespace. The
	// returned handle is what keeps it alive until the spawned commands
	// join it; it is released by Close.
	handle, err := vnetns.New()
	if err != nil {
		return nil, fmt.Errorf("create network namespace: %w", err)
	}

	ns := &NetNS{nsFile: os.NewFile(uintptr(handle), "xmonitor-netns")}

	// From here on the current thread is inside the new namespace; make
	// sure every exit path returns it to the host namespace.
	defer func() {
		if err := vnetns.Set(hostNs); err != nil && !errors.Is(err, unix.EINVAL) {
			slog.Error("Failed to return to host network namespace", "error", err)
		}
	}()

	if err := setupLoopback(); err != nil {
		return nil, errors.Join(err, ns.close())
	}

	hostIP, guestIP, subnet := allocSubnet()
	ns.guestIP = guestIP
	ns.hostVethName, ns.guestVethName = newVethPairNames()

	if err := setupVethPair(hostNs, subnet, ns.hostVethName, ns.guestVethName, hostIP, guestIP); err != nil {
		return nil, errors.Join(err, ns.close())
	}

	ns.nftChain, ns.releaseForward, err = setupNAT(subnet, ns.hostVethName)
	if err != nil {
		return nil, errors.Join(err, ns.close())
	}

	plainUpstreams, dohEndpoints, err := dnsUpstreams()
	if err != nil {
		return nil, errors.Join(err, ns.close())
	}

	ns.dnsServers, err = startDNSForwarder(hostIP, plainUpstreams, dohEndpoints)
	if err != nil {
		return nil, errors.Join(err, ns.close())
	}

	ns.resolvConfPath, err = prepareResolvConf(hostIP)
	if err != nil {
		return nil, errors.Join(err, ns.close())
	}

	return ns, nil
}

func (ns *NetNS) Command(name string, args ...string) *exec.Cmd {
	cmd := exec.Command(wrapperPath(), reexecArg, "--", resolveCommandPath(name))
	cmd.Args = append(cmd.Args, args...)
	cmd.Env = append(os.Environ(),
		netnsFdEnv+"="+strconv.Itoa(extraFileFd),
		resolvConfPathEnv+"="+ns.resolvConfPath,
	)
	cmd.ExtraFiles = []*os.File{ns.nsFile}
	return cmd
}

func (ns *NetNS) GuestIP() net.IP {
	return ns.guestIP
}

// Close releases the host-side resources of the namespace: the masquerade
// rule, the veth pair, the generated resolv.conf and the namespace handle.
// The namespace itself stays alive until the last process inside it exits;
// commands spawned with Command should therefore have finished by the time
// Close is called. Close is idempotent.
func (ns *NetNS) Close() error {
	ns.mu.Lock()
	defer ns.mu.Unlock()
	if ns.closed {
		return nil
	}
	ns.closed = true
	return ns.close()
}

// close releases the host-side resources; the caller must hold ns.mu.
func (ns *NetNS) close() error {
	var errs []error

	for _, srv := range ns.dnsServers {
		srv.Shutdown()
	}
	if ns.hostVethName != "" {
		if link, err := netlink.LinkByName(ns.hostVethName); err == nil {
			if err := netlink.LinkDel(link); err != nil {
				errs = append(errs, fmt.Errorf("delete veth pair: %w", err))
			}
		} else if !errors.Is(err, netlink.LinkNotFoundError{}) {
			errs = append(errs, fmt.Errorf("get veth %s: %w", ns.hostVethName, err))
		}
	}
	if ns.nftChain != "" {
		if err := deleteMasqChain(ns.nftChain); err != nil {
			errs = append(errs, err)
		}
	}
	if ns.releaseForward != nil {
		ns.releaseForward()
	}
	if ns.resolvConfPath != "" {
		os.Remove(ns.resolvConfPath)
	}
	if ns.nsFile != nil {
		if err := ns.nsFile.Close(); err != nil {
			errs = append(errs, fmt.Errorf("close network namespace handle: %w", err))
		}
	}

	return errors.Join(errs...)
}

// setupLoopback brings the loopback interface of the current network
// namespace up; a fresh namespace has it down by default.
func setupLoopback() error {
	link, err := netlink.LinkByName("lo")
	if err != nil {
		return fmt.Errorf("get loopback interface: %w", err)
	}

	if link.Attrs().Flags&net.FlagUp != 0 {
		slog.Info("Loopback interface is already up")
		return nil
	}

	if err := netlink.LinkSetUp(link); err != nil {
		return fmt.Errorf("bring loopback interface up: %w", err)
	}

	slog.Info("Loopback interface brought up")
	return nil
}

// setupVethPair creates a veth pair for the namespace, configures the guest
// end (address and default route) inside the current namespace and moves the
// host end to hostNs where it gets the gateway address.
//
// Must be called with the current thread inside the new namespace and pinned
// with runtime.LockOSThread; on return the thread is inside hostNs.
func setupVethPair(hostNs vnetns.NsHandle, subnet *net.IPNet, hostVethName, guestVethName string, hostIP, guestIP net.IP) error {
	// The pair is created in the current (new) namespace.
	veth := &netlink.Veth{
		LinkAttrs: netlink.LinkAttrs{Name: guestVethName, MTU: vethMTU},
		PeerName:  hostVethName,
	}
	if err := netlink.LinkAdd(veth); err != nil {
		return fmt.Errorf("create veth pair: %w", err)
	}

	guest, err := netlink.LinkByName(guestVethName)
	if err != nil {
		return fmt.Errorf("get veth %s: %w", guestVethName, err)
	}

	if err := netlink.AddrAdd(guest, &netlink.Addr{IPNet: &net.IPNet{IP: guestIP, Mask: subnet.Mask}}); err != nil {
		return fmt.Errorf("assign address to %s: %w", guestVethName, err)
	}
	if err := netlink.LinkSetUp(guest); err != nil {
		return fmt.Errorf("bring %s up: %w", guestVethName, err)
	}
	if err := netlink.RouteAdd(&netlink.Route{Dst: nil, Gw: hostIP, LinkIndex: guest.Attrs().Index}); err != nil {
		return fmt.Errorf("add default route via %s: %w", hostIP, err)
	}

	// Move the host end to the host namespace.
	host, err := netlink.LinkByName(hostVethName)
	if err != nil {
		return fmt.Errorf("get veth %s: %w", hostVethName, err)
	}
	if err := netlink.LinkSetNsFd(host, int(hostNs)); err != nil {
		return fmt.Errorf("move %s to the host network namespace: %w", hostVethName, err)
	}

	// From here on the host end is configured in the host namespace; on
	// failure the pair is removed again.
	if err := vnetns.Set(hostNs); err != nil {
		return fmt.Errorf("return to the host network namespace: %w", err)
	}
	host, err = netlink.LinkByName(hostVethName)
	if err != nil {
		return fmt.Errorf("get veth %s in the host network namespace: %w", hostVethName, err)
	}
	if err := netlink.AddrAdd(host, &netlink.Addr{IPNet: &net.IPNet{IP: hostIP, Mask: subnet.Mask}}); err != nil {
		netlink.LinkDel(host)
		return fmt.Errorf("assign address to %s: %w", hostVethName, err)
	}
	if err := netlink.LinkSetUp(host); err != nil {
		netlink.LinkDel(host)
		return fmt.Errorf("bring %s up: %w", hostVethName, err)
	}

	return nil
}

// setupNAT installs a masquerade rule for the guest subnet in an nftables
// nat chain (one chain per namespace under the shared xmonitor table) and
// enables IPv4 forwarding so the guest can reach the internet through the
// host. The returned release function restores the forwarding flag once the
// last namespace that enabled it is closed.
func setupNAT(subnet *net.IPNet, hostVethName string) (chainName string, release func(), err error) {
	chainName = "ns_" + rand.Text()[:8]

	if err := installMasqChain(chainName, subnet, hostVethName); err != nil {
		// A concurrent xmonitor process may have created the table between
		// our ListTables and AddTable; retry once.
		if err = installMasqChain(chainName, subnet, hostVethName); err != nil {
			deleteMasqChain(chainName) // best effort
			return "", nil, err
		}
	}

	release, err = enableIPForward()
	if err != nil {
		deleteMasqChain(chainName) // best effort
		return "", nil, err
	}

	return chainName, release, nil
}

const nftTableName = "xmonitor"

// nftMu serializes nftables changes of this process; concurrent create and
// delete requests for the shared table would race in the kernel otherwise.
var nftMu sync.Mutex

// installMasqChain creates the shared table if needed and adds a nat chain
// with an "ip saddr <subnet> masquerade" rule for the namespace.
func installMasqChain(chainName string, subnet *net.IPNet, hostVethName string) error {
	nftMu.Lock()
	defer nftMu.Unlock()

	conn, err := nftables.New()
	if err != nil {
		return fmt.Errorf("dial netfilter: %w", err)
	}

	table, err := getOrCreateTable(conn)
	if err != nil {
		return err
	}

	chain := conn.AddChain(&nftables.Chain{
		Name:     chainName,
		Table:    table,
		Type:     nftables.ChainTypeNAT,
		Hooknum:  nftables.ChainHookPostrouting,
		Priority: nftables.ChainPriorityNATSource,
	})

	conn.AddRule(&nftables.Rule{
		Table: table,
		Chain: chain,
		Exprs: []expr.Any{
			// Skip packets leaving through the namespace's own veth so
			// guest-to-guest traffic is not masqueraded.
			&expr.Meta{Key: expr.MetaKeyOIFNAME, Register: 1},
			&expr.Cmp{Op: expr.CmpOpNeq, Register: 1, Data: ifname(hostVethName)},
			// Load the IPv4 source address into register 1.
			&expr.Payload{
				OperationType: expr.PayloadLoad,
				DestRegister:  1,
				Base:          expr.PayloadBaseNetworkHeader,
				Offset:        12, // source address offset within the IPv4 header
				Len:           4,
			},
			// Apply the subnet mask.
			&expr.Bitwise{
				SourceRegister: 1,
				DestRegister:   1,
				Len:            4,
				Mask:           subnet.Mask,
				Xor:            []byte{0, 0, 0, 0},
			},
			// Match the subnet address.
			&expr.Cmp{Op: expr.CmpOpEq, Register: 1, Data: subnet.IP.To4()},
			&expr.Masq{},
		},
	})

	if err := conn.Flush(); err != nil {
		return fmt.Errorf("install masquerade rule: %w", err)
	}
	return nil
}

// getOrCreateTable returns the shared xmonitor table, creating it if needed.
func getOrCreateTable(conn *nftables.Conn) (*nftables.Table, error) {
	tables, err := conn.ListTables()
	if err != nil {
		return nil, fmt.Errorf("list nftables tables: %w", err)
	}
	for _, t := range tables {
		if t.Name == nftTableName && t.Family == nftables.TableFamilyIPv4 {
			return t, nil
		}
	}
	return conn.AddTable(&nftables.Table{
		Name:   nftTableName,
		Family: nftables.TableFamilyIPv4,
	}), nil
}

// deleteMasqChain removes the namespace's masquerade chain. The shared table
// is left in place: other namespaces (and possibly other xmonitor processes)
// may still use it, and an empty table is harmless.
func deleteMasqChain(chainName string) error {
	nftMu.Lock()
	defer nftMu.Unlock()

	conn, err := nftables.New()
	if err != nil {
		return fmt.Errorf("dial netfilter: %w", err)
	}

	chains, err := conn.ListChains()
	if err != nil {
		return fmt.Errorf("list nftables chains: %w", err)
	}
	for _, c := range chains {
		if c.Name != chainName {
			continue
		}
		conn.DelChain(&nftables.Chain{
			Name:  chainName,
			Table: &nftables.Table{Name: nftTableName, Family: nftables.TableFamilyIPv4},
		})
		if err := conn.Flush(); err != nil {
			return fmt.Errorf("delete masquerade chain: %w", err)
		}
		return nil
	}
	return nil
}

// ifname pads an interface name to the IFNAMSIZ-wide string nftables meta
// expressions compare against.
func ifname(name string) []byte {
	b := make([]byte, 16)
	copy(b, name+"\x00")
	return b
}

var (
	forwardMu        sync.Mutex
	forwardRefs      int
	forwardPrevValue string
)

// enableIPForward turns IPv4 forwarding on, remembering the previous value
// so the returned release function can restore it once every namespace that
// enabled it has been closed.
func enableIPForward() (func(), error) {
	forwardMu.Lock()
	defer forwardMu.Unlock()

	cur, err := os.ReadFile(ipForwardPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", ipForwardPath, err)
	}
	if strings.TrimSpace(string(cur)) != "1" {
		if err := os.WriteFile(ipForwardPath, []byte("1\n"), 0o644); err != nil {
			return nil, fmt.Errorf("enable ip forwarding: %w", err)
		}
		forwardPrevValue = strings.TrimSpace(string(cur))
	}

	forwardRefs++
	return func() {
		forwardMu.Lock()
		defer forwardMu.Unlock()
		if forwardRefs == 0 {
			return
		}
		forwardRefs--
		if forwardRefs == 0 && forwardPrevValue != "" {
			os.WriteFile(ipForwardPath, []byte(forwardPrevValue+"\n"), 0o644) // best effort
			forwardPrevValue = ""
		}
	}, nil
}

var subnetSeq = func() *atomic.Uint32 {
	var seq atomic.Uint32
	seed := make([]byte, 1)
	if _, err := rand.Read(seed); err != nil {
		panic(fmt.Sprintf("netns: seed subnet allocation: %v", err))
	}
	seq.Store(uint32(seed[0]) + 1)
	return &seq
}()

// allocSubnet reserves a /24 from 10.201.0.0/16 for one namespace: the host
// end of the veth pair gets .1 and the guest end .2.
func allocSubnet() (hostIP, guestIP net.IP, subnet *net.IPNet) {
	n := subnetSeq.Add(1) % 256
	subnet = &net.IPNet{
		IP:   net.IPv4(10, 201, byte(n), 0),
		Mask: net.CIDRMask(24, 32),
	}
	return net.IPv4(10, 201, byte(n), 1), net.IPv4(10, 201, byte(n), 2), subnet
}

// newVethPairNames returns unique host/guest veth names for one namespace.
// Names are capped at 15 characters (IFNAMSIZ).
func newVethPairNames() (host, guest string) {
	suffix := rand.Text()[:5]
	return "vxm-" + suffix + "-m", "vxm-" + suffix + "-s"
}

// prepareResolvConf writes a resolv.conf pointing at the DNS forwarder on
// the host end of the veth pair; it is bind-mounted into spawned commands.
func prepareResolvConf(nameserver net.IP) (string, error) {
	content := "# generated by xmonitor netns\nnameserver " + nameserver.String() + "\n"

	f, err := os.CreateTemp("", "xmonitor-resolv-*.conf")
	if err != nil {
		return "", fmt.Errorf("create resolv.conf: %w", err)
	}
	defer f.Close()
	if _, err := f.WriteString(content); err != nil {
		os.Remove(f.Name())
		return "", fmt.Errorf("write resolv.conf: %w", err)
	}
	return f.Name(), nil
}

// defaultDohEndpoints are used to escalate queries when plain DNS is
// blocked. They are IP literals so reaching them does not itself depend on
// DNS (the certificates include the IPs in their SANs).
var defaultDohEndpoints = []string{
	"https://1.1.1.1/dns-query",
	"https://1.0.0.1/dns-query",
}

// dnsUpstreams returns the resolvers the master relays queries to. The plain
// list defaults to the nameservers of the master's /etc/resolv.conf —
// loopback ones included, since the forwarder runs in the master's namespace
// where they work. XMONITOR_NETNS_DNS overrides both lists: entries may be
// plain addresses ("1.1.1.1") or DoH URLs ("https://1.1.1.1/dns-query").
func dnsUpstreams() (plain []string, doh []string, err error) {
	raw := os.Getenv("XMONITOR_NETNS_DNS")
	if raw == "" {
		data, err := os.ReadFile("/etc/resolv.conf")
		if err != nil {
			return nil, nil, fmt.Errorf("read /etc/resolv.conf: %w", err)
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 2 && fields[0] == "nameserver" {
				raw += fields[1] + ","
			}
		}
		doh = defaultDohEndpoints
	}

	for _, s := range strings.Split(raw, ",") {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
			doh = append(doh, s)
			continue
		}
		if _, _, err := net.SplitHostPort(s); err != nil {
			s = net.JoinHostPort(s, "53")
		}
		plain = append(plain, s)
	}
	if len(plain) == 0 && len(doh) == 0 {
		return nil, nil, fmt.Errorf("no DNS upstreams found, set XMONITOR_NETNS_DNS")
	}
	return plain, doh, nil
}

// startDNSForwarder serves DNS on the host end of the veth pair, relaying
// queries to the host's own resolvers. A namespace cannot reach the host's
// resolvers directly — they usually live on loopback (systemd-resolved's
// 127.0.0.53 or docker's embedded 127.0.0.11) — so the master relays for it.
func startDNSForwarder(hostIP net.IP, plain []string, doh []string) ([]*dns.Server, error) {
	handler := dns.HandlerFunc(func(w dns.ResponseWriter, req *dns.Msg) {
		// Hostile networks answer NXDOMAIN for blocked domains (and can
		// hijack plain resolvers entirely), so an answer from a plain
		// upstream is only final when it succeeded or there is no DoH
		// endpoint to escalate to.
		var fallback *dns.Msg
		for _, upstream := range plain {
			resp, _, err := (&dns.Client{Timeout: 2 * time.Second}).Exchange(req, upstream)
			if err != nil {
				continue
			}
			if resp.Rcode == dns.RcodeSuccess || len(doh) == 0 {
				w.WriteMsg(resp)
				return
			}
			fallback = resp
		}
		for _, endpoint := range doh {
			if resp, err := exchangeDoH(endpoint, req); err == nil {
				w.WriteMsg(resp)
				return
			}
		}
		if fallback != nil {
			w.WriteMsg(fallback)
			return
		}
		msg := new(dns.Msg)
		msg.SetRcode(req, dns.RcodeServerFailure)
		w.WriteMsg(msg)
	})

	addr := net.JoinHostPort(hostIP.String(), "53")
	var servers []*dns.Server

	pc, err := net.ListenPacket("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("listen for dns forwarding: %w", err)
	}
	udpServer := &dns.Server{Net: "udp", PacketConn: pc, Handler: handler}
	go udpServer.ActivateAndServe()
	servers = append(servers, udpServer)

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		udpServer.Shutdown()
		return nil, fmt.Errorf("listen for dns forwarding: %w", err)
	}
	tcpServer := &dns.Server{Net: "tcp", Listener: ln, Handler: handler}
	go tcpServer.ActivateAndServe()
	servers = append(servers, tcpServer)

	return servers, nil
}

// exchangeDoH sends the query to a DNS-over-HTTPS endpoint.
func exchangeDoH(endpoint string, req *dns.Msg) (*dns.Msg, error) {
	buf, err := req.Pack()
	if err != nil {
		return nil, fmt.Errorf("pack query: %w", err)
	}

	resp, err := (&http.Client{Timeout: 3 * time.Second}).Post(endpoint, "application/dns-message", bytes.NewReader(buf))
	if err != nil {
		return nil, fmt.Errorf("DoH exchange: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read DoH response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DoH status %s", resp.Status)
	}

	msg := new(dns.Msg)
	if err := msg.Unpack(body); err != nil {
		return nil, fmt.Errorf("unpack DoH response: %w", err)
	}
	return msg, nil
}

// wrapperPath is the binary that carries the reexec entrypoint.
func wrapperPath() string {
	path, err := os.Executable()
	if err != nil {
		return os.Args[0]
	}
	return path
}

// resolveCommandPath resolves name to an absolute path usable by exec.
func resolveCommandPath(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	if strings.ContainsRune(name, os.PathSeparator) {
		if abs, err := filepath.Abs(name); err == nil {
			return abs
		}
	}
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return name
}

func init() {
	if len(os.Args) > 1 && os.Args[1] == reexecArg {
		if err := joinNetNSAndExec(); err != nil {
			fmt.Fprintln(os.Stderr, "netns:", err)
			os.Exit(1)
		}
	}
}

// joinNetNSAndExec joins the network namespace the parent passed as an
// inherited file descriptor, installs the generated resolv.conf in a private
// mount namespace and execs the real command (os.Args after the "--"
// separator). It never returns on success.
//
// Invoked as: <binary> netns-join -- <cmd> [args...], with the namespace fd
// and the resolv.conf path passed in the environment.
func joinNetNSAndExec() error {
	if len(os.Args) < 4 || os.Args[2] != "--" {
		return fmt.Errorf("invalid %s invocation", reexecArg)
	}

	// The runtime has other threads by now; pin this goroutine to the
	// thread that joins the namespace and exec right after, before any
	// other code can run in the wrong namespace.
	runtime.LockOSThread()

	fd, err := strconv.Atoi(os.Getenv(netnsFdEnv))
	if err != nil {
		return fmt.Errorf("invalid %s: %w", netnsFdEnv, err)
	}
	if err := unix.Setns(fd, unix.CLONE_NEWNET); err != nil {
		return fmt.Errorf("join network namespace: %w", err)
	}

	if err := unix.Unshare(unix.CLONE_NEWNS); err != nil {
		return fmt.Errorf("unshare mount namespace: %w", err)
	}
	// Keep the resolv.conf bind mount out of the host mount namespace.
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("make / private: %w", err)
	}
	if err := unix.Mount(os.Getenv(resolvConfPathEnv), "/etc/resolv.conf", "", unix.MS_BIND, ""); err != nil {
		return fmt.Errorf("bind mount resolv.conf: %w", err)
	}

	env := make([]string, 0, len(os.Environ()))
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, netnsFdEnv+"=") && !strings.HasPrefix(kv, resolvConfPathEnv+"=") {
			env = append(env, kv)
		}
	}

	return unix.Exec(os.Args[3], os.Args[3:], env)
}
