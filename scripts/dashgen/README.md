# dashgen

Generates a ready-to-import Grafana dashboard for xmonitor from a proxy
subscription and a row layout.

[🇷🇺 Русская версия](README.ru.md)

Requires Python 3.10+ and PyYAML (`pip install pyyaml`).

## Usage

```sh
# plain text (dashboard JSON) on stdout, built-in layout
python main.py --subscription-url "$SUBSCRIPTION_URL"

# write to a file
python main.py -o dashboard.json

# custom layout
python main.py --layout layout.yaml -o dashboard.json

# upload straight to the Grafana API
python main.py --upload \
  --grafana-url https://grafana.example.com \
  --grafana-token "$GRAFANA_TOKEN"
```

`python main.py`, `python -m dashgen` (from this directory) and a direct
`dashgen` entry point are equivalent.

## Inputs

| Source | Flag | Environment |
|---|---|---|
| Subscription (base64-encoded link list, or an http(s) URL returning the list on GET) | `--subscription-url` / `-s` | `SUBSCRIPTION_URL` |
| Layout YAML (optional, built-in default otherwise) | `--layout` / `-l` | — |
| Grafana URL / token (for `--upload`) | `--grafana-url`, `--grafana-token` | `GRAFANA_URL`, `GRAFANA_TOKEN` |

Flags take precedence over environment variables.

## Output

- `-o file.json` — write the dashboard JSON to a file,
- `-o -` (default) — plain text on stdout,
- `--upload` — POST the dashboard to Grafana's `/api/dashboards/db`
  (requires `GRAFANA_URL` + `GRAFANA_TOKEN`, or the `--grafana-*` flags).

The imported dashboard asks for the Prometheus datasource that scrapes
xmonitor; everything else is pre-wired.

## Layout

A layout is a YAML mapping with an optional `title`/`uid` and a `rows`
section (see `layout.yaml`). Rows are rendered top to bottom; each row is
either:

- `common` — one row showing all proxies at once; series are distinguished
  by their labels (`proxy_address`, `state`, …),
- `per_proxy` — one row per proxy link in the subscription, every panel
  filtered to that proxy's `proxy_address` label.

Each row lists panels of three kinds: `counters` (how many proxies/series
report `op`, default 1), `statuses` (OK/FAIL only) and `timelines`
(timeseries). A counter entry is either a metric name or a mapping with
`metric`, optional `title`, optional `op` and optional `thresholds` (a
list of `{color, value?}` Grafana steps). Any metric entry may carry an
inline label selector — e.g. `xmonitor_healthcheck_check_status{result="ok"}`
— which is merged with the per-proxy `proxy_address` filter; the bare name
is still looked up in the metric catalog. Unknown metric names are
skipped with a warning.

## Development

Run the test suite:

```sh
pip install -r requirements.txt
python -m pytest
```

