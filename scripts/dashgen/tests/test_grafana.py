"""Tests for dashgen.grafana: the minimal Grafana API client."""

from __future__ import annotations

import json
import unittest

from dashgen.grafana import GrafanaClient, GrafanaError

from tests.util import QuietHandler, Server


class GrafanaHandler(QuietHandler):
    captured = []  # (method, path, headers, body) of every request
    status = 200
    response = b'{"status": "success", "uid": "abc123", "slug": "xmonitor", "url": "/d/abc123/xmonitor"}'
    datasources = b'[{"uid": "ds-123", "name": "prometheus", "type": "prometheus"}]'

    def _record(self, method, headers, body=b""):
        type(self).captured.append((method, self.path, dict(headers), body))

    def do_GET(self):
        self._record("GET", self.headers)
        self.send_response(type(self).status)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(type(self).datasources)

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(length)
        self._record("POST", self.headers, body)
        self.send_response(type(self).status)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(type(self).response)

    @classmethod
    def reset(cls):
        cls.captured = []
        cls.status = 200
        cls.response = b'{"status": "success", "uid": "abc123", "slug": "xmonitor", "url": "/d/abc123/xmonitor"}'
        cls.datasources = b'[{"uid": "ds-123", "name": "prometheus", "type": "prometheus"}]'


DASHBOARD = {"title": "XMonitor", "uid": "xmonitor-test"}


class TestUpload(unittest.TestCase):
    def setUp(self):
        GrafanaHandler.reset()

    def test_upload_posts_dashboard_and_returns_response(self):
        with Server(GrafanaHandler) as server:
            result = GrafanaClient(server.url, "secret").upload(DASHBOARD)

        self.assertEqual(result["status"], "success")
        self.assertEqual(result["uid"], "abc123")

        method, path, headers, body = GrafanaHandler.captured[0]
        self.assertEqual(method, "POST")
        self.assertEqual(path, "/api/dashboards/db")
        self.assertEqual(headers["Authorization"], "Bearer secret")
        self.assertEqual(headers["Content-Type"], "application/json")
        payload = json.loads(body)
        self.assertEqual(payload["dashboard"], DASHBOARD)
        self.assertTrue(payload["overwrite"])
        self.assertEqual(payload["folderUid"], "")

    def test_upload_options(self):
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url, "t").upload(
                DASHBOARD, overwrite=False, folder_uid="folder1", message="custom"
            )
        payload = json.loads(GrafanaHandler.captured[0][3])
        self.assertFalse(payload["overwrite"])
        self.assertEqual(payload["folderUid"], "folder1")
        self.assertEqual(payload["message"], "custom")

    def test_trailing_slash_in_url(self):
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url + "/", "t").upload(DASHBOARD)
        self.assertEqual(GrafanaHandler.captured[0][1], "/api/dashboards/db")

    def test_http_error_is_wrapped(self):
        GrafanaHandler.status = 400
        GrafanaHandler.response = b'{"message": "bad dashboard"}'
        with Server(GrafanaHandler) as server:
            with self.assertRaises(GrafanaError) as ctx:
                GrafanaClient(server.url, "t").upload(DASHBOARD)
        self.assertIn("400", str(ctx.exception))
        self.assertIn("bad dashboard", str(ctx.exception))

    def test_unreachable_grafana(self):
        with Server(GrafanaHandler) as server:
            url = server.url
        # server shut down → connection refused
        with self.assertRaises(GrafanaError):
            GrafanaClient(url, "t").upload(DASHBOARD)


DASHBOARD_WITH_INPUTS = {
    "title": "XMonitor",
    "uid": "xmonitor-test",
    "__inputs": [
        {
            "name": "DS_PROMETHEUS",
            "label": "Prometheus",
            "type": "datasource",
            "pluginId": "prometheus",
            "pluginName": "Prometheus",
        }
    ],
    "__requires": [
        {"type": "grafana", "id": "grafana", "name": "Grafana", "version": "9.0.0"}
    ],
    "panels": [
        {
            "type": "timeseries",
            "targets": [
                {"datasource": {"type": "prometheus", "uid": "${DS_PROMETHEUS}"}}
            ],
        }
    ],
}


