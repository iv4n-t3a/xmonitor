//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/iv4n-t3a/xmonitor/config"
	"github.com/iv4n-t3a/xmonitor/pkg/ipc"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics/healthcheck"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics/mtu"
	"github.com/iv4n-t3a/xmonitor/pkg/metrics/tcp_connections"
	"github.com/iv4n-t3a/xmonitor/pkg/netns"
	"github.com/iv4n-t3a/xmonitor/pkg/prometheus"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/client"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/link"
	"github.com/iv4n-t3a/xmonitor/pkg/proxy/subscription"
	"go.abhg.dev/log/silog"
)

const self = "/proc/self/exe"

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

	nsTracker := netns.NewNetNSTracker()
	defer nsTracker.CloseAll()

	if err := spawnSlavesForLinksInSubscription(os.Getenv("SUBSCRIPTION_URL"), nsTracker); err != nil {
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

	p.Connect()
	defer p.Disconnect(context.TODO())

	exp := metrics.NewCollector(*md, createMetrics(*md), producer)
	exp.Run(ctx)
}

func spawnSlavesForLinksInSubscription(url string, nsTracker *netns.NetNSTracker) error {
	links, err := subscription.GetUrlsFromSubscription(url)
	if err != nil {
		slog.Error("Failed to parse subscription", "error", err)
		os.Exit(1)
	}
	slog.Info("Subscription parsed", "links", len(links))

	for _, link := range links {
		slog.Info("Spawning new slave-client-exporter", "link", link)

		ns, err := nsTracker.CreateAndConfigureNetNS()
		if err != nil {
			slog.Error("Failed to create network namespace", "link", link, "error", err)
			continue
		}

		cmd := ns.Command(self, "slave-client-exporter", link)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr

		if err := cmd.Start(); err != nil {
			slog.Error("Failed to spawn slave-client-exporter", "link", link, "error", err)
			if err := nsTracker.Close(ns); err != nil {
				slog.Error("Failed to close network namespace", "error", err)
			}
			continue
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
