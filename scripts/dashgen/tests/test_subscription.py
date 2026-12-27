"""Tests for dashgen.subscription: subscription resolution and link parsing."""

from __future__ import annotations

import base64
import json
import unittest
from http.server import BaseHTTPRequestHandler

from dashgen.subscription import (
    Proxy,
    SubscriptionError,
    load_proxies,
    parse_link,
    resolve_links,
)

from tests.util import QuietHandler, Server

VLESS = "vless://9d0f1e2c-3b4a-4c5d-8e6f-7a8b9c0d1e2f@nl.example.com:443#NL server"
TROJAN = "trojan://secret@de.example.com:8443?security=tls#DE"
SS = "ss://YWVzLTEyOC1nY206dGVzdA@jp.example.com:8388#JP"
VMESS = "vmess://" + base64.b64encode(
    json.dumps({"v": "2", "ps": "US", "add": "us.example.com", "port": "443"}).encode()
).decode()
LINKS = "\n".join([VLESS, TROJAN, SS, VMESS])


def b64(text: str) -> str:
    return base64.b64encode(text.encode()).decode()


class SubscriptionHandler(QuietHandler):
    body = b""

    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.end_headers()
        self.wfile.write(type(self).body)


class TestResolveLinks(unittest.TestCase):
    def test_base64(self):
        self.assertEqual(resolve_links(b64(LINKS)), LINKS.splitlines())

    def test_base64_urlsafe_alphabet(self):
        self.assertEqual(resolve_links(base64.urlsafe_b64encode(LINKS.encode()).decode().rstrip("=")), LINKS.splitlines())

    def test_base64_ignores_embedded_whitespace(self):
        self.assertEqual(resolve_links("  " + b64(LINKS) + " \n "), LINKS.splitlines())

    def test_base64_std_unpadded(self):
        # VLESS alone ends with '==' in std base64; stripping it exercises pad repair
        self.assertEqual(resolve_links(b64(VLESS).rstrip("=")), [VLESS])

    def test_base64_line_wrapped(self):
        blob = b64(LINKS)
        wrapped = "\n".join(blob[i : i + 16] for i in range(0, len(blob), 16))
        self.assertEqual(resolve_links(wrapped), LINKS.splitlines())

    def test_http_url_with_surrounding_whitespace(self):
        with Server(SubscriptionHandler) as server:
            SubscriptionHandler.body = LINKS.encode()
            self.assertEqual(resolve_links(f"  {server.url}\n"), LINKS.splitlines())

    def test_crlf_and_blank_lines_are_dropped(self):
        self.assertEqual(resolve_links(b64("\r\n" + VLESS + "\r\n\r\n")), [VLESS])

    def test_invalid_base64(self):
        with self.assertRaises(SubscriptionError):
            resolve_links("not-base64!!!")

    def test_empty_source(self):
        with self.assertRaises(SubscriptionError):
            resolve_links("")

    def test_http_plain_list(self):
        with Server(SubscriptionHandler) as server:
            SubscriptionHandler.body = LINKS.encode()
            self.assertEqual(resolve_links(server.url), LINKS.splitlines())

    def test_http_base64_wrapped_body(self):
        with Server(SubscriptionHandler) as server:
            SubscriptionHandler.body = b64(LINKS).encode()
            self.assertEqual(resolve_links(server.url), LINKS.splitlines())

    def test_http_unreachable(self):
        with Server(SubscriptionHandler) as server:
            url = server.url
        # server is shut down here → connection refused
        with self.assertRaises(SubscriptionError):
            resolve_links(url)


class TestParseLink(unittest.TestCase):
    def test_vless(self):
        proxy = parse_link(VLESS)
        self.assertEqual(proxy.address, "nl.example.com:443")
        self.assertEqual(proxy.protocol, "vless")
        self.assertEqual(proxy.name, "NL server")
        self.assertEqual(proxy.display, "NL server (vless://nl.example.com:443)")

    def test_trojan_with_query(self):
        proxy = parse_link(TROJAN)
        self.assertEqual(proxy.address, "de.example.com:8443")
        self.assertEqual(proxy.protocol, "trojan")
        self.assertEqual(proxy.name, "DE")

    def test_ss_base64_userinfo(self):
        proxy = parse_link(SS)
        self.assertEqual(proxy.address, "jp.example.com:8388")
        self.assertEqual(proxy.protocol, "ss")
        self.assertEqual(proxy.name, "JP")

    def test_vmess_base64_json(self):
        proxy = parse_link(VMESS)
        self.assertEqual(proxy.address, "us.example.com:443")
        self.assertEqual(proxy.protocol, "vmess")
        self.assertEqual(proxy.name, "US")

    def test_vmess_fragment_wins_over_ps(self):
        proxy = parse_link(VMESS + "#Overridden")
        self.assertEqual(proxy.name, "Overridden")

    def test_name_falls_back_to_address(self):
        proxy = parse_link("vless://uuid@nl.example.com:443")
        self.assertEqual(proxy.name, "nl.example.com:443")
        self.assertEqual(proxy.display, "vless://nl.example.com:443")

    def test_ipv6_literal(self):
        proxy = parse_link("vless://uuid@[2001:db8::1]:443")
        self.assertEqual(proxy.address, "2001:db8::1:443")

    def test_unsupported_protocol(self):
        with self.assertRaises(SubscriptionError):
            parse_link("ftp://user@host:21")

    def test_missing_port(self):
        with self.assertRaises(SubscriptionError):
            parse_link("vless://uuid@host.example.com")

    def test_not_a_link(self):
        with self.assertRaises(SubscriptionError):
            parse_link("plain text")

    def test_empty(self):
        with self.assertRaises(SubscriptionError):
            parse_link("")


class TestLoadProxies(unittest.TestCase):
    def test_parses_every_link(self):
        proxies = load_proxies(b64(LINKS))
        self.assertEqual([p.address for p in proxies], [
            "nl.example.com:443",
            "de.example.com:8443",
            "jp.example.com:8388",
            "us.example.com:443",
        ])
        self.assertTrue(all(isinstance(p, Proxy) for p in proxies))

    def test_bad_links_are_skipped_with_warning(self):
        warnings = []
        proxies = load_proxies(b64(VLESS + "\nnot a link\n" + TROJAN), warnings=warnings)
        self.assertEqual(len(proxies), 2)
        self.assertEqual(len(warnings), 1)
        self.assertIn("link #2", warnings[0])
        self.assertIn("skipped", warnings[0])

    def test_unresolvable_source_raises(self):
        with self.assertRaises(SubscriptionError):
            load_proxies("nonsense")


if __name__ == "__main__":
    unittest.main()
