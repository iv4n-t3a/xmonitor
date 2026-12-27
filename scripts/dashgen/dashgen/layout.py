"""Layout configuration: which rows the dashboard is built from.

A layout is a YAML mapping with an optional `title` / `uid` and a `rows`
section. Rows are rendered top to bottom; each is either:

- common    — one row for all proxies, whose series are distinguished by
              labels, or
- per_proxy — one row per proxy link from the subscription.

When no layout path is given, the baked-in DEFAULT_LAYOUT is used.

Example:

    title: XMonitor
    rows:
      overview:
        type: common
        name: Overview
        counters:
          - metric: xmonitor_healthcheck_check_status{result="ok"}
            title: Up proxies
          - metric: xmonitor_healthcheck_check_status{result="ok"}
            title: Down proxies
            op: 0
        timelines: [xmonitor_healthcheck_latency_ms, xmonitor_mtu]
      proxy:
        type: per_proxy
        name: Proxy
        collapsed: true
        statuses: [xmonitor_healthcheck_check_status{result="ok"}]
        timelines:
          - xmonitor_tcp_connections_send_queue_bytes
"""

from __future__ import annotations

from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import yaml

# Canonical row types; 'overview'/'proxy' are accepted as aliases of the
# pre-rewrite layout format.
ROW_TYPES = ("common", "per_proxy")
_TYPE_ALIASES = {"overview": "common", "proxy": "per_proxy"}


class LayoutError(Exception):
    """Raised when the layout is missing or malformed."""


@dataclass
class Counter:
    """A counter panel: how many (proxies | series) report `op` for a metric.

    `metric` may carry an inline label selector, e.g. `metric{result="ok"}`.
    `title` overrides the metric's catalog title; `op` is the value the
    series are compared to (default "1"); `thresholds` replaces the panel's
    default single-green threshold (a list of `{color, value?}` Grafana
    steps; a step without `value` is the base color)."""

    metric: str
    title: str | None = None
    op: str = "1"
    thresholds: list[dict[str, Any]] | None = None


@dataclass
class Row:
    """One named row of the dashboard."""

    name: str
    type: str  # "common" | "per_proxy"
    counters: list[Counter] = field(default_factory=list)
    statuses: list[str] = field(default_factory=list)
    timelines: list[str] = field(default_factory=list)
    collapsed: bool = False


@dataclass
class Layout:
    title: str = "XMonitor"
    uid: str | None = None
    rows: list[Row] = field(default_factory=list)


# Baked-in fallback when the script is not given a layout path.
DEFAULT_LAYOUT: dict[str, Any] = {
    "title": "XMonitor",
    "rows": [
        {
            "name": "Overview",
            "type": "common",
            "counters": [
                {
                    "metric": 'xmonitor_healthcheck_check_status{result="ok"}',
                    "title": "Up proxies",
                },
                {
                    "metric": 'xmonitor_healthcheck_check_status{result="ok"}',
                    "title": "Down proxies",
                    "op": "0",
                    "thresholds": [
                        {"color": "green"},
                        {"color": "red", "value": 1},
                    ],
                },
            ],
            "timelines": [
                'xmonitor_healthcheck_check_status{result="ok"}',
                "xmonitor_healthcheck_latency_ms",
                "xmonitor_mtu",
            ],
        },
        {
            "name": "Proxy",
            "type": "per_proxy",
            "collapsed": True,
            "statuses": ['xmonitor_healthcheck_check_status{result="ok"}'],
            "timelines": [
                "xmonitor_healthcheck_check_status",
                "xmonitor_healthcheck_latency_ms",
                "xmonitor_mtu",
                "xmonitor_tcp_connections_finwait1_age_seconds",
                "xmonitor_tcp_connections_send_queue_bytes",
            ],
        },
    ],
}


def load_layout(path: str | Path | None = None) -> Layout:
    """Loads a layout from `path`, or the baked-in default when it is None."""
    if path is None:
        return parse_layout(DEFAULT_LAYOUT)

    p = Path(path)
    if not p.exists():
        raise LayoutError(f"layout not found: {p}")
    try:
        with p.open(encoding="utf-8") as f:
            data = yaml.safe_load(f)
    except yaml.YAMLError as e:
        raise LayoutError(f"invalid YAML in {p}: {e}") from e

    if data is None:
        raise LayoutError(f"layout is empty: {p}")
    if not isinstance(data, dict):
        raise LayoutError(f"layout root must be a mapping: {p}")
    return parse_layout(data, source=str(p))


def parse_layout(data: dict[str, Any], source: str = "<default>") -> Layout:
    """Validates a layout mapping. Raises LayoutError on any problem."""
    title = data.get("title", "XMonitor")
    if not isinstance(title, str):
        raise LayoutError(f"{source}: 'title' must be a string")

    uid = data.get("uid")
    if uid is not None and not isinstance(uid, str):
        raise LayoutError(f"{source}: 'uid' must be a string")

    rows_raw = data.get("rows")
    if rows_raw is None:
        raise LayoutError(f"{source}: layout must define 'rows'")

    rows = _parse_rows(rows_raw, source)
    if not rows:
        raise LayoutError(f"{source}: layout defines no rows")
    return Layout(title=title, uid=uid, rows=rows)


