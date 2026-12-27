"""Tests for dashgen.layout: layout loading, validation, defaults."""

from __future__ import annotations

import tempfile
import unittest
from pathlib import Path

from dashgen.layout import (
    Counter,
    Layout,
    LayoutError,
    Row,
    load_layout,
    parse_layout,
)

VALID_LAYOUT = {
    "title": "Test",
    "uid": "xmonitor-test",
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
            "collapsed": True,
            "counters": ["xmonitor_tcp_connections"],
        },
    ],
}


class TestDefaultLayout(unittest.TestCase):
    def test_load_layout_without_path_returns_builtin(self):
        layout = load_layout()
        self.assertIsInstance(layout, Layout)
        self.assertEqual(layout.title, "XMonitor")
        self.assertGreater(len(layout.rows), 0)
        self.assertIn(layout.rows[0].type, ("common", "per_proxy"))

    def test_default_layout_has_both_row_types(self):
        layout = load_layout()
        self.assertEqual({row.type for row in layout.rows}, {"common", "per_proxy"})


class TestParseLayout(unittest.TestCase):
    def test_list_rows(self):
        layout = parse_layout(VALID_LAYOUT)
        self.assertEqual(layout.title, "Test")
        self.assertEqual(layout.uid, "xmonitor-test")
        self.assertEqual([row.name for row in layout.rows], ["Status", "TCP"])
        self.assertEqual(layout.rows[0].type, "common")
        self.assertEqual(layout.rows[1].type, "per_proxy")
        self.assertTrue(layout.rows[1].collapsed)
        self.assertEqual(
            layout.rows[0].statuses, ['xmonitor_healthcheck_check_status{result="ok"}']
        )
        self.assertEqual(
            layout.rows[1].counters, [Counter(metric="xmonitor_tcp_connections")]
        )

    def test_dict_rows_use_key_as_name(self):
        layout = parse_layout({
            "rows": {"gre": {"type": "common", "timelines": ["xmonitor_mtu"]}},
        })
        self.assertEqual([row.name for row in layout.rows], ["gre"])

    def test_row_type_aliases(self):
        layout = parse_layout({
            "rows": [
                {"name": "a", "type": "overview"},
                {"name": "b", "type": "proxy"},
            ],
        })
        self.assertEqual([row.type for row in layout.rows], ["common", "per_proxy"])

    def test_type_defaults_to_common(self):
        layout = parse_layout({"rows": [{"name": "a"}]})
        self.assertEqual(layout.rows[0].type, "common")

    def test_single_metric_string_is_accepted(self):
        layout = parse_layout({"rows": [{"name": "a", "timelines": "xmonitor_mtu"}]})
        self.assertEqual(layout.rows[0].timelines, ["xmonitor_mtu"])

    def test_missing_rows(self):
        with self.assertRaises(LayoutError):
            parse_layout({"title": "Test"})

    def test_empty_rows(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": []})

    def test_unknown_row_type(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": [{"name": "a", "type": "diagonal"}]})

    def test_row_missing_name(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": [{"type": "common"}]})

    def test_non_mapping_row(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": ["not a mapping"]})

    def test_bad_metric_list(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": [{"name": "a", "counters": [42]}]})


class TestParseCounters(unittest.TestCase):
    def test_metric_name_is_a_counter_with_defaults(self):
        layout = parse_layout({"rows": [{"name": "a", "counters": "xmonitor_mtu"}]})
        self.assertEqual(
            layout.rows[0].counters,
            [Counter(metric="xmonitor_mtu", title=None, op="1")],
        )

    def test_mapping_with_title_and_op(self):
        layout = parse_layout({
            "rows": [{
                "name": "a",
                "counters": [
                    {
                        "metric": 'xmonitor_healthcheck_check_status{result="ok"}',
                        "title": "Down proxies",
                        "op": 0,
                    },
                ],
            }],
        })
        counter = layout.rows[0].counters[0]
        self.assertEqual(counter.metric, 'xmonitor_healthcheck_check_status{result="ok"}')
        self.assertEqual(counter.title, "Down proxies")
        self.assertEqual(counter.op, "0")  # numeric op is stringified

    def test_mapping_missing_metric(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": [{"name": "a", "counters": [{"title": "x"}]}]})

    def test_mapping_bad_title(self):
        with self.assertRaises(LayoutError):
            parse_layout({
                "rows": [{"name": "a", "counters": [{"metric": "m", "title": 42}]}],
            })

    def test_thresholds(self):
        layout = parse_layout({
            "rows": [{
                "name": "a",
                "counters": [{
                    "metric": "m",
                    "thresholds": [{"color": "green"}, {"color": "red", "value": 1}],
                }],
            }],
        })
        self.assertEqual(layout.rows[0].counters[0].thresholds, [
            {"color": "green", "value": None},
            {"color": "red", "value": 1},
        ])

    def test_threshold_missing_color(self):
        with self.assertRaises(LayoutError):
            parse_layout({
                "rows": [{"name": "a", "counters": [{"metric": "m", "thresholds": [{"value": 1}]}]}],
            })

    def test_threshold_bad_value(self):
        with self.assertRaises(LayoutError):
            parse_layout({
                "rows": [{
                    "name": "a",
                    "counters": [{"metric": "m", "thresholds": [{"color": "red", "value": "x"}]}],
                }],
            })

    def test_non_mapping_entry(self):
        with self.assertRaises(LayoutError):
            parse_layout({"rows": [{"name": "a", "counters": [42]}]})


class TestLoadLayoutFile(unittest.TestCase):
    def test_loads_yaml_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "layout.yaml"
            path.write_text(
                "title: From file\nrows:\n  status:\n    type: common\n",
                encoding="utf-8",
            )
            layout = load_layout(path)
        self.assertEqual(layout.title, "From file")
        self.assertEqual(layout.rows[0].name, "status")

    def test_missing_file(self):
        with self.assertRaises(LayoutError):
            load_layout("/nonexistent/layout.yaml")

    def test_invalid_yaml(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "layout.yaml"
            path.write_text("rows: [unclosed", encoding="utf-8")
            with self.assertRaises(LayoutError):
                load_layout(path)

    def test_empty_file(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "layout.yaml"
            path.write_text("", encoding="utf-8")
            with self.assertRaises(LayoutError):
                load_layout(path)

    def test_non_mapping_root(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "layout.yaml"
            path.write_text("- just\n- a\n- list\n", encoding="utf-8")
            with self.assertRaises(LayoutError):
                load_layout(path)


class TestRow(unittest.TestCase):
    def test_row_defaults(self):
        row = Row(name="x", type="common")
        self.assertEqual(row.counters, [])
        self.assertEqual(row.statuses, [])
        self.assertEqual(row.timelines, [])
        self.assertFalse(row.collapsed)


if __name__ == "__main__":
    unittest.main()
