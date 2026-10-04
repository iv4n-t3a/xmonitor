#!/usr/bin/env python3
"""Thin entry point — delegates to the dashgen package.

Equivalent to `python -m dashgen`; kept so `python main.py` keeps working.
"""

from dashgen.cli import main

if __name__ == "__main__":
    raise SystemExit(main())
