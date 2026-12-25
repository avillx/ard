#!/usr/bin/env python3

import argparse
import json
import os
import urllib.error
import urllib.parse
import urllib.request
from typing import (
    Any,
)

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
    agent_port = os.getenv("ARD_PORT")
    if agent_port is None or agent_port == "":
        agent_port = DEFAULT_ARD_PORT

    raw_url = f"http://localhost:{agent_port}/task"
    raw_url += f"/{task_name}" if isinstance(task_name, str) else ""
    try:
        urllib.parse.urlparse(raw_url)
    except Exception as err:
        raise ValueError("bad url") from err
    return raw_url


def build_request(
    method: str, task: str | None = None, req: dict[str, Any] | None = None
) -> urllib.request.Request:
    data = json.dumps(req).encode()
    headers = {"Accept": "application/json"}
    if req != None:
        headers["Content-Type"] = "application/json"

    return urllib.request.Request(
        build_url(task),
        data=data,
        method=method,
        headers=headers,
    )


def create_request(cron: str, profile: str) -> urllib.request.Request:
    req = build_create_request_body(cron, profile)
    return build_request("POST", CONSOLIDATION_TASK_NAME, req)


def update_request(cron: str, profile: str) -> urllib.request.Request:
    req = build_patch_request_body(cron, profile)
    return build_request("PATCH", CONSOLIDATION_TASK_NAME, req)


def list_request() -> urllib.request.Request:
    return build_request("GET")


def do_request(req: urllib.request.Request) -> dict[str, Any]:
    try:
        with urllib.request.urlopen(req, timeout=DEFAULT_REQUEST_TIMEOUT) as resp:
            http_status = resp.status
            response_data = resp.read().decode(errors="replace")
    except urllib.error.HTTPError as e:
        http_status = e.code
        response_data = e.read().decode(errors="replace")
    except urllib.error.URLError as e:
        http_status = "network error"
        response_data = e.reason

    return {"http_status": http_status, "response": response_data}


def task_is_exist() -> bool:
    task_list_response = do_request(list_request())
    http_status = task_list_response.get("http_status")
    if http_status is None or http_status != 200:
        raise RuntimeError(task_list_response)

    task_list_response: str | None = task_list_response.get("response")
    if task_list_response is None:
        raise ValueError("unexpected agent response")

    try:
        task_list: list[dict[str, Any]] = json.loads(task_list_response)
    except Exception as e:
        raise ValueError(f"unexpected agent response: {e}") from e

    for task in task_list:
        task_name = task.get("name")
        if isinstance(task_name, str) and task_name == CONSOLIDATION_TASK_NAME:
            return True

    return False


def main() -> int:
    args = parse_args()

    req = create_request(args.cron, args.profile)
    if task_is_exist():
        req = update_request(args.cron, args.profile)

    print(do_request(req))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
