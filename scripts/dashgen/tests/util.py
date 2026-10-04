"""Shared helpers for the dashgen test modules."""

from __future__ import annotations

import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Server:
    """Serves `handler_class` on a random localhost port for the test's duration.

    with Server(MyHandler) as server:
        url = server.url
    """

    def __init__(self, handler_class: type[BaseHTTPRequestHandler]):
        self._httpd = ThreadingHTTPServer(("127.0.0.1", 0), handler_class)
        self._thread = threading.Thread(target=self._httpd.serve_forever, daemon=True)

    @property
    def url(self) -> str:
        host, port = self._httpd.server_address[:2]
        return f"http://{host}:{port}"

    def __enter__(self) -> "Server":
        self._thread.start()
        return self

    def __exit__(self, exc_type, exc, tb) -> None:
        self._httpd.shutdown()
        self._httpd.server_close()
        self._thread.join()


class QuietHandler(BaseHTTPRequestHandler):
    """Request handler that does not spam stderr with access logs."""

    def log_message(self, *args):  # noqa: D401
        pass
