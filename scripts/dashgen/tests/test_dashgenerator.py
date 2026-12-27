"""Tests for dashgen.dashgenerator: dashboard generation from layout + proxies."""

from __future__ import annotations

import unittest

from dashgen.dashgenerator import DashboardGenerator, GenerateError
from dashgen.layout import parse_layout
from dashgen.subscription import Proxy

PROXIES = [
    Proxy(link="vless://u@nl.example.com:443#NL", address="nl.example.com:443", protocol="vless", name="NL"),
    Proxy(link="vless://u@de.example.com:443#DE", address="de.example.com:443", protocol="vless", name="DE"),
]

LAYOUT = parse_layout({
    "title": "Test",
    "rows": [
        {
            "name": "Status",
            "type": "common",
            "statuses": ['xmonitor_healthcheck_check_status{result="ok"}'],
            "timelines": ["xmonitor_healthcheck_latency_ms"],
        },
        {
            "name": "TCP",
            "type": "per_proxy",
            "counters": ["xmonitor_tcp_connections"],
        },
    ],
})


def generate(**kwargs):
    # the CLI resolves the title before generating; mirror that contract here
    kwargs.setdefault("title", LAYOUT.title)
    generator = DashboardGenerator(**kwargs)
    return generator.generate(LAYOUT, PROXIES), generator


class TestStructure(unittest.TestCase):
    def test_rows_and_panel_counts(self):
        dashboard, generator = generate()
        panels = dashboard["panels"]
        # common: 1 row + 2 panels; per_proxy: 2 × (1 row + 1 panel)
        self.assertEqual(len(panels), 7)
        self.assertEqual(generator.warnings, [])

    def test_common_row_title(self):
        dashboard, _ = generate()
        self.assertEqual(dashboard["panels"][0]["title"], "Status")
        self.assertEqual(dashboard["panels"][0]["type"], "row")

    def test_per_proxy_rows_per_link(self):
        dashboard, _ = generate()
        row_titles = [p["title"] for p in dashboard["panels"] if p["type"] == "row"]
        self.assertEqual(row_titles, [
            "Status",
            "TCP — NL (vless://nl.example.com:443)",
            "TCP — DE (vless://de.example.com:443)",
        ])

    def test_per_proxy_panels_are_filtered(self):
        dashboard, _ = generate()
        exprs = [
            t["expr"]
            for p in dashboard["panels"]
            for t in p.get("targets", [])
            if p["type"] == "stat"
        ]
        self.assertTrue(any('proxy_address="nl.example.com:443"' in e for e in exprs))
        self.assertTrue(any('proxy_address="de.example.com:443"' in e for e in exprs))

    def test_common_panels_are_not_filtered(self):
        dashboard, _ = generate()
        status_exprs = [
            t["expr"]
            for p in dashboard["panels"]
            for t in p.get("targets", [])
            if p.get("title") == "Check status"
        ]
        self.assertEqual(len(status_exprs), 1)
        self.assertNotIn("proxy_address=", status_exprs[0])
        self.assertIn('{result="ok"}', status_exprs[0])

    def test_ids_are_sequential(self):
        dashboard, _ = generate()
        self.assertEqual(
            [p["id"] for p in dashboard["panels"]], list(range(1, 8))
        )

    def test_shell_fields(self):
        dashboard, _ = generate()
        self.assertEqual(dashboard["title"], "Test")
        self.assertEqual(dashboard["schemaVersion"], 39)
        self.assertEqual(dashboard["__inputs"][0]["name"], "DS_PROMETHEUS")
        self.assertRegex(dashboard["uid"], r"^xmonitor-[0-9a-f]{8}$")

    def test_grid_positions_do_not_overlap(self):
        dashboard, _ = generate()
        positions = [p["gridPos"] for p in dashboard["panels"] if p["type"] != "row"]
        # every position must be unique
        self.assertEqual(len({(g["x"], g["y"]) for g in positions}), len(positions))


class TestOptions(unittest.TestCase):
    def test_uid_override(self):
        dashboard, _ = generate(uid="my-uid")
        self.assertEqual(dashboard["uid"], "my-uid")

    def test_title_override(self):
        dashboard, _ = generate(title="Custom")
        self.assertEqual(dashboard["title"], "Custom")

    def test_collapsed_rows(self):
        dashboard, _ = generate(collapsed_rows=True)
        rows = [p for p in dashboard["panels"] if p["type"] == "row"]
        self.assertTrue(all(row["collapsed"] for row in rows[1:]))
        self.assertFalse(rows[0]["collapsed"])


class TestEdgeCases(unittest.TestCase):
    def test_unknown_metric_reported_and_skipped(self):
        layout = parse_layout({
            "rows": [{"name": "Status", "type": "common", "counters": ["xmonitor_ghost"]}],
        })
        generator = DashboardGenerator()
        dashboard = generator.generate(layout, PROXIES)
        # only the row panel remains
        self.assertEqual(len(dashboard["panels"]), 1)
        self.assertEqual(len(generator.warnings), 1)
        self.assertIn("xmonitor_ghost", generator.warnings[0])

    def test_per_proxy_row_without_proxies_is_skipped(self):
        layout = parse_layout({
            "rows": [{"name": "TCP", "type": "per_proxy", "counters": ["xmonitor_tcp_connections"]}],
        })
        generator = DashboardGenerator()
        with self.assertRaises(GenerateError):
            generator.generate(layout, [])
        self.assertIn("no proxies", generator.warnings[0])

    def test_common_rows_work_without_proxies(self):
        layout = parse_layout({
            "rows": [{"name": "Status", "type": "common", "timelines": ["xmonitor_mtu"]}],
        })
        dashboard = DashboardGenerator().generate(layout, [])
        self.assertEqual(len(dashboard["panels"]), 2)


if __name__ == "__main__":
    unittest.main()


class TestPerProxyFallback(unittest.TestCase):
    """The `or on()` fallback must be vector(0), never the raw metric:
    the raw metric would leak OTHER proxies' series into a per-proxy row
    whenever this proxy has no series (e.g. right after a restart)."""

    def test_fallback_is_vector_zero_not_raw_metric(self):
        dashboard, _ = generate()
        exprs = [
            t["expr"]
            for p in dashboard["panels"]
            for t in p.get("targets", [])
        ]
        per_proxy = [e for e in exprs if "proxy_address=" in e]
        self.assertTrue(per_proxy)
        for expr in per_proxy:
            self.assertIn("or on() vector(0)", expr, f"expr leaks other proxies: {expr}")
            self.assertNotRegex(expr, r"or on\(\) xmonitor_", f"expr leaks other proxies: {expr}")
