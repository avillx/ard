#!/usr/bin/env python3
"""Initialize or update the memory consolidation task."""

import argparse
import json
import os
import sys
import urllib.error
import urllib.request
from typing import Any

CONSOLIDATION_TASK_NAME = "system_memory_consolidation"
CONSOLIDATION_RECIPIENT = "default"
CONSOLIDATION_CRON = "0 23 * * *"
CONSOLIDATION_DESCRIPTION = (
    "System task. Run memory consolidation. DO NOT DELETE IF NOT DIRECTLY ASKED"
)
CONSOLIDATION_REQUEST = """
You must read ard-memory-consolidation skill and perform consolidation for today.

Don't do anything else, do not report it to user. Just ensure your memory consistency.
Read consolidation protocol is skill and follow for it.
"""
DEFAULT_ARD_PORT = "8080"
DEFAULT_REQUEST_TIMEOUT = 100


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Init consolidation task",
    )
    parser.add_argument(
        "--profile",
        default=CONSOLIDATION_RECIPIENT,
        help="agent profile as recipient of consolidation task (default profile: 'default')",
    )
    parser.add_argument(
        "--cron",
        default=CONSOLIDATION_CRON,
        help=f"valid cron expression (default: '{CONSOLIDATION_CRON}')",
    )
    return parser.parse_args()


def build_create_request_body(cron: str, profile: str) -> dict[str, Any]:
    return {
        "name": CONSOLIDATION_TASK_NAME,
        "description": CONSOLIDATION_DESCRIPTION,
        "recipients": [profile],
        "schedule": cron,
        "request": CONSOLIDATION_REQUEST,
        "oneshot": False,
    }


def build_patch_request_body(cron: str, profile: str) -> dict[str, Any]:
    return {
        "recipients": [profile],
        "schedule": cron,
    }


def build_url(task_name: str | None) -> str:
    port = os.getenv("ARD_PORT") or DEFAULT_ARD_PORT
    url = f"http://localhost:{port}/task"
    if task_name is not None:
        url += f"/{task_name}"
    return url


def build_request(
    method: str,
    task: str | None = None,
    req: dict[str, Any] | None = None,
) -> urllib.request.Request:
    headers = {"Accept": "application/json"}
    data = None
    if req is not None:
        data = json.dumps(req).encode()
        headers["Content-Type"] = "application/json"
    url = build_url(task)
    return urllib.request.Request(url, data=data, method=method, headers=headers)  # noqa: S310


def create_request(cron: str, profile: str) -> urllib.request.Request:
    req = build_create_request_body(cron, profile)
    return build_request("POST", CONSOLIDATION_TASK_NAME, req)


def update_request(cron: str, profile: str) -> urllib.request.Request:
    req = build_patch_request_body(cron, profile)
    return build_request("PATCH", CONSOLIDATION_TASK_NAME, req)


def list_request() -> urllib.request.Request:
    return build_request("GET")


def do_request(req: urllib.request.Request) -> str:
    try:
        with urllib.request.urlopen(req, timeout=DEFAULT_REQUEST_TIMEOUT) as resp:  # noqa: S310
            return resp.read().decode(errors="replace")
    except urllib.error.HTTPError as err:
        body = err.read().decode(errors="replace")
        msg = f"HTTP {err.code}: {body}"
        raise RuntimeError(msg) from err
    except urllib.error.URLError as err:
        msg = f"cannot reach the agent API ({err.reason})"
        raise RuntimeError(msg) from err


def task_exists() -> bool:
    body = do_request(list_request())
    try:
        tasks: list[dict[str, Any]] = json.loads(body)
    except json.JSONDecodeError as err:
        msg = f"unexpected agent response: {err}"
        raise ValueError(msg) from err
    return any(task.get("name") == CONSOLIDATION_TASK_NAME for task in tasks)


def main() -> int:
    args = parse_args()
    try:
        req = create_request(args.cron, args.profile)
        if task_exists():
            req = update_request(args.cron, args.profile)
        body = do_request(req)
    except (RuntimeError, ValueError) as err:
        sys.stderr.write(f"error: {err}\n")
        return 1
    sys.stdout.write(body + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
