"""XMonitor → Grafana dashboard generator.

Components:
  subscription  — resolve SUBSCRIPTION_URL (base64 blob or http URL) into
                  per-proxy metadata,
  layout        — dashboard layout (named rows) and the baked-in default
                  layout,
  metrics       — catalog of xmonitor metrics (titles, units, legends,
                  aggregations),
  panels        — PromQL expressions and Grafana panel JSON,
  dashgenerator — generate the full dashboard from a layout + proxies,
  grafana       — upload the dashboard through the Grafana HTTP API,
  cli           — argparse wiring of all of the above.
"""

__version__ = "2.0.0"
