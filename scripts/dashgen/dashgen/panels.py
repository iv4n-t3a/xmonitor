"""Low-level Grafana JSON: Prometheus targets, panel dicts, and the PromQL
expressions each panel kind needs, for both common and per-proxy rows."""

from __future__ import annotations

from typing import Any

from .layout import Counter
from .metrics import metric_meta

# Datasource placeholder: rewritten by Grafana's Import dialog via __inputs.
DS_UID = "${DS_PROMETHEUS}"


def prom_target(
    expr: str,
    *,
    legend: str,
    ref_id: str = "A",
    instant: bool = False,
) -> dict[str, Any]:
    """Complete Prometheus target that auto-runs after import."""
    return {
        "datasource": {"type": "prometheus", "uid": DS_UID},
        "editorMode": "code",
        "exemplar": False,
        "expr": expr,
        "format": "time_series",
        "instant": instant,
        "legendFormat": legend,
        "range": not instant,
        "refId": ref_id,
        "hide": False,
    }


def stat_panel(
    title: str,
    expr: str,
    legend: str,
    *,
    description: str = "",
    unit: str = "none",
    mappings: list[dict[str, Any]] | None = None,
    thresholds: list[dict[str, Any]] | None = None,
) -> dict[str, Any]:
    """Generic stat panel showing the last value of an instant query."""
    return {
        "datasource": {"type": "prometheus", "uid": DS_UID},
        "description": description,
        "fieldConfig": {
            "defaults": {
                "color": {"mode": "thresholds"},
                "mappings": mappings or [],
                "thresholds": {
                    "mode": "absolute",
                    "steps": thresholds or [
                        {"color": "green", "value": None},
                    ],
                },
                "unit": unit,
            },
            "overrides": [],
        },
        "id": None,
        "options": {
            "colorMode": "background",
            "graphMode": "none",
            "justifyMode": "auto",
            "orientation": "auto",
            "reduceOptions": {"calcs": ["lastNotNull"], "fields": "", "values": False},
            "textMode": "auto",
        },
        "pluginVersion": "10.0.0",
        "targets": [prom_target(expr, legend=legend, instant=True)],
        "title": title,
        "type": "stat",
    }


def timeseries_panel(
    title: str,
    expr: str,
    legend: str,
    *,
    description: str = "",
    unit: str = "none",
    draw_style: str = "line",
) -> dict[str, Any]:
    """Generic timeseries panel for range queries."""
    return {
        "datasource": {"type": "prometheus", "uid": DS_UID},
        "description": description,
        "fieldConfig": {
            "defaults": {
                "color": {"mode": "palette-classic"},
                "custom": {
                    "axisBorderShow": False,
                    "axisCenteredZero": False,
                    "axisColorMode": "text",
                    "axisLabel": "",
                    "axisPlacement": "auto",
                    "barAlignment": 0,
                    "drawStyle": draw_style,
                    "fillOpacity": 100 if draw_style == "bars" else 20,
                    "gradientMode": "opacity",
                    "hideFrom": {"legend": False, "tooltip": False, "viz": False},
                    "insertNulls": False,
                    "lineInterpolation": "smooth",
                    "lineWidth": 2,
                    "pointSize": 5,
                    "scaleDistribution": {"type": "linear"},
                    "showPoints": "never",
                    "spanNulls": False,
                    "stacking": {"group": "A", "mode": "none"},
                    "thresholdsStyle": {"mode": "off"},
                },
                "mappings": [],
                "thresholds": {
                    "mode": "absolute",
                    "steps": [
                        {"color": "green", "value": None},
                    ],
                },
                "unit": unit,
                "min": 0,
            },
            "overrides": [],
        },
        "id": None,
        "options": {
            "legend": {
                "calcs": ["lastNotNull", "mean", "max"],
                "displayMode": "list",
                "placement": "bottom",
                "showLegend": True,
            },
            "tooltip": {"mode": "single", "sort": "none"},
        },
        "pluginVersion": "10.0.0",
        "targets": [prom_target(expr, legend=legend, instant=False)],
        "title": title,
        "type": "timeseries",
    }


def row_panel(title: str, *, y: int, collapsed: bool = False) -> dict[str, Any]:
    return {
        "collapsed": collapsed,
        "gridPos": {"h": 1, "w": 24, "x": 0, "y": y},
        "id": None,  # filled by the builder
        "panels": [],
        "title": title,
        "type": "row",
    }


