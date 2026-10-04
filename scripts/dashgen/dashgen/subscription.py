"""Subscription resolution: SUBSCRIPTION_URL → share links → proxy metadata.

A subscription source is either:

- a base64-encoded, newline-separated list of proxy share links (the same
  format the xmonitor exporter consumes), or
- an http(s) URL that returns the link list on GET (plain text; a
  base64-wrapped body is unwrapped transparently).

Each share link is parsed only far enough to learn the proxy's identity:
the `address` (host:port — matches the `proxy_address` label xmonitor
exports) and a display `name` (the link's `#fragment` remark).
"""

from __future__ import annotations

import base64
import json
import sys
import urllib.error
import urllib.parse
import urllib.request
from dataclasses import dataclass

FETCH_TIMEOUT = 30  # seconds, subscription endpoints can be slow


class SubscriptionError(Exception):
    """Raised when the subscription can't be resolved or a link can't be parsed."""


@dataclass
class Proxy:
    """One proxy from the subscription, enough to filter and label its metrics."""

    link: str
    address: str  # host:port — matches the `proxy_address` label
    protocol: str  # share-link scheme (vless, vmess, trojan, …)
    name: str  # link remark (#fragment); falls back to the address

    @property
    def display(self) -> str:
        """Identity for row titles: 'name (protocol://address)', or just
        the protocol://address when the link has no name."""
        endpoint = f"{self.protocol}://{self.address}"
        if self.name != self.address:
            return f"{self.name} ({endpoint})"
        return endpoint


# ---------------------------------------------------------------------------
# Resolving the subscription
# ---------------------------------------------------------------------------

def resolve_links(source: str) -> list[str]:
    """Resolves a subscription source into the raw share links it contains."""
    source = source.strip()
    if not source:
        raise SubscriptionError(
            "subscription source is empty (set SUBSCRIPTION_URL or pass --subscription-url)"
        )

    if source.lower().startswith(("http://", "https://")):
        text = _http_get(source)
        text = _unwrap_base64_body(text)
    else:
        text = _decode_base64(source)

    return [line for line in (l.strip().rstrip("\r") for l in text.splitlines()) if line]


def _decode_base64(source: str) -> str:
    """Decodes a base64 subscription; accepts std and URL-safe alphabets."""
    compact = "".join(source.split())
    padded = compact + "=" * (-len(compact) % 4)
    for altchars in (None, b"-_"):
        try:
            return base64.b64decode(padded, altchars=altchars).decode("utf-8")
        except (ValueError, UnicodeDecodeError):
            continue
    raise SubscriptionError(
        "SUBSCRIPTION_URL is neither an http(s) URL nor valid base64"
    )


def _http_get(url: str) -> str:
    try:
        with urllib.request.urlopen(url, timeout=FETCH_TIMEOUT) as resp:
            return resp.read().decode("utf-8", errors="replace")
    except urllib.error.URLError as e:
        raise SubscriptionError(f"failed to fetch subscription from {url}: {e.reason}") from e


def _unwrap_base64_body(text: str) -> str:
    """Some endpoints wrap the plain link list in base64; unwrap if so."""
    if "://" in text:
        return text
    try:
        decoded = _decode_base64(text)
    except SubscriptionError:
        return text
    return decoded if "://" in decoded else text


# ---------------------------------------------------------------------------
# Parsing share links
# ---------------------------------------------------------------------------

# URI-shaped protocols: userinfo@host:port[?params][#fragment]
_URI_PROTOCOLS = {"vless", "trojan", "ss", "socks", "hysteria", "hysteria2", "tuic"}


def parse_link(link: str) -> Proxy:
    """Extracts address + name from one share link. Raises SubscriptionError."""
    link = link.strip()
    if not link:
        raise SubscriptionError("empty link")

    scheme, sep, rest = link.partition("://")
    if not sep:
        raise SubscriptionError("not a share link")

    fragment = urllib.parse.unquote(urllib.parse.urlparse(link).fragment)
    scheme = scheme.lower()

    if scheme == "vmess":
        address, ps_name = _parse_vmess(rest)
        name = fragment or ps_name
    elif scheme in _URI_PROTOCOLS:
        address = _parse_uri_authority(rest)
        name = fragment
    else:
        raise SubscriptionError(f"unsupported protocol '{scheme}'")

    if not address:
        raise SubscriptionError("cannot extract host:port from the link")
    return Proxy(link=link, address=address, protocol=scheme, name=name or address)


def _parse_uri_authority(rest: str) -> str:
    """host:port of a userinfo@host:port URI; '' when not extractable."""
    body = rest.split("#", 1)[0].split("?", 1)[0]
    authority = body.rsplit("@", 1)[-1].split("/", 1)[0]
    if authority.startswith("["):  # IPv6 literal [::1]:443
        authority = authority.replace("[", "", 1)
        host, _, port = authority.rpartition("]")
        port = port.lstrip(":")
    else:
        host, _, port = authority.rpartition(":")
    if not host or not port.isdigit():
        return ""
    return f"{host}:{port}"


def _parse_vmess(rest: str) -> tuple[str, str]:
    """(address, name) from a vmess:// link whose payload is base64 JSON."""
    payload = rest.split("#", 1)[0].split("?", 1)[0]
    try:
        raw = base64.b64decode(payload + "=" * (-len(payload) % 4), altchars=b"-_")
        cfg = json.loads(raw)
    except (ValueError, json.JSONDecodeError):
        return "", ""

    add, port = cfg.get("add"), cfg.get("port")
    if not add or not port:
        return "", ""
    return f"{add}:{port}", str(cfg.get("ps") or "")


def load_proxies(source: str, *, warnings: list[str] | None = None) -> list[Proxy]:
    """Resolves the subscription and parses every link into a Proxy.

    Links that cannot be parsed are skipped and reported through `warnings`
    (printed to stderr when no list is given).
    """
    proxies: list[Proxy] = []
    for i, link in enumerate(resolve_links(source), start=1):
        try:
            proxies.append(parse_link(link))
        except SubscriptionError as e:
            msg = f"link #{i}: {e} — skipped"
            if warnings is not None:
                warnings.append(msg)
            else:
                print(f"Warning: {msg}", file=sys.stderr)
    return proxies