def _parse_rows(rows_raw: Any, source: str) -> list[Row]:
    """Accepts `rows` as a list of mappings, or a mapping keyed by row id
    (the key becomes the row's name when the row sets none)."""
    if isinstance(rows_raw, list):
        items: list[tuple[str | None, Any]] = [(None, r) for r in rows_raw]
    elif isinstance(rows_raw, dict):
        items = [(str(key), r) for key, r in rows_raw.items()]
    else:
        raise LayoutError(f"{source}: 'rows' must be a list or a mapping")

    rows = []
    for key, raw in items:
        if raw is None:
            raw = {}
        if not isinstance(raw, dict):
            label = repr(key) if key else "<entry>"
            raise LayoutError(f"{source}: row {label} must be a mapping")
        rows.append(_parse_row(raw, fallback_name=key, source=source))
    return rows


def _parse_row(raw: dict[str, Any], *, fallback_name: str | None, source: str) -> Row:
    name = raw.get("name", fallback_name)
    if not name:
        raise LayoutError(f"{source}: row is missing 'name'")
    name = str(name)

    row_type = str(raw.get("type", "common")).lower().replace("-", "_")
    row_type = _TYPE_ALIASES.get(row_type, row_type)
    if row_type not in ROW_TYPES:
        raise LayoutError(
            f"{source}: row {name!r} has unknown type {raw.get('type')!r} "
            f"(expected {' or '.join(ROW_TYPES)})"
        )

    collapsed = raw.get("collapsed", False)
    if not isinstance(collapsed, bool):
        raise LayoutError(f"{source}: row {name!r}: 'collapsed' must be a boolean")

    return Row(
        name=name,
        type=row_type,
        counters=_parse_counters(raw.get("counters"), name, source),
        statuses=_metric_list(raw.get("statuses"), name, source),
        timelines=_metric_list(raw.get("timelines"), name, source),
        collapsed=collapsed,
    )


def _parse_counters(value: Any, row_name: str, source: str) -> list[Counter]:
    """Counter entries: a metric name, or a mapping with `metric`, optional
    `title`, optional `op` (the value the series are compared to) and
    optional `thresholds` (a list of `{color, value?}` Grafana steps)."""
    if value is None:
        return []
    if isinstance(value, (str, dict)):
        value = [value]
    if not isinstance(value, list):
        raise LayoutError(
            f"{source}: row {row_name!r}: 'counters' must be a list of metrics or mappings"
        )

    counters = []
    for entry in value:
        if isinstance(entry, str):
            if not entry:
                raise LayoutError(f"{source}: row {row_name!r}: empty counter metric")
            counters.append(Counter(metric=entry.strip()))
            continue
        if not isinstance(entry, dict):
            raise LayoutError(
                f"{source}: row {row_name!r}: counter must be a metric name or a mapping"
            )

        metric = entry.get("metric")
        if not isinstance(metric, str) or not metric.strip():
            raise LayoutError(f"{source}: row {row_name!r}: counter mapping is missing 'metric'")

        title = entry.get("title")
        if title is not None and not isinstance(title, str):
            raise LayoutError(f"{source}: row {row_name!r}: counter 'title' must be a string")

        op = str(entry.get("op", "1")).strip()
        if not op:
            raise LayoutError(f"{source}: row {row_name!r}: counter 'op' must not be empty")

        counters.append(
            Counter(
                metric=metric.strip(),
                title=title,
                op=op,
                thresholds=_parse_thresholds(entry.get("thresholds"), row_name, source),
            )
        )
    return counters


def _parse_thresholds(value: Any, row_name: str, source: str) -> list[dict[str, Any]] | None:
    """Counter `thresholds`: a non-empty list of `{color, value?}` mappings
    (a step without `value` is the base color)."""
    if value is None:
        return None
    if not isinstance(value, list) or not value:
        raise LayoutError(
            f"{source}: row {row_name!r}: counter 'thresholds' must be a non-empty list"
        )

    steps = []
    for step in value:
        if not isinstance(step, dict):
            raise LayoutError(f"{source}: row {row_name!r}: threshold must be a mapping")
        color = step.get("color")
        if not isinstance(color, str) or not color.strip():
            raise LayoutError(f"{source}: row {row_name!r}: threshold is missing 'color'")
        bound = step.get("value")
        if bound is not None and not isinstance(bound, (int, float)):
            raise LayoutError(f"{source}: row {row_name!r}: threshold 'value' must be a number")
        steps.append({"color": color.strip(), "value": bound})
    return steps


def _metric_list(value: Any, row_name: str, source: str) -> list[str]:
    """A metric field is a list of names (each may carry an inline label
    selector); a single name is accepted too."""
    if value is None:
        return []
    if isinstance(value, str):
        value = [value]
    if not isinstance(value, list) or not all(isinstance(m, str) and m for m in value):
        raise LayoutError(
            f"{source}: row {row_name!r}: metric lists must be lists of metric names"
        )
    return [m.strip() for m in value]
