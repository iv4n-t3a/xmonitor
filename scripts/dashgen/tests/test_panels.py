"""Tests for dashgen.panels: PromQL expressions, panel JSON, grid placement."""

from __future__ import annotations

import unittest

from dashgen.layout import Counter
from dashgen.metrics import METRICS
from dashgen.panels import (
    DS_UID,
    build_panels,
    counter_expr,
    count_status_mappings,
    place_panels,
    row_panel,
    stat_panel,
    status_expr,
    timeline_expr,
    timeseries_panel,
    value_status_mappings,
)

ADDRESS = "nl.example.com:443"
META = METRICS["xmonitor_healthcheck_check_status"]
CHECK = "xmonitor_healthcheck_check_status"
CHECK_OK = 'xmonitor_healthcheck_check_status{result="ok"}'


class TestExpressions(unittest.TestCase):
    def test_counter_common_counts_proxies_reporting_one(self):
        self.assertEqual(
            counter_expr(CHECK),
            f"count(min by (proxy_address) ({CHECK}) == 1) or on() vector(0)",
        )

    def test_counter_per_proxy_filters_and_falls_back(self):
        self.assertEqual(
            counter_expr(CHECK, ADDRESS),
            f'count(({CHECK}{{proxy_address="nl.example.com:443"}}'
            " or on() vector(0)) == 1) or on() vector(0)",
        )

    def test_counter_with_custom_op(self):
        self.assertEqual(
            counter_expr(CHECK, op="0"),
            f"count(min by (proxy_address) ({CHECK}) == 0) or on() vector(0)",
        )

    def test_counter_common_with_inline_selector(self):
        self.assertEqual(
            counter_expr(CHECK_OK),
            f'count(min by (proxy_address) ({CHECK}{{result="ok"}}) == 1)'
            " or on() vector(0)",
        )

    def test_counter_per_proxy_merges_inline_selector_and_address(self):
        self.assertEqual(
            counter_expr(CHECK_OK, ADDRESS),
            f'count(({CHECK}{{result="ok",proxy_address="nl.example.com:443"}}'
            " or on() vector(0)) == 1) or on() vector(0)",
        )

    def test_status_common_counts_failing_proxies(self):
        self.assertEqual(
            status_expr(CHECK),
            f"count(min by (proxy_address) ({CHECK}) == 0) or on() vector(0)",
        )

    def test_status_common_with_inline_selector(self):
        self.assertEqual(
            status_expr(CHECK_OK),
            f'count(min by (proxy_address) ({CHECK}{{result="ok"}}) == 0)'
            " or on() vector(0)",
        )

    def test_status_per_proxy_min_over_series(self):
        self.assertEqual(
            status_expr(CHECK, ADDRESS),
            f'min({CHECK}{{proxy_address="nl.example.com:443"}}'
            " or on() vector(0))",
        )

    def test_status_per_proxy_merges_inline_selector_and_address(self):
        self.assertEqual(
            status_expr(CHECK_OK, ADDRESS),
            f'min({CHECK}{{result="ok",proxy_address="nl.example.com:443"}}'
            " or on() vector(0))",
        )

    def test_timeline_common_uses_catalog_agg(self):
        self.assertEqual(
            timeline_expr("xmonitor_healthcheck_latency_ms", METRICS["xmonitor_healthcheck_latency_ms"]),
            "avg by (proxy_address) (xmonitor_healthcheck_latency_ms) >= 0",
        )

    def test_timeline_per_proxy_filters_and_falls_back(self):
        self.assertEqual(
            timeline_expr(CHECK, META, ADDRESS),
            f'({CHECK}{{proxy_address="nl.example.com:443"}}'
            " or on() vector(0))",
        )

    def test_timeline_per_proxy_with_inline_selector(self):
        self.assertEqual(
            timeline_expr(CHECK_OK, META, ADDRESS),
            f'({CHECK}{{result="ok",proxy_address="nl.example.com:443"}}'
            " or on() vector(0))",
        )


