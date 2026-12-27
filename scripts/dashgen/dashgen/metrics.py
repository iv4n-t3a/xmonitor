"""Catalog of xmonitor metrics with the presentation knowledge dashgen needs
to build sensible panels: display title, Grafana unit, description (the
metric's HELP text), legend template and the aggregation applied when a
common row shows all proxies at once.

Legend templates are Grafana legend formats (`{{label}}`). The `agg`
templates take `{expr}` as placeholder and collapse series per proxy so a
common row draws one series per proxy (distinguished by its labels). The
optional `timeline_title` overrides the title of the timeline view, and
`style` ("line" or "bars") its draw style.
"""

from __future__ import annotations

METRICS: dict[str, dict[str, str]] = {
    "xmonitor_healthcheck_check_status": {
        "title": "Check status",
        "unit": "none",
        "desc": (
            "Result of the check through the proxy: exactly one result series "
            "(ok, dns_error, connection_refused, network_is_unreachable, "
            "dial_timeout, timeout, tls_handshake_error, "
            "connection_reset_by_peer, other) is 1 per round, the rest are 0."
        ),
        "legend": "{{result}} ({{proxy_address}})",
        "agg": "max by (proxy_address, result) ({expr})",
        "filter": "",
        "timeline_title": "Check result",
        "style": "bars",
    },
    "xmonitor_healthcheck_latency_ms": {
        "title": "Health latency",
        "unit": "ms",
        "desc": "Latency of the check through the proxy in milliseconds (-1 on failure).",
        "legend": "{{proxy_address}}",
        "agg": "avg by (proxy_address) ({expr})",
        "filter": " >= 0",  # drop the -1 failure sentinel from timelines
    },
    "xmonitor_mtu": {
        "title": "MTU",
        "unit": "none",
        "desc": "MTU value for proxy interface",
        "legend": "{{proxy_address}}",
        "agg": "avg by (proxy_address) ({expr})",
        "filter": "",
    },
    "xmonitor_tcp_connections": {
        "title": "TCP connections",
        "unit": "short",
        "desc": "Number of TCP connections to the proxy server per state, from the kernel socket table.",
        "legend": "{{state}} ({{proxy_address}})",
        "agg": "sum by (proxy_address, state) ({expr})",
        "filter": "",
    },
    "xmonitor_tcp_connections_send_queue_bytes": {
        "title": "Send-Q",
        "unit": "bytes",
        "desc": "Bytes waiting in the Send-Q of a TCP connection to the proxy server.",
        "legend": "{{state}} {{local}} ({{proxy_address}})",
        "agg": "max by (proxy_address) ({expr})",
        "filter": "",
    },
    "xmonitor_tcp_connections_finwait1_age_seconds": {
        "title": "FIN-WAIT-1 age",
        "unit": "s",
        "desc": "Seconds a connection to the proxy server has been stuck in FIN_WAIT1.",
        "legend": "{{local}} ({{proxy_address}})",
        "agg": "max by (proxy_address) ({expr})",
        "filter": "",
    },
}


def metric_meta(metric: str) -> dict[str, str] | None:
    """Presentation metadata for a metric, or None when it is unknown
    (callers warn and skip unknown metrics)."""
    return METRICS.get(metric)
