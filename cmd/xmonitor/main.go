//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics/healthcheck"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics/mtu"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics/tcp_connections"
	"github.com/iv4n-t3a/xmonitor/pkg/prometheus"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/client"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/link"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/subscription"
	"github.com/vishvananda/netlink"
	"go.abhg.dev/log/silog"
	"golang.org/x/sys/unix"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "slave-client-exporter" {
		link := os.Args[2]
		slaveExporterMain(link)
	} else {
		masterMain()
	}
}

func masterMain() {
	initLogHandlerWithPreffix("[main]")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	consumer, err := ipc.Listen(getSocketPath())
	if err != nil {
		slog.Error("Failed to create ipc socket", "error", err)
		os.Exit(1)
	}
	defer consumer.Close()

	if err := spawnSlavesForLinksInSubscription(os.Getenv("SUBSCRIPTION_URL")); err != nil {
		slog.Error("Failed to spawn childs", "error", err)
		os.Exit(1)
	}

	exp := prometheus.NewExporter(consumer)

	srv := &http.Server{Addr: config.MetricsListenAddr, Handler: exp.Handler()}
	errCh := make(chan error, 1)
	go func() {
		slog.Info("Metrics server listening", "addr", config.MetricsListenAddr, "path", config.MetricsPath)
		if serveErr := srv.ListenAndServe(); serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
	}()

	go exp.Run(ctx)

	select {
	case <-ctx.Done():
		slog.Info("Received shutdown signal, stopping...")
	case serveErr := <-errCh:
		slog.Error("Metrics server failed", "error", serveErr)
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err = srv.Shutdown(shutdownCtx); err != nil {
		slog.Warn("Metrics server shutdown failed", "error", err)
	}

	slog.Info("Exporter stopped")
}

func slaveExporterMain(url string) {
	initLogHandlerWithPreffix("[slave-client-exporter]")

	if err := setupPdeathsig(); err != nil {
		slog.Error("Failed to setup pdeathsig", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	md, err := link.ParseLink(url)
	if err != nil {
		slog.Error("Failed to parse link", "error", err)
		os.Exit(1)
	}

	p, err := proxy.NewProxy(url)
	if err != nil {
		slog.Error("Failed to create proxy", "error", err)
		os.Exit(1)
	}

	producer, err := ipc.Dial(getSocketPath())
	if err != nil {
		slog.Error("Failed to dial ipc socket", "error", err)
		os.Exit(1)
	}
	defer producer.Close()

	err = unshareAndInitNetworkNamespace()
	if err != nil {
		slog.Error("Failed to init network namespace", "error", err)
		os.Exit(1)
	}

	p.Connect()
	defer p.Disconnect(context.TODO())

	exp := metrics.NewCollector(*md, createMetrics(*md), producer)
	exp.Run(ctx)
}

func spawnSlavesForLinksInSubscription(url string) error {
	links, err := subscription.GetUrlsFromSubscription(url)
	if err != nil {
		slog.Error("Failed to parse subscription", "error", err)
		os.Exit(1)
	}
	slog.Info("Subscription parsed", "links", len(links))

	for _, link := range links {
		slog.Info("Spawning new slave-client-exporter", "link", link)
		cmd := exec.Command(os.Args[0], "slave-client-exporter", link)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			slog.Error("Failed to spawn slave-client-exporter", "link", link, "error", err)
		}
	}

	return nil
}

func setupPdeathsig() error {
	_, _, errno := syscall.RawSyscall(
		syscall.SYS_PRCTL,
		syscall.PR_SET_PDEATHSIG,
		uintptr(syscall.SIGTERM),
		0,
	)
	if errno != 0 {
		return fmt.Errorf("PRCTL failed, errno=%d", errno)
	}
	return nil
}

func unshareAndInitNetworkNamespace() error {
	if err := unix.Unshare(unix.CLONE_NEWNET); err != nil {
		return err
	}

	link, err := netlink.LinkByName("lo")
	if err != nil {
		slog.Error("Failed to get loopback interface", "error", err)
		return fmt.Errorf("Failed to get loopback interface: %w", err)
	}

	if link.Attrs().Flags&net.FlagUp != 0 {
		slog.Info("Loopback interface is already up")
		return nil
	}

	if err := netlink.LinkSetUp(link); err != nil {
		slog.Error("Failed to bring loopback interface up", "error", err)
		return fmt.Errorf("Failed to bring loopback up: %w", err)
	}

	slog.Info("Loopback interface successfully brought up")
	return nil
}

func createMetrics(md link.ProxyMetadata) []metrics.Metric {
	var checkers []metrics.Metric

	if config.EnableHealthcheckMetric {
		checkers = append(checkers, healtcheck.NewMetric(config.HealthcheckURL))
	}
	if config.EnableMTUMetric {
		checkers = append(checkers, mtu.NewMetric())
	}
	if config.EnableTCPConnectionsMetrics {
		checkers = append(checkers, tcp_connections.NewMetric(md))
	}

	return checkers
}

func initLogHandlerWithPreffix(preffix string) {
	handler := silog.NewHandler(os.Stdout, nil).WithPrefix(preffix)
	slog.SetDefault(slog.New(handler))
}

func getSocketPath() string {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")

	if runtimeDir == "" {
		runtimeDir = "/tmp"
	}

	return fmt.Sprintf("%s/xmonitor.sock", runtimeDir)
}
