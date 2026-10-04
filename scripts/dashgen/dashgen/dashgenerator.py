"""Generates the Grafana dashboard JSON from a layout and the subscription's
proxies.

Common rows become one Grafana row whose panels show every proxy at once
(distinguished by labels); per-proxy rows become one Grafana row per proxy
link, with every panel filtered to that proxy's `proxy_address` label.
"""

from __future__ import annotations

import uuid
from typing import Any

from .layout import Layout
from .panels import build_panels, place_panels, row_panel
from .subscription import Proxy


class GenerateError(Exception):
    """Raised when a dashboard cannot be generated (e.g. nothing to show)."""


class DashboardGenerator:
    """Generates the dashboard model; non-fatal problems land in `warnings`."""

    def __init__(
        self,
        *,
        title: str = "XMonitor",
        uid: str | None = None,
        collapsed_rows: bool = False,
    ):
        self.title = title
        self.uid = uid
        self.collapsed_rows = collapsed_rows
        self.warnings: list[str] = []

    def generate(self, layout: Layout, proxies: list[Proxy]) -> dict[str, Any]:
        panels: list[dict[str, Any]] = []
        y = 0

        for row in layout.rows:
            if row.type == "common":
                panels.append(row_panel(row.name, y=y, collapsed=row.collapsed))
                y += 1
                row_panels = build_panels(
                    row.counters,
                    row.statuses,
                    row.timelines,
                    warnings=self.warnings,
                    context=f"row {row.name!r}",
                )
                panels.extend(row_panels)
                y = place_panels(row_panels, y)

            else:  # per_proxy
                if not proxies:
                    self.warnings.append(
                        f"row {row.name!r}: no proxies in the subscription — row skipped"
                    )
                    continue
                for proxy in proxies:
                    panels.append(
                        row_panel(
                            f"{row.name} — {proxy.display}",
                            y=y,
                            collapsed=row.collapsed or self.collapsed_rows,
                        )
                    )
                    y += 1
                    row_panels = build_panels(
                        row.counters,
                        row.statuses,
                        row.timelines,
                        proxy=proxy.address,
                        warnings=self.warnings,
                        context=f"row {row.name!r} ({proxy.display})",
                    )
                    panels.extend(row_panels)
                    y = place_panels(row_panels, y)

        if not panels:
            raise GenerateError(
                "dashboard has no panels (layout rows are empty or the "
                "subscription has no proxies)"
            )

        # Sequential IDs over the whole dashboard.
        for i, panel in enumerate(panels, start=1):
            panel["id"] = i

        return self._shell(panels)

    def _shell(self, panels: list[dict[str, Any]]) -> dict[str, Any]:
        """Classic Grafana dashboard model (schemaVersion 39) wrapping the
        panels. __inputs makes Import ask for the Prometheus datasource and
        rewrite ${DS_PROMETHEUS} so queries run immediately after import."""
        return {
            "__inputs": [
                {
                    "name": "DS_PROMETHEUS",
                    "label": "Prometheus",
                    "description": "Prometheus datasource that scrapes xmonitor",
                    "type": "datasource",
                    "pluginId": "prometheus",
                    "pluginName": "Prometheus",
                }
            ],
            "__requires": [
                {
                    "type": "grafana",
                    "id": "grafana",
                    "name": "Grafana",
                    "version": "9.0.0",
                },
                {
                    "type": "datasource",
                    "id": "prometheus",
                    "name": "Prometheus",
                    "version": "1.0.0",
                },
                {
                    "type": "panel",
                    "id": "stat",
                    "name": "Stat",
                    "version": "",
                },
                {
                    "type": "panel",
                    "id": "timeseries",
                    "name": "Time series",
                    "version": "",
                },
            ],
            "annotations": {
                "list": [
                    {
                        "builtIn": 1,
                        "datasource": {"type": "grafana", "uid": "-- Grafana --"},
                        "enable": True,
                        "hide": True,
                        "iconColor": "rgba(0, 211, 255, 1)",
                        "name": "Annotations & Alerts",
                        "type": "dashboard",
                    }
                ]
            },
            "description": "XMonitor dashboard (generated)",
            "editable": True,
            "fiscalYearStartMonth": 0,
            "graphTooltip": 1,
            "id": None,
            "links": [],
            "liveNow": False,
            "panels": panels,
            "preload": False,
            "refresh": "30s",
            "schemaVersion": 39,
            "tags": ["xmonitor", "proxy", "prometheus"],
            "templating": {"list": []},
            "time": {"from": "now-1h", "to": "now"},
            "timepicker": {
                "refresh_intervals": [
                    "5s",
                    "10s",
                    "30s",
                    "1m",
                    "5m",
                    "15m",
                    "30m",
                    "1h",
                    "2h",
                    "1d",
                ]
            },
            "timezone": "browser",
            "title": self.title,
            "uid": self.uid or f"xmonitor-{self._uid()}",
            "version": 1,
            "weekStart": "",
        }

    @staticmethod
    def _uid() -> str:
        return str(uuid.uuid4())[:8]
