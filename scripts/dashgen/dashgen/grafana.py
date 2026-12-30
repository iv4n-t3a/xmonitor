"""Minimal Grafana HTTP API client — only what dashgen needs:
POST /api/dashboards/db with a service-account token, plus a datasource
lookup used to resolve the ${DS_PROMETHEUS} placeholder before upload
(Grafana's save API stores __inputs unresolved)."""

from __future__ import annotations

import json
import urllib.error
import urllib.request
from typing import Any

from .panels import DS_UID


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
        datasource_name: str = "Prometheus",
        datasource_uid: str | None = None,
    ) -> dict[str, Any]:
        """POSTs the dashboard to /api/dashboards/db. Returns the API response.

        When the dashboard carries __inputs, the ${DS_PROMETHEUS} placeholder
        is resolved to a real datasource uid — from `datasource_uid` when
        given, else by case-insensitive name lookup — and __inputs/__requires
        are stripped, because Grafana's save API stores them unresolved.
        """
        if dashboard.get("__inputs"):
            dashboard = _with_resolved_datasource(
                dashboard,
                self._resolve_datasource_uid(datasource_name, uid=datasource_uid),
            )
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

    def _resolve_datasource_uid(self, name: str, uid: str | None = None) -> str:
        """Resolve the datasource to a uid. `uid` wins when given; otherwise
        the datasource whose name matches case-insensitively is used.
        Raises GrafanaError on missing or ambiguous matches."""
        datasources = self._list_datasources()

        if uid:
            for ds in datasources:
                if ds.get("uid") == uid:
                    return uid
            raise GrafanaError(
                f"datasource uid '{uid}' not found in Grafana "
                f"(available: {_describe_datasources(datasources)})"
            )

        matches = [
            ds
            for ds in datasources
            if str(ds.get("name", "")).lower() == name.lower()
        ]
        if len(matches) == 1:
            return str(matches[0]["uid"])
        if len(matches) > 1:
            raise GrafanaError(
                f"multiple datasources match '{name}': "
                f"{_describe_datasources(matches)} — pass --datasource-uid to pick one"
            )
        raise GrafanaError(
            f"datasource '{name}' not found in Grafana "
            f"(available: {_describe_datasources(datasources)})"
        )

    def _list_datasources(self) -> list[dict[str, Any]]:
        endpoint = f"{self.url}/api/datasources"
        req = urllib.request.Request(
            endpoint,
            headers={
                "Authorization": f"Bearer {self.token}",
                "Accept": "application/json",
            },
        )
        try:
            with urllib.request.urlopen(req, timeout=self._timeout) as resp:
                return json.loads(resp.read().decode("utf-8") or "[]")
        except urllib.error.HTTPError as e:
            err_body = e.read().decode("utf-8", errors="replace") if e.fp else ""
            raise GrafanaError(
                f"datasource lookup failed: Grafana API {e.code} {e.reason}: {err_body}"
            ) from e
        except urllib.error.URLError as e:
            raise GrafanaError(
                f"failed to reach Grafana at {endpoint}: {e.reason}"
            ) from e


def _describe_datasources(datasources: list[dict[str, Any]]) -> str:
    return ", ".join(
        f"{ds.get('uid')} ({ds.get('name', '?')})" for ds in datasources
    ) or "(none)"


def _with_resolved_datasource(obj: Any, ds_uid: str) -> Any:
    """Copy of the dashboard with __inputs/__requires stripped and the
    ${DS_PROMETHEUS} placeholder replaced by the real datasource uid."""
    if isinstance(obj, dict):
        return {
            k: _with_resolved_datasource(v, ds_uid)
            for k, v in obj.items()
            if k not in ("__inputs", "__requires")
        }
    if isinstance(obj, list):
        return [_with_resolved_datasource(v, ds_uid) for v in obj]
    return ds_uid if obj == DS_UID else obj
