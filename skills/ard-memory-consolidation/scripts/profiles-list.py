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
    agent_port = os.getenv("ARD_PORT")
    if agent_port is None or agent_port == "":
        agent_port = DEFAULT_ARD_PORT

    return f"http://localhost:{agent_port}/profile"


def fetch_profiles() -> dict[str, Any]:
    url = build_url()
    try:
        with urllib.request.urlopen(url, timeout=DEFAULT_REQUEST_TIMEOUT) as resp:
            raw_profiles = resp.read().decode(errors="replace")
    except urllib.error.HTTPError as e:
        raw_error = e.read().decode(errors="replace")
        raise RuntimeError(f"GET {url}: HTTP {e.code}: {raw_error}") from e
    except urllib.error.URLError as e:
        raise RuntimeError(f"GET {url}: cannot reach the agent API ({e.reason})") from e

    try:
        profiles: Any = json.loads(raw_profiles)
    except json.JSONDecodeError as e:
        raise RuntimeError(f"GET {url}: unexpected agent response ({e})") from e

    if not isinstance(profiles, dict):
        raise TypeError(
            f"GET {url}: expected a JSON object of profiles, "
            f"got {type(profiles).__name__}"
        )
    return profiles


def describe_profile(profile_id: str, profile: Any) -> dict[str, Any]:
    if not isinstance(profile, dict):
        raise TypeError(
            f"profile {profile_id!r}: expected a JSON object, "
            f"got {type(profile).__name__}"
        )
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

    print(json.dumps(described, ensure_ascii=False, indent=2))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