class TestPanelJson(unittest.TestCase):
    def test_stat_panel_shape(self):
        panel = stat_panel("Title", "expr", "legend", description="d", unit="short")
        self.assertEqual(panel["type"], "stat")
        self.assertEqual(panel["title"], "Title")
        self.assertEqual(panel["description"], "d")
        self.assertEqual(panel["fieldConfig"]["defaults"]["unit"], "short")
        target = panel["targets"][0]
        self.assertEqual(target["expr"], "expr")
        self.assertTrue(target["instant"])
        self.assertEqual(target["legendFormat"], "legend")
        self.assertEqual(target["datasource"]["uid"], DS_UID)

    def test_timeseries_panel_shape(self):
        panel = timeseries_panel("Title", "expr", "legend")
        self.assertEqual(panel["type"], "timeseries")
        self.assertFalse(panel["targets"][0]["instant"])

    def test_timeseries_panel_bars_style(self):
        panel = timeseries_panel("Title", "expr", "legend", draw_style="bars")
        custom = panel["fieldConfig"]["defaults"]["custom"]
        self.assertEqual(custom["drawStyle"], "bars")
        self.assertEqual(custom["fillOpacity"], 100)

    def test_timeseries_panel_default_line_style(self):
        custom = timeseries_panel("Title", "expr", "l")["fieldConfig"]["defaults"]["custom"]
        self.assertEqual(custom["drawStyle"], "line")
        self.assertEqual(custom["fillOpacity"], 20)

    def test_row_panel_shape(self):
        panel = row_panel("Row", y=7, collapsed=True)
        self.assertEqual(panel["type"], "row")
        self.assertEqual(panel["title"], "Row")
        self.assertEqual(panel["gridPos"], {"h": 1, "w": 24, "x": 0, "y": 7})
        self.assertTrue(panel["collapsed"])
        self.assertIsNone(panel["id"])

    def test_status_mappings(self):
        self.assertEqual(len(value_status_mappings()), 2)
        self.assertEqual(len(count_status_mappings()), 2)


class TestBuildPanels(unittest.TestCase):
    def test_panels_follow_kind_order(self):
        panels = build_panels(
            [Counter("xmonitor_tcp_connections")],
            [CHECK_OK],
            ["xmonitor_mtu"],
        )
        self.assertEqual([p["type"] for p in panels], ["stat", "stat", "timeseries"])
        self.assertEqual(
            [p["title"] for p in panels], ["TCP connections", "Check status", "MTU"]
        )

    def test_counter_title_and_op(self):
        panels = build_panels(
            [Counter(CHECK_OK, title="Down proxies", op="0")],
            [],
            [],
        )
        panel = panels[0]
        self.assertEqual(panel["title"], "Down proxies")
        self.assertIn("== 0)", panel["targets"][0]["expr"])
        self.assertIn('{result="ok"}', panel["targets"][0]["expr"])

    def test_counter_custom_thresholds(self):
        panels = build_panels(
            [Counter(CHECK_OK, thresholds=[
                {"color": "green", "value": None},
                {"color": "red", "value": 1},
            ])],
            [],
            [],
        )
        steps = panels[0]["fieldConfig"]["defaults"]["thresholds"]["steps"]
        self.assertEqual(steps, [
            {"color": "green", "value": None},
            {"color": "red", "value": 1},
        ])

    def test_counter_default_thresholds_are_green(self):
        panels = build_panels([Counter(CHECK_OK)], [], [])
        steps = panels[0]["fieldConfig"]["defaults"]["thresholds"]["steps"]
        self.assertEqual(steps, [{"color": "green", "value": None}])

    def test_check_status_timeline_is_bars_with_result_legend(self):
        panels = build_panels([], [], [CHECK])
        panel = panels[0]
        self.assertEqual(panel["title"], "Check result")
        self.assertEqual(panel["fieldConfig"]["defaults"]["custom"]["drawStyle"], "bars")
        self.assertEqual(
            panel["targets"][0]["legendFormat"],
            "{{result}} ({{proxy_address}})",
        )

    def test_status_panel_with_selector_reports_no_unknown_metric(self):
        warnings = []
        panels = build_panels([], [CHECK_OK], [], warnings=warnings)
        self.assertEqual(len(panels), 1)
        self.assertEqual(warnings, [])
        self.assertIn('{result="ok"}', panels[0]["targets"][0]["expr"])

    def test_unknown_metrics_are_skipped_and_reported(self):
        warnings = []
        panels = build_panels(
            [Counter("xmonitor_tcp_connections"), Counter("xmonitor_nonexistent")],
            [],
            [],
            warnings=warnings,
            context="row 'TCP'",
        )
        self.assertEqual(len(panels), 1)
        self.assertEqual(len(warnings), 1)
        self.assertIn("row 'TCP': unknown metric 'xmonitor_nonexistent'", warnings[0])

    def test_per_proxy_counter_expr_embeds_address(self):
        panels = build_panels([Counter("xmonitor_tcp_connections")], [], [], proxy=ADDRESS)
        self.assertIn('proxy_address="nl.example.com:443"', panels[0]["targets"][0]["expr"])

    def test_common_and_per_proxy_exprs_differ(self):
        common = build_panels([], [CHECK_OK], [])[0]
        per_proxy = build_panels([], [CHECK_OK], [], proxy=ADDRESS)[0]
        self.assertNotEqual(
            common["targets"][0]["expr"], per_proxy["targets"][0]["expr"]
        )


