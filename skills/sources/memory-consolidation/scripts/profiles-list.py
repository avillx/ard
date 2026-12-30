#!/usr/bin/env python3
"""Print the profiles available as consolidation task recipients."""

import json
import os
import sys
import urllib.error
import urllib.request
from typing import Any

DEFAULT_ARD_PORT = "8080"
DEFAULT_REQUEST_TIMEOUT = 100
PROFILE_FIELDS = ("description", "model", "memory", "tool_servers")


def build_url() -> str:
    agent_port = os.getenv("ARD_PORT") or DEFAULT_ARD_PORT
    return f"http://localhost:{agent_port}/profile"


def fetch_profiles() -> dict[str, Any]:
    url = build_url()
    try:
        with urllib.request.urlopen(url, timeout=DEFAULT_REQUEST_TIMEOUT) as resp:  # noqa: S310
            raw_profiles = resp.read().decode(errors="replace")
    except urllib.error.HTTPError as e:
        raw_error = e.read().decode(errors="replace")
        msg = f"GET {url}: HTTP {e.code}: {raw_error}"
        raise RuntimeError(msg) from e
    except urllib.error.URLError as e:
        msg = f"GET {url}: cannot reach the agent API ({e.reason})"
        raise RuntimeError(msg) from e

    try:
        profiles: object = json.loads(raw_profiles)
    except json.JSONDecodeError as e:
        msg = f"GET {url}: unexpected agent response ({e})"
        raise RuntimeError(msg) from e

    if not isinstance(profiles, dict):
        msg = f"GET {url}: expected a JSON object of profiles, got {type(profiles).__name__}"
        raise TypeError(msg)
    return profiles


def describe_profile(profile_id: str, profile: object) -> dict[str, Any]:
    if not isinstance(profile, dict):
        msg = f"profile {profile_id!r}: expected a JSON object, got {type(profile).__name__}"
        raise TypeError(msg)
    return {field: profile[field] for field in PROFILE_FIELDS if field in profile}


def main() -> int:
    try:
        profiles = fetch_profiles()
        described = {
            profile_id: describe_profile(profile_id, profile)
            for profile_id, profile in profiles.items()
        }
    except (RuntimeError, TypeError) as e:
        sys.stderr.write(f"error: {e}\n")
        return 1

    sys.stdout.write(json.dumps(described, ensure_ascii=False, indent=2) + "\n")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
