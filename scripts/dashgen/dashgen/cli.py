"""Command-line interface: wires subscription, layout, dashgenerator and the
Grafana client together.

The subscription source is taken from --subscription-url or the
SUBSCRIPTION_URL environment variable; Grafana credentials from
--grafana-url/--grafana-token or GRAFANA_URL/GRAFANA_TOKEN.

Examples:
  dashgen                                              # built-in layout → stdout
  dashgen --subscription-url "$SUBSCRIPTION_URL" -o dashboard.json
  dashgen --layout layout.yaml --upload
"""

from __future__ import annotations

import argparse
import json
import os
import sys
from pathlib import Path
from typing import Any

from .dashgenerator import DashboardGenerator, GenerateError
from .grafana import GrafanaClient, GrafanaError
from .layout import LayoutError, load_layout
from .subscription import SubscriptionError, load_proxies


def build_arg_parser() -> argparse.ArgumentParser:
    parser = argparse.ArgumentParser(
        prog="dashgen",
        description="Generate a Grafana dashboard for xmonitor from a proxy subscription",
    )
    parser.add_argument(
        "-s", "--subscription-url",
        help="subscription: base64-encoded link list or http(s) URL returning one "
             "(default: $SUBSCRIPTION_URL)",
    )
    parser.add_argument(
        "-l", "--layout",
        help="path to the layout YAML (default: the built-in layout)",
    )
    parser.add_argument(
        "-o", "--output",
        default="-",
        help="write the dashboard to this file, or '-' for plain text on stdout (default: '-')",
    )
    parser.add_argument(
        "--upload",
        action="store_true",
        help="upload the dashboard to the Grafana API instead of writing it",
    )
    parser.add_argument(
        "--grafana-url",
        help="Grafana base URL, e.g. https://grafana.example.com (default: $GRAFANA_URL)",
    )
    parser.add_argument(
        "--grafana-token",
        help="Grafana service-account token (default: $GRAFANA_TOKEN)",
    )
    parser.add_argument(
        "--datasource",
        default="Prometheus",
        help="name of the Prometheus datasource in Grafana, resolved via the "
             "API on --upload (default: Prometheus)",
    )
    parser.add_argument(
        "--datasource-uid",
        help="uid of the Prometheus datasource in Grafana; overrides the "
             "--datasource name lookup on --upload",
    )
    parser.add_argument(
        "--title",
        help="dashboard title (default: from the layout)",
    )
    parser.add_argument(
        "--uid",
        help="dashboard UID (default: from the layout, else a generated one)",
    )
    parser.add_argument(
        "--collapsed",
        action="store_true",
        help="start per-proxy rows collapsed",
    )
    return parser


def main(argv: list[str] | None = None) -> int:
    args = build_arg_parser().parse_args(argv)

    # 1. Subscription: flag wins, env fallback.
    source = args.subscription_url or os.environ.get("SUBSCRIPTION_URL", "").strip()
    if not source:
        print(
            "Error: no subscription given — set SUBSCRIPTION_URL or pass --subscription-url",
            file=sys.stderr,
        )
        return 1

    # 2. Layout: explicit path or the baked-in default.
    try:
        layout = load_layout(args.layout)
    except LayoutError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 1

    # 3. Proxies from the subscription.
    warnings: list[str] = []
    try:
        proxies = load_proxies(source, warnings=warnings)
    except SubscriptionError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 1

    # 4. Generate the dashboard.
    generator = DashboardGenerator(
        title=args.title or layout.title,
        uid=args.uid or layout.uid,
        collapsed_rows=args.collapsed,
    )
    try:
        dashboard = generator.generate(layout, proxies)
    except GenerateError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 1

    for warning in warnings + generator.warnings:
        print(f"Warning: {warning}", file=sys.stderr)

    # 5. Output: file, plain text or the Grafana API.
    if args.upload:
        return _upload(dashboard, args)
    return _write(dashboard, args.output)


def _write(dashboard: dict[str, Any], output: str) -> int:
    text = json.dumps(dashboard, indent=2, ensure_ascii=False)
    if output == "-":
        print(text)
    else:
        Path(output).write_text(text + "\n", encoding="utf-8")
        print(f"Dashboard written to {output}", file=sys.stderr)
    return 0


def _upload(dashboard: dict[str, Any], args: argparse.Namespace) -> int:
    url = (args.grafana_url or os.environ.get("GRAFANA_URL", "")).strip()
    token = (args.grafana_token or os.environ.get("GRAFANA_TOKEN", "")).strip()
    if not url or not token:
        print(
            "Error: --upload requires a Grafana URL and token — set "
            "GRAFANA_URL/GRAFANA_TOKEN or pass --grafana-url/--grafana-token",
            file=sys.stderr,
        )
        return 1

    try:
        result = GrafanaClient(url, token).upload(
            dashboard,
            datasource_name=args.datasource,
            datasource_uid=args.datasource_uid or None,
        )
    except GrafanaError as e:
        print(f"Error: {e}", file=sys.stderr)
        return 1

    print(f"Dashboard uploaded (status={result.get('status', 'ok')})", file=sys.stderr)
    for key in ("uid", "slug", "url"):
        if result.get(key):
            print(f"  {key}: {result[key]}", file=sys.stderr)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