class TestPlacePanels(unittest.TestCase):
    def test_all_panels_on_one_line_with_uniform_height(self):
        panels = [
            stat_panel("s", "1", "l"),
            timeseries_panel("t1", "1", "l"),
            timeseries_panel("t2", "1", "l"),
        ]
        end = place_panels(panels, 0)
        self.assertEqual([p["gridPos"]["y"] for p in panels], [0, 0, 0])
        self.assertEqual({p["gridPos"]["h"] for p in panels}, {6})
        self.assertEqual(end, 6)

    def test_timeseries_is_three_times_wider_than_stat(self):
        # an exact-fill group keeps the 1:3 ratio (1 stat + 1 ts → 6 + 18)
        panels = [stat_panel("s", "1", "l"), timeseries_panel("t", "1", "l")]
        place_panels(panels, 0)
        self.assertEqual(panels[1]["gridPos"]["w"], panels[0]["gridPos"]["w"] * 3)

    def test_trailing_space_is_distributed_from_the_first_panel(self):
        # 1 stat + 2 timeseries → unit 3 (21 used, 3 spare): +1 to each panel
        panels = [
            stat_panel("s", "1", "l"),
            timeseries_panel("t1", "1", "l"),
            timeseries_panel("t2", "1", "l"),
        ]
        end = place_panels(panels, 0)
        self.assertEqual([p["gridPos"]["w"] for p in panels], [4, 10, 10])
        self.assertEqual([p["gridPos"]["x"] for p in panels], [0, 4, 14])
        self.assertEqual(end, 6)

    def test_distribution_cycles_when_space_exceeds_panel_count(self):
        # 2 stats + 1 timeseries → unit 4 (20 used, 4 spare, 3 panels):
        # +2 to the first panel, +1 to the rest
        panels = [
            stat_panel("s1", "1", "l"),
            stat_panel("s2", "1", "l"),
            timeseries_panel("t", "1", "l"),
        ]
        place_panels(panels, 0)
        self.assertEqual([p["gridPos"]["w"] for p in panels], [6, 5, 13])
        self.assertEqual(sum(p["gridPos"]["w"] for p in panels), 24)

    def test_small_group_fills_the_row(self):
        # 4 width units (1 stat + 1 timeseries) → unit 6: 6 + 18 = 24, no gap
        panels = [stat_panel("s", "1", "l"), timeseries_panel("t", "1", "l")]
        end = place_panels(panels, 0)
        self.assertEqual(panels[0]["gridPos"], {"h": 6, "w": 6, "x": 0, "y": 0})
        self.assertEqual(panels[1]["gridPos"], {"h": 6, "w": 18, "x": 6, "y": 0})
        self.assertEqual(end, 6)

    def test_group_shrinks_to_fit(self):
        # 8 width units (2 stats + 2 timeseries) → unit 3: 3+3+9+9 = 24
        panels = (
            [stat_panel(f"s{i}", "1", "l") for i in range(2)]
            + [timeseries_panel(f"t{i}", "1", "l") for i in range(2)]
        )
        end = place_panels(panels, 0)
        self.assertEqual([p["gridPos"]["w"] for p in panels], [3, 3, 9, 9])
        self.assertEqual([p["gridPos"]["x"] for p in panels], [0, 3, 6, 15])
        self.assertEqual({p["gridPos"]["y"] for p in panels}, {0})
        self.assertEqual(end, 6)

    def test_group_wraps_when_minimum_unit_overflows(self):
        # 27 width units (9 stats + 6 timeseries) → unit 1: the first line
        # holds 9 stats + 5 timeseries (exactly 24), the last timeseries
        # wraps and fills its own line
        panels = (
            [stat_panel(f"s{i}", "1", "l") for i in range(9)]
            + [timeseries_panel(f"t{i}", "1", "l") for i in range(6)]
        )
        end = place_panels(panels, 0)
        self.assertEqual([p["gridPos"]["w"] for p in panels[:14]], [1] * 9 + [3] * 5)
        self.assertEqual(panels[-1]["gridPos"], {"h": 6, "w": 24, "x": 0, "y": 6})
        self.assertEqual(end, 12)

    def test_empty_panels(self):
        self.assertEqual(place_panels([], 42), 42)


if __name__ == "__main__":
    unittest.main()
