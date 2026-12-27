# XMonitor

[🇷🇺 Русская версия](README.ru.md)

XMonitor is a metrics exporter for xray proxies that watches how DPI
(TSPU) behaves and how it changes over time.

See [project wiki](https://github.com/iv4n-t3a/xmonitor/wiki)

## Quickstart

Docker (recommended):

```bash
docker run -d --name xmonitor \
  --cap-add SYS_ADMIN --cap-add NET_ADMIN \
  -e SUBSCRIPTION_URL="https://example.com/sub" \
  -p 127.0.0.1:9102:9102 \
  --restart unless-stopped \
  iv4nt3a/xmonitor
```

or with docker compose (edit `SUBSCRIPTION_URL` in `docker-compose.yml` first):

```bash
docker compose up -d
```

Binary:

```bash
make # or download from releases page
SUBSCRIPTION_URL="vless://..." sudo ./xmonitor
```

Then scrape `http://127.0.0.1:9102/metrics`.

`SUBSCRIPTION_URL` accepts a base64-encoded link list or an http(s)
subscription link, fetched once at startup.

**NOTE**: xmonitor requires SYS_ADMIN and NET_ADMIN capabilities to manage it's slaves network namespaces and access raw sockets.
Without capabilities xmonitor or some metrics will not work.

## Dashboards generation

`scripts/dashgen` generates a ready-to-import Grafana dashboard JSON from SUBSCRIPTION_URL.

```bash
pip install -r scripts/dashgen/requirements.txt
python scripts/dashgen/main.py --subscription-url "$SUBSCRIPTION_URL" -o dashboard.json
```

Custom layouts and direct upload to the Grafana API are covered
in [Dashboards](docs/Dashboards.md).

## Collected metrics

Per proxy link the exporter reports:

- **healthcheck**
- **MTU** - [«Август 2026 отвал серверов. Почему ваш VLESS/Reality не работает»](https://web.archive.org/web/20260804160553/https://habr.com/ru/articles/1066610/).
- **TCP state** - connections to the proxy server per kernel state, their
  Send-Q and how long they are stuck in `FIN_WAIT1`.

## Credits

- https://github.com/kutovoys/xray-checker
- https://github.com/xtls/xray-core
- https://github.com/lilendian0x00/xray-knife
- https://github.com/goxray/tun (client flow ported into `pkg/proxy/client/xray`)
