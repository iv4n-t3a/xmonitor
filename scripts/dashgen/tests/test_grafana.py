"""Tests for dashgen.grafana: the minimal Grafana API client."""

from __future__ import annotations

import json
import unittest

from dashgen.grafana import GrafanaClient, GrafanaError

from tests.util import QuietHandler, Server


class GrafanaHandler(QuietHandler):
    captured = []  # (path, headers, body) of every POST
    status = 200
    response = b'{"status": "success", "uid": "abc123", "slug": "xmonitor", "url": "/d/abc123/xmonitor"}'

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0))
        body = self.rfile.read(length)
        type(self).captured.append((self.path, dict(self.headers), body))
        self.send_response(type(self).status)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(type(self).response)

    @classmethod
    def reset(cls):
        cls.captured = []
        cls.status = 200
        cls.response = b'{"status": "success", "uid": "abc123", "slug": "xmonitor", "url": "/d/abc123/xmonitor"}'


DASHBOARD = {"title": "XMonitor", "uid": "xmonitor-test"}


class TestUpload(unittest.TestCase):
    def setUp(self):
        GrafanaHandler.reset()

    def test_upload_posts_dashboard_and_returns_response(self):
        with Server(GrafanaHandler) as server:
            result = GrafanaClient(server.url, "secret").upload(DASHBOARD)

        self.assertEqual(result["status"], "success")
        self.assertEqual(result["uid"], "abc123")

        path, headers, body = GrafanaHandler.captured[0]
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
        payload = json.loads(GrafanaHandler.captured[0][2])
        self.assertFalse(payload["overwrite"])
        self.assertEqual(payload["folderUid"], "folder1")
        self.assertEqual(payload["message"], "custom")

    def test_trailing_slash_in_url(self):
        with Server(GrafanaHandler) as server:
            GrafanaClient(server.url + "/", "t").upload(DASHBOARD)
        self.assertEqual(GrafanaHandler.captured[0][0], "/api/dashboards/db")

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


if __name__ == "__main__":
    unittest.main()
