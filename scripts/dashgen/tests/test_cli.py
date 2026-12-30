"""End-to-end tests for the dashgen CLI: flag/env precedence and output modes."""

from __future__ import annotations

import base64
import contextlib
import io
import json
import os
import tempfile
import unittest
from pathlib import Path
from unittest import mock

from dashgen.cli import main

from tests.util import QuietHandler, Server

LINKS = (
    "vless://uuid@nl.example.com:443#NL\n"
    "trojan://pw@de.example.com:8443#DE\n"
)
SUBSCRIPTION = base64.b64encode(LINKS.encode()).decode()


def run(argv, env):
    """Runs main(argv) with `env` merged over the process environment."""
    stdout, stderr = io.StringIO(), io.StringIO()
    with mock.patch.dict(os.environ, env, clear=False):
        with contextlib.redirect_stdout(stdout), contextlib.redirect_stderr(stderr):
            code = main(argv)
    return code, stdout.getvalue(), stderr.getvalue()


class GrafanaHandler(QuietHandler):
    captured = []
    datasources = b'[{"uid": "ds-123", "name": "prometheus", "type": "prometheus"}]'

    def do_GET(self):
        type(self).captured.append((self.path, dict(self.headers), b""))
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(type(self).datasources)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(length)
        type(self).captured.append((self.path, dict(self.headers), body))
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(b'{"status": "success", "uid": "abc123", "url": "/d/abc123/xmonitor"}')


class TestSubscriptionSource(unittest.TestCase):
    def test_env_subscription(self):
        code, out, err = run([], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 0)
        dashboard = json.loads(out)
        self.assertEqual(dashboard["title"], "XMonitor")
        # per-proxy rows for both links are generated, collapsed by default
        rows = [p for p in dashboard["panels"] if p["type"] == "row"]
        self.assertIn("Proxy — NL (vless://nl.example.com:443)", [r["title"] for r in rows])
        self.assertIn("Proxy — DE (trojan://de.example.com:8443)", [r["title"] for r in rows])
        self.assertTrue(all(r["collapsed"] for r in rows if r["title"].startswith("Proxy")))

    def test_default_layout_header(self):
        code, out, _ = run([], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 0)
        dashboard = json.loads(out)
        header_titles = [
            p["title"] for p in dashboard["panels"] if p["gridPos"]["y"] == 1
        ]
        self.assertEqual(
            header_titles,
            ["Up proxies", "Down proxies", "Check result", "Health latency", "MTU"],
        )

    def test_down_proxies_counter_turns_red(self):
        code, out, _ = run([], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 0)
        dashboard = json.loads(out)
        down = next(
            p for p in dashboard["panels"]
            if p["gridPos"]["y"] == 1 and p["title"] == "Down proxies"
        )
        self.assertEqual(
            down["fieldConfig"]["defaults"]["thresholds"]["steps"],
            [{"color": "green", "value": None}, {"color": "red", "value": 1}],
        )

    def test_flag_wins_over_env(self):
        flag = base64.b64encode(b"vless://uuid@fi.example.com:443#FI\n").decode()
        code, out, _ = run(
            ["--subscription-url", flag],
            {"SUBSCRIPTION_URL": SUBSCRIPTION},
        )
        self.assertEqual(code, 0)
        self.assertIn("fi.example.com:443", out)
        self.assertNotIn("nl.example.com:443", out)

    def test_missing_subscription(self):
        code, out, err = run([], {"SUBSCRIPTION_URL": ""})
        self.assertEqual(code, 1)
        self.assertEqual(out, "")
        self.assertIn("SUBSCRIPTION_URL", err)

    def test_invalid_subscription(self):
        code, _, err = run([], {"SUBSCRIPTION_URL": "not-base64!!!"})
        self.assertEqual(code, 1)
        self.assertIn("base64", err)