class TestUploadDatasourceResolution(unittest.TestCase):
    def setUp(self):
        GrafanaHandler.reset()

    def test_upload_without_inputs_skips_lookup(self):
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url, "t").upload(DASHBOARD)

        self.assertEqual(len(GrafanaHandler.captured), 1)
        self.assertEqual(GrafanaHandler.captured[0][0], "POST")

    def test_upload_resolves_placeholder_and_strips_inputs(self):
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url, "t").upload(DASHBOARD_WITH_INPUTS)

        method, path, headers, _ = GrafanaHandler.captured[0]
        self.assertEqual((method, path), ("GET", "/api/datasources"))
        self.assertEqual(headers["Authorization"], "Bearer t")

        post_method, post_path, _, post_body = GrafanaHandler.captured[1]
        self.assertEqual((post_method, post_path), ("POST", "/api/dashboards/db"))
        posted = json.loads(post_body)["dashboard"]
        self.assertNotIn("__inputs", posted)
        self.assertNotIn("__requires", posted)
        self.assertEqual(
            posted["panels"][0]["targets"][0]["datasource"]["uid"], "ds-123"
        )

    def test_datasource_lookup_is_case_insensitive(self):
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url, "t").upload(
                DASHBOARD_WITH_INPUTS, datasource_name="PROMETHEUS"
            )

        posted = json.loads(GrafanaHandler.captured[1][3])["dashboard"]
        self.assertEqual(
            posted["panels"][0]["targets"][0]["datasource"]["uid"], "ds-123"
        )

    def test_missing_datasource_raises_without_posting(self):
        GrafanaHandler.datasources = b'[{"uid": "other", "name": "loki", "type": "loki"}]'
        with Server(GrafanaHandler) as server:
            with self.assertRaises(GrafanaError) as ctx:
                GrafanaClient(server.url, "t").upload(DASHBOARD_WITH_INPUTS)

        self.assertIn("not found", str(ctx.exception))
        self.assertNotIn("POST", [m for m, *_ in GrafanaHandler.captured])

    def test_original_dashboard_is_not_mutated(self):
        original = json.loads(json.dumps(DASHBOARD_WITH_INPUTS))
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url, "t").upload(DASHBOARD_WITH_INPUTS)

        self.assertEqual(DASHBOARD_WITH_INPUTS, original)
        self.assertIn("__inputs", DASHBOARD_WITH_INPUTS)

    def test_datasource_uid_wins_over_name(self):
        GrafanaHandler.datasources = (
            b'[{"uid": "ds-aaa", "name": "prometheus", "type": "prometheus"},'
            b' {"uid": "ds-bbb", "name": "prometheus", "type": "prometheus"}]'
        )
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url, "t").upload(
                DASHBOARD_WITH_INPUTS, datasource_uid="ds-bbb"
            )

        posted = json.loads(GrafanaHandler.captured[1][3])["dashboard"]
        self.assertEqual(
            posted["panels"][0]["targets"][0]["datasource"]["uid"], "ds-bbb"
        )

    def test_ambiguous_name_raises(self):
        GrafanaHandler.datasources = (
            b'[{"uid": "ds-aaa", "name": "prometheus", "type": "prometheus"},'
            b' {"uid": "ds-bbb", "name": "prometheus", "type": "prometheus"}]'
        )
        with Server(GrafanaHandler) as server:
            with self.assertRaises(GrafanaError) as ctx:
                GrafanaClient(server.url, "t").upload(DASHBOARD_WITH_INPUTS)

        self.assertIn("multiple datasources match", str(ctx.exception))
        self.assertIn("ds-aaa", str(ctx.exception))
        self.assertIn("ds-bbb", str(ctx.exception))
        self.assertNotIn("POST", [m for m, *_ in GrafanaHandler.captured])

    def test_unknown_datasource_uid_raises_without_posting(self):
        with Server(GrafanaHandler) as server:
            with self.assertRaises(GrafanaError) as ctx:
                GrafanaClient(server.url, "t").upload(
                    DASHBOARD_WITH_INPUTS, datasource_uid="nope"
                )

        self.assertIn("not found", str(ctx.exception))
        self.assertNotIn("POST", [m for m, *_ in GrafanaHandler.captured])


if __name__ == "__main__":
    unittest.main()
