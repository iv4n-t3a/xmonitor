"""Minimal Grafana HTTP API client — only what dashgen needs:
POST /api/dashboards/db with a service-account token."""

from __future__ import annotations

import json
import urllib.error
import urllib.request
from typing import Any


class GrafanaError(Exception):
    """Raised when the Grafana API rejects the upload or is unreachable."""


class GrafanaClient:
    def __init__(self, url: str, token: str, *, timeout: int = 30):
        self.url = url.rstrip("/")
        self.token = token
        self._timeout = timeout

    def upload(
        self,
        dashboard: dict[str, Any],
        *,
        overwrite: bool = True,
        folder_uid: str = "",
        message: str = "Uploaded by xmonitor dashboard generator",
    ) -> dict[str, Any]:
        """POSTs the dashboard to /api/dashboards/db. Returns the API response."""
        endpoint = f"{self.url}/api/dashboards/db"
        payload = {
            "dashboard": dashboard,
            "overwrite": overwrite,
            "folderUid": folder_uid,
            "message": message,
        }
        req = urllib.request.Request(
            endpoint,
            data=json.dumps(payload).encode("utf-8"),
            method="POST",
            headers={
                "Authorization": f"Bearer {self.token}",
                "Content-Type": "application/json",
                "Accept": "application/json",
            },
        )
        try:
            with urllib.request.urlopen(req, timeout=self._timeout) as resp:
                body = resp.read().decode("utf-8")
                return json.loads(body) if body else {}
        except urllib.error.HTTPError as e:
            err_body = e.read().decode("utf-8", errors="replace") if e.fp else ""
            raise GrafanaError(f"Grafana API {e.code} {e.reason}: {err_body}") from e
        except urllib.error.URLError as e:
            raise GrafanaError(f"failed to reach Grafana at {endpoint}: {e.reason}") from e
