# XMonitor

Prometheus metrics exporter for XRay proxies. It takes a subscription and then exports metrics helpful for detecting DPI fingerprint in your proxy instance.

## How it works

The implementation runs a separate process for each proxy in subscription. Each process sets up a network namespace and namespace-wide tun proxy configuration.
Xmonitor is using unix domain socket to send metrics samples from slaves to master to import them to prometheus.

```mermaid
graph TD
    subgraph Subscription[External network]
        P1[Proxy 1]
        P2[Proxy 2]
        PN[Proxy N]
    end

    subgraph Isolation[Per-Process Network namespaces]
        NS1[Network Namespace 1<br>+ TUN Proxy Config]
        NS2[Network Namespace 2<br>+ TUN Proxy Config]
        NSN[Network Namespace N<br>+ TUN Proxy Config]
    end

    subgraph Xmonitor[Xmonitor Metrics Pipeline]
        SC1[Slave Metrics Collector 1]
        SC2[Slave Metrics Collector 2]
        SCN[Slave Metrics Collector N]
        UDS(("Unix Domain Socket"))
        Master[Xmonitor Master]
    end

    Prometheus[Prometheus]

    %% Namespace to proxy setup
    P1 -->|connects| NS1
    P2 -->|connects| NS2
    PN -->|connects| NSN

    %% Processes to network namespaces
    NS1 -.->|spawns & setups| SC1
    NS2 -.->|spawns & setups| SC2
    NSN -.->|spawns & setups| SCN

    %% Slave to Master via UDS
    SC1 -->|sends samples| UDS
    SC2 -->|sends samples| UDS
    SCN -->|sends samples| UDS

    UDS -->|forwards aggregated samples| Master
    Master -->|imports / exposes metrics| Prometheus
```

## Build

```bash
# with make
make

# or with raw go build
go build -o xmonitor ./cmd/xmonitor
```

## Usage

```bash
SUBSCRIPTION_URL="" ./xmonitor-exporter
```

`SUBSCRIPTION_URL` supports subscription as:

- base64 encoded list of urls
- http(s) subscription link — fetched once at startup; the response may be a
  plain link list or base64-wrapped (standard or URL-safe alphabet)

Then scrape `http://127.0.0.1:9102/metrics`.

**Note**: network namespace operations and raw icmp socket creation requires root.

### Docker

```bash
# docker compose (edit SUBSCRIPTION_URL in docker-compose.yml first)
docker compose up -d --build

# or plain docker
docker build -t xmonitor-exporter .
docker run -d --name xmonitor-exporter \
  -e SUBSCRIPTION_URL="dmxlc3M6Ly8...<your base64 subscription>" \
  -p 127.0.0.1:9102:9102 \
  xmonitor-exporter
```

## Metrics

All proxy-scoped metrics carry the base labels
`protocol`, `instance`, `name`, `proxy_address`, `stable_id`:

- `protocol` — protocol of the link (`vless`, `vmess`, `shadowsocks`, `trojan`);
- `name` — the link's `#fragment` remark (fallback `unnamed`);
- `proxy_address` — proxy server `address:port`;
- `stable_id` — xray id of the link: the UUID for vless/vmess, a
  `sha256(password)[:16]` hash for ss/trojan so the password is never exported.

| Metric | Labels (beyond base) | Meaning |
|---|---|---|
| `xmonitor_healthcheck_check_status` | `result` | Result of the check through the proxy; `result` is one of `ok`, `dns_error`, `connection_refused`, `network_is_unreachable`, `dial_timeout`, `timeout`, `tls_handshake_error`, `connection_reset_by_peer`, `other`; the active result is `1`, the rest `0` |
| `xmonitor_healthcheck_latency_ms` | `target` | Check latency in milliseconds |
| `xmonitor_mtu` | `target` | MTU through proxy |
| `xmonitor_tcp_connections` | `state` | Connections towards the proxy server per TCP state |
| `xmonitor_tcp_connections_send_queue_bytes` | `state`, `local`, `remote` | Send-Q per connection; persistently > 0 on `ESTABLISHED` suggests a middlebox is dropping packets |
| `xmonitor_tcp_connections_finwait1_age_seconds` | `local`, `remote` | Seconds a connection has been stuck in `FIN_WAIT1`; accumulation indicates closing packets are being discarded |

### MTU test

The test reproduces this shell loop with DF-flagged ICMP metricss:

```bash
for size in 1500 1472 1420 1400 1360 1280; do
    ping -M do -s $((size - 28)) -c 2 -W 2 1.1.1.1
done
```

The first size that fails is exported in `xmonitor_mtu

## Credits

- https://github.com/xtls/xray-core
- https://github.com/lilendian0x00/xray-knife
- https://github.com/goxray/tun (client flow ported into `pkg/proxy/client/xray`)