# ---------------------------------------------------------------------------
# PromQL expressions
# ---------------------------------------------------------------------------
# `proxy` is the proxy_address label value a per-proxy row filters on; None
# means the panel shows all proxies at once.

def split_selector(metric: str) -> tuple[str, str]:
    """Splits a metric entry into its bare name and an optional inline
    selector: 'metric{result="ok"}' -> ('metric', 'result="ok"')."""
    if "{" not in metric:
        return metric, ""
    name, _, selector = metric.partition("{")
    return name, selector.rstrip("}").strip()


def _with_proxy_selector(name: str, selector: str, proxy: str) -> str:
    """One selector block matching both the inline labels and proxy_address."""
    address = f'proxy_address="{proxy}"'
    if selector:
        return f"{name}{{{selector},{address}}}"
    return f"{name}{{{address}}}"


def counter_expr(metric: str, proxy: str | None = None, op: str = "1") -> str:
    """Counter: how many (proxies | series) report `op` for the metric."""
    name, selector = split_selector(metric)
    selector_block = f"{{{selector}}}" if selector else ""
    if proxy is not None:
        series = _with_proxy_selector(name, selector, proxy)
        return (
            f"count(({series} or on() vector(0)) == {op})"
            " or on() vector(0)"
        )
    return f"count(min by (proxy_address) ({name}{selector_block}) == {op}) or on() vector(0)"


def status_expr(metric: str, proxy: str | None = None) -> str:
    """Status: OK/FAIL from the metric's 1/0 values.

    Per-proxy every selected series of the proxy must be 1; common counts
    how many proxies fail (0 failing = OK). `metric` may carry an inline
    label selector, which is merged with the proxy_address filter."""
    name, selector = split_selector(metric)
    selector_block = f"{{{selector}}}" if selector else ""
    if proxy is not None:
        series = _with_proxy_selector(name, selector, proxy)
        return f"min({series} or on() vector(0))"
    return f"count(min by (proxy_address) ({name}{selector_block}) == 0) or on() vector(0)"


def timeline_expr(metric: str, meta: dict[str, str], proxy: str | None = None) -> str:
    """Timeline: per-proxy filters by proxy_address, common aggregates the
    series per proxy so one line per proxy remains."""
    name, selector = split_selector(metric)
    if proxy is not None:
        expr = f"({_with_proxy_selector(name, selector, proxy)} or on() vector(0))"
    else:
        expr = meta["agg"].format(expr=metric)
    return expr + meta["filter"]


# ---------------------------------------------------------------------------
# Value mappings and thresholds
# ---------------------------------------------------------------------------

# Value mapping for a failing-count status: 0 = OK, anything above = FAIL.
def count_status_mappings() -> list[dict[str, Any]]:
    return [
        {"options": {"0": {"color": "green", "index": 0, "text": "OK"}}, "type": "value"},
        {
            "options": {
                "from": "1",
                "to": "1000000",
                "result": {"color": "red", "index": 1, "text": "FAIL"},
            },
            "type": "range",
        },
    ]


# Value mapping for a 1/0 status value: 1 = OK, 0 = FAIL.
def value_status_mappings() -> list[dict[str, Any]]:
    return [
        {"options": {"0": {"color": "red", "index": 1, "text": "FAIL"}}, "type": "value"},
        {"options": {"1": {"color": "green", "index": 0, "text": "OK"}}, "type": "value"},
    ]


# ---------------------------------------------------------------------------
# Row panel assembly
# ---------------------------------------------------------------------------