class TestOutput(unittest.TestCase):
    def test_stdout_is_plain_text_dashboard(self):
        code, out, _ = run([], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 0)
        dashboard = json.loads(out)  # no api wrapper: raw dashboard model
        self.assertIn("panels", dashboard)
        self.assertNotIn("overwrite", dashboard)

    def test_file_output(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = Path(tmp) / "dashboard.json"
            code, out, err = run(
                ["-o", str(path)], {"SUBSCRIPTION_URL": SUBSCRIPTION}
            )
            self.assertEqual(code, 0)
            self.assertEqual(out, "")
            self.assertIn(str(path), err)
            self.assertEqual(json.loads(path.read_text())["title"], "XMonitor")

    def test_title_and_uid_overrides(self):
        code, out, _ = run(
            ["--title", "Custom", "--uid", "fixed-uid"],
            {"SUBSCRIPTION_URL": SUBSCRIPTION},
        )
        self.assertEqual(code, 0)
        dashboard = json.loads(out)
        self.assertEqual(dashboard["title"], "Custom")
        self.assertEqual(dashboard["uid"], "fixed-uid")

    def test_layout_file_overrides_builtin(self):
        with tempfile.TemporaryDirectory() as tmp:
            layout = Path(tmp) / "layout.yaml"
            layout.write_text(
                "title: From layout\nrows:\n  only:\n    type: common\n"
                "    timelines: [xmonitor_mtu]\n",
                encoding="utf-8",
            )
            code, out, _ = run(["--layout", str(layout)], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 0)
        dashboard = json.loads(out)
        self.assertEqual(dashboard["title"], "From layout")
        titles = [p["title"] for p in dashboard["panels"]]
        self.assertEqual(titles, ["only", "MTU"])

    def test_missing_layout_file(self):
        code, _, err = run(["--layout", "/nonexistent.yaml"], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 1)
        self.assertIn("layout not found", err)

    def test_unknown_metric_warns_but_succeeds(self):
        with tempfile.TemporaryDirectory() as tmp:
            layout = Path(tmp) / "layout.yaml"
            layout.write_text(
                "rows:\n  only:\n    type: common\n    counters: [xmonitor_ghost]\n",
                encoding="utf-8",
            )
            code, _, err = run(["--layout", str(layout)], {"SUBSCRIPTION_URL": SUBSCRIPTION})
        self.assertEqual(code, 0)
        self.assertIn("xmonitor_ghost", err)

    def test_skipped_bad_link_warns(self):
        source = base64.b64encode((LINKS + "junk line\n").encode()).decode()
        code, out, err = run([], {"SUBSCRIPTION_URL": source})
        self.assertEqual(code, 0)
        self.assertIn("link #3", err)
        self.assertIn("nl.example.com:443", out)  # good links still used


class TestUpload(unittest.TestCase):
    def setUp(self):
        GrafanaHandler.captured = []
        GrafanaHandler.datasources = b'[{"uid": "ds-123", "name": "prometheus", "type": "prometheus"}]'

    def test_upload_uses_env_credentials(self):
        with Server(GrafanaHandler) as server:
            code, out, err = run(
                ["--upload"],
                {
                    "SUBSCRIPTION_URL": SUBSCRIPTION,
                    "GRAFANA_URL": server.url,
                    "GRAFANA_TOKEN": "token-from-env",
                },
            )
        self.assertEqual(code, 0)
        self.assertEqual(out, "")
        self.assertIn("uploaded", err)
        # datasource lookup first, then the dashboard POST — both authenticated
        self.assertEqual(
            [(p, h["Authorization"]) for p, h, _ in GrafanaHandler.captured],
            [
                ("/api/datasources", "Bearer token-from-env"),
                ("/api/dashboards/db", "Bearer token-from-env"),
            ],
        )

    def test_upload_flags_win_over_env(self):
        with Server(GrafanaHandler) as server:
            code, _, _ = run(
                ["--upload", "--grafana-url", server.url, "--grafana-token", "flag-token"],
                {
                    "SUBSCRIPTION_URL": SUBSCRIPTION,
                    "GRAFANA_URL": "http://wrong.example.com",
                    "GRAFANA_TOKEN": "env-token",
                },
            )
        self.assertEqual(code, 0)
        for _, headers, _ in GrafanaHandler.captured:
            self.assertEqual(headers["Authorization"], "Bearer flag-token")
        self.assertEqual(
            [p for p, _, _ in GrafanaHandler.captured],
            ["/api/datasources", "/api/dashboards/db"],
        )

    def test_upload_without_credentials_fails(self):
        code, _, err = run(
            ["--upload"],
            {"SUBSCRIPTION_URL": SUBSCRIPTION, "GRAFANA_URL": "", "GRAFANA_TOKEN": ""},
        )
        self.assertEqual(code, 1)
        self.assertIn("GRAFANA_URL", err)

    def test_upload_datasource_uid_flag(self):
        GrafanaHandler.datasources = (
            b'[{"uid": "ds-aaa", "name": "prometheus", "type": "prometheus"},'
            b' {"uid": "ds-bbb", "name": "prometheus", "type": "prometheus"}]'
        )
        with Server(GrafanaHandler) as server:
            code, _, err = run(
                ["--upload", "--datasource-uid", "ds-bbb"],
                {
                    "SUBSCRIPTION_URL": SUBSCRIPTION,
                    "GRAFANA_URL": server.url,
                    "GRAFANA_TOKEN": "t",
                },
            )

        self.assertEqual(code, 0)
        self.assertIn("uploaded", err)
        posted = json.loads(GrafanaHandler.captured[1][2])["dashboard"]
        ds_uids = {
            t["datasource"]["uid"]
            for p in posted["panels"]
            for t in p.get("targets", [])
        }
        self.assertEqual(ds_uids, {"ds-bbb"})

    def test_upload_unreachable_grafana(self):
        with Server(GrafanaHandler) as server:
            url = server.url
        code, _, err = run(
            ["--upload"],
            {"SUBSCRIPTION_URL": SUBSCRIPTION, "GRAFANA_URL": url, "GRAFANA_TOKEN": "t"},
        )
        self.assertEqual(code, 1)
        self.assertIn("Grafana", err)


if __name__ == "__main__":
    unittest.main()