def build_panels(
    counters: list[Counter],
    statuses: list[str],
    timelines: list[str],
    *,
    proxy: str | None = None,
    warnings: list[str] | None = None,
    context: str = "",
) -> list[dict[str, Any]]:
    """Builds one row's panels, in order: counters, statuses, timelines.

    `proxy` is the proxy_address a per-proxy row filters on (None for a
    common row). Unknown metrics are skipped and reported through `warnings`.
    """
    panels: list[dict[str, Any]] = []

    for counter in counters:
        name, _ = split_selector(counter.metric)
        meta = metric_meta(name)
        if meta is None:
            _warn_unknown(warnings, context, counter.metric)
            continue
        panels.append(
            stat_panel(
                counter.title or meta["title"],
                counter_expr(counter.metric, proxy, counter.op),
                "count",
                description=meta["desc"],
                unit="short",
                thresholds=counter.thresholds,
            )
        )

    for metric in statuses:
        name, _ = split_selector(metric)
        meta = metric_meta(name)
        if meta is None:
            _warn_unknown(warnings, context, metric)
            continue
        panels.append(_status_panel(metric, meta, proxy))

    for metric in timelines:
        name, _ = split_selector(metric)
        meta = metric_meta(name)
        if meta is None:
            _warn_unknown(warnings, context, metric)
            continue
        panels.append(_timeline_panel(metric, meta, proxy))

    return panels


def _warn_unknown(warnings: list[str] | None, context: str, metric: str) -> None:
    if warnings is not None:
        prefix = f"{context}: " if context else ""
        warnings.append(f"{prefix}unknown metric '{metric}' — skipped")


def _status_panel(metric: str, meta: dict[str, str], proxy: str | None) -> dict[str, Any]:
    if proxy is not None:
        # All series of the proxy must be 1 for the status to be OK.
        return stat_panel(
            meta["title"],
            status_expr(metric, proxy),
            "status",
            description=meta["desc"],
            mappings=value_status_mappings(),
            thresholds=[
                {"color": "red", "value": None},
                {"color": "green", "value": 1},
            ],
        )
    # Overview: how many proxies fail the metric; 0 failing = OK.
    return stat_panel(
        meta["title"],
        status_expr(metric, proxy),
        "failing",
        description=meta["desc"],
        mappings=count_status_mappings(),
        thresholds=[
            {"color": "green", "value": None},
            {"color": "red", "value": 1},
        ],
    )


def _timeline_panel(metric: str, meta: dict[str, str], proxy: str | None) -> dict[str, Any]:
    return timeseries_panel(
        meta.get("timeline_title", meta["title"]),
        timeline_expr(metric, meta, proxy),
        meta["legend"] or meta["title"],
        description=meta["desc"],
        unit=meta["unit"],
        draw_style=meta.get("style", "line"),
    )


# Grid layout for one row group: a stat takes one width unit and a
# timeseries three (the counter is three times smaller than the
# timeseries), and every panel of the group shares the same height.
GRID_COLUMNS = 24
PANEL_HEIGHT = 6
STAT_WIDTH_UNITS = 1
TIMESERIES_WIDTH_UNITS = 3


def place_panels(panels: list[dict[str, Any]], y: int) -> int:
    """Assigns grid positions for one row group.

    Every panel of the group shares the same height. A timeseries is three
    width units wide and a stat one; the unit is the largest one that still
    fits the whole group on a single 24-column line, so the group shrinks
    when it is too wide. Only when even the minimum unit overflows do
    panels wrap onto a further line.

    Any trailing space of a line is distributed among its panels: +1 width
    to each panel from the first one, cycling until the line fills the
    grid. Returns the first free grid row."""
    stats = [p for p in panels if p["type"] == "stat"]
    lines = [p for p in panels if p["type"] == "timeseries"]
    if not stats and not lines:
        return y

    unit = max(1, GRID_COLUMNS // (len(stats) + TIMESERIES_WIDTH_UNITS * len(lines)))
    widths = [unit] * len(stats) + [unit * TIMESERIES_WIDTH_UNITS] * len(lines)

    # Split the group into grid lines (only overflows when the group is
    # wider than the grid even at the minimum unit).
    rows: list[list[tuple[dict[str, Any], int]]] = []
    current: list[tuple[dict[str, Any], int]] = []
    used = 0
    for panel, width in zip(stats + lines, widths):
        if used + width > GRID_COLUMNS and current:
            rows.append(current)
            current, used = [], 0
        current.append((panel, width))
        used += width
    if current:
        rows.append(current)

    # Place each line, filling its trailing space from the first panel on.
    for row in rows:
        spare = GRID_COLUMNS - sum(width for _, width in row)
        x = 0
        for i, (panel, width) in enumerate(row):
            width += spare // len(row) + (1 if i < spare % len(row) else 0)
            panel["gridPos"] = {"h": PANEL_HEIGHT, "w": width, "x": x, "y": y}
            x += width
        y += PANEL_HEIGHT

    return y
