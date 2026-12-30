#!/usr/bin/env python3
"""CLI for managing agent tasks through the agent HTTP API. All validation happens in the API."""

import argparse
import json
import os
import sys
from contextlib import closing
from dataclasses import MISSING, asdict, dataclass, fields
from http import HTTPStatus
from http.client import HTTPConnection, HTTPException, HTTPSConnection
from pathlib import Path
from typing import Any
from urllib.parse import quote, urlsplit

TIMEOUT_SECONDS = 10
SNIPPET_LENGTH = 200
AGENT_PORT = os.getenv("ARD_PORT")
DEFAULT_AGENT_PORT = 8080
HELP_EPILOG = """\
task fields (JSON):
  name         unique task name
  description  what the task is for
  recipients   list of profile ids (see `profiles`)
  schedule     5-field cron, e.g. "0 9 * * 1"
  request      request text sent to recipients
  request_file path to a text file; its content becomes `request` (instead of `request`)
  active       bool
  oneshot      bool

`add` requires name, description, recipients, schedule and request|request_file.
`update` accepts any subset of the fields.

example:
  tasks-cli.py add '{"name": "report", "description": "Weekly report", "recipients": ["main"],
                 "schedule": "0 9 * * 1", "request_file": "/tmp/report.txt"}'
"""


@dataclass
class Task:
    """A periodic task as accepted and returned by the API."""

    name: str
    description: str
    recipients: list[str]
    schedule: str
    request: str
    active: bool | None = None
    oneshot: bool | None = None


@dataclass
class TaskPatch:
    """A partial task update: only the fields that are set are changed."""

    name: str | None = None
    description: str | None = None
    recipients: list[str] | None = None
    schedule: str | None = None
    request: str | None = None
    active: bool | None = None
    oneshot: bool | None = None


@dataclass
class Profile:
    """The part of a profile needed to choose task recipients."""

    description: str | None = None
    model: str | None = None
    memory: bool | None = None
    tool_servers: list[str] | None = None


class CliError(Exception):
    """An error whose message is shown to the agent as is."""


def payload(model: Task | TaskPatch | Profile) -> dict[str, Any]:
    """Serialize a model to a dict, dropping unset fields."""
    return {key: value for key, value in asdict(model).items() if value is not None}


def parse_model[T: (Task, TaskPatch, Profile)](
    cls: type[T],
    data: object,
    context: str,
    *,
    strict: bool,
) -> T:
    """Build a model from decoded JSON; `strict` rejects unknown fields."""
    if not isinstance(data, dict):
        msg = f"{context}: expected a JSON object, got {type(data).__name__}"
        raise CliError(msg)
    known = {field.name for field in fields(cls)}
    required = {
        field.name
        for field in fields(cls)
        if field.default is MISSING and field.default_factory is MISSING
    }
    unknown = data.keys() - known
    if strict and unknown:
        msg = f"{context}: unknown field(s) {sorted(unknown)}; allowed: {sorted(known)}"
        raise CliError(msg)
    missing = required - data.keys()
    if missing:
        msg = f"{context}: missing required field(s) {sorted(missing)}"
        raise CliError(msg)
    return cls(**{key: value for key, value in data.items() if key in known})


def parse_object(raw: str, context: str) -> dict[str, Any]:
    """Decode a JSON object given on the command line."""
    try:
        data = json.loads(raw)
    except json.JSONDecodeError as e:
        msg = (
            f"{context} is not valid JSON ({e}). "
            "Pass it as one shell argument in single quotes, with double quotes inside."
        )
        raise CliError(msg) from e
    if not isinstance(data, dict):
        msg = f"{context} must be a JSON object, got {type(data).__name__}"
        raise CliError(msg)
    return data


def read_request_file(data: dict[str, Any]) -> dict[str, Any]:
    """Replace `request_file` with the content of that file as `request`."""
    if "request_file" not in data:
        return data
    path = data.pop("request_file")
    if "request" in data:
        msg = "give either `request` or `request_file`, not both"
        raise CliError(msg)
    if not isinstance(path, str):
        msg = f"`request_file` must be a path string, got {type(path).__name__}"
        raise CliError(msg)
    try:
        data["request"] = Path(path).read_text(encoding="utf-8")
    except UnicodeDecodeError as e:
        msg = f"`request_file` {path!r} is not a UTF-8 text file"
        raise CliError(msg) from e
    except OSError as e:
        msg = f"cannot read `request_file` {path!r}: {e.strerror}"
        raise CliError(msg) from e
    return data


def task_path(name: object) -> str:
    """Build the API path of a task."""
    if not isinstance(name, str) or not name.strip():
        msg = "task name must be a non-empty string"
        raise CliError(msg)
    return f"/task/{quote(name, safe='')}"


def describe_error(text: str) -> str:
    """Extract a readable reason from an API error body."""
    try:
        body = json.loads(text)
    except json.JSONDecodeError:
        return text[:SNIPPET_LENGTH] or "empty response body"
    if not isinstance(body, dict):
        return text[:SNIPPET_LENGTH]
    detail = body.get("problems") or body.get("message")
    if isinstance(detail, dict):
        return "; ".join(f"{field}: {problem}" for field, problem in detail.items())
    return str(detail or text[:SNIPPET_LENGTH])


def get_url() -> str:
    return f"http://localhost:{DEFAULT_AGENT_PORT if AGENT_PORT is None else AGENT_PORT}"


def call(method: str, path: str, body: dict[str, Any] | None = None) -> object:
    """Send a request to the API and return the decoded JSON (None for an empty body)."""
    url = urlsplit(get_url())
    connection_class = HTTPSConnection if url.scheme == "https" else HTTPConnection
    data = json.dumps(body).encode() if body is not None else None
    headers = {"Content-Type": "application/json"} if data else {}
    try:
        with closing(connection_class(url.netloc, timeout=TIMEOUT_SECONDS)) as connection:
            connection.request(method, path, data, headers)
            response = connection.getresponse()
            status = response.status
            text = response.read().decode("utf-8", errors="replace")
    except (OSError, HTTPException) as e:
        msg = (
            f"{method} {path}: cannot reach the agent API at {get_url()} ({e}). "
            "Check that the agent is running and ARD_PORT is correct."
        )
        raise CliError(msg) from e
    if status >= HTTPStatus.BAD_REQUEST:
        msg = f"{method} {path}: API answered HTTP {status}: {describe_error(text)}"
        raise CliError(msg)
    if not text.strip():
        return None
    try:
        return json.loads(text)
    except json.JSONDecodeError as e:
        msg = f"{method} {path}: API returned invalid JSON ({e}): {text[:SNIPPET_LENGTH]!r}"
        raise CliError(msg) from e


def show(data: object) -> None:
    """Print JSON to stdout."""
    sys.stdout.write(json.dumps(data, ensure_ascii=False, indent=2) + "\n")


def cmd_list(_: argparse.Namespace) -> None:
    """Print all tasks."""
    body = call("GET", "/task")
    if not isinstance(body, list):
        msg = f"GET /task: expected a JSON array of tasks, got {type(body).__name__}"
        raise CliError(msg)
    tasks = (
        parse_model(Task, item, f"GET /task item #{index}", strict=False)
        for index, item in enumerate(body)
    )
    show([payload(task) for task in tasks])


def cmd_profiles(_: argparse.Namespace) -> None:
    """Print all profiles keyed by profile id."""
    body = call("GET", "/profile")
    if not isinstance(body, dict):
        msg = f"GET /profile: expected a JSON object of profiles, got {type(body).__name__}"
        raise CliError(msg)
    show(
        {
            profile_id: payload(
                parse_model(Profile, item, f"GET /profile {profile_id!r}", strict=False),
            )
            for profile_id, item in body.items()
        },
    )


def cmd_add(args: argparse.Namespace) -> None:
    """Create a task."""
    data = read_request_file(parse_object(args.task, "task"))
    task = parse_model(Task, data, "task", strict=True)
    call("POST", task_path(task.name), payload(task))
    show({"ok": True})


def cmd_update(args: argparse.Namespace) -> None:
    """Update fields of an existing task."""
    data = read_request_file(parse_object(args.patch, "patch"))
    patch = parse_model(TaskPatch, data, "patch", strict=True)
    call("PATCH", task_path(args.name), payload(patch))
    show({"ok": True})


def cmd_delete(args: argparse.Namespace) -> None:
    """Delete a task."""
    call("DELETE", task_path(args.name))
    show({"ok": True})


def build_parser() -> argparse.ArgumentParser:
    """Define the command line."""
    parser = argparse.ArgumentParser(
        prog="tasks-cli.py",
        description="Manage agent tasks via the agent API. Output is JSON; errors go to stderr.",
        epilog=HELP_EPILOG,
        formatter_class=argparse.RawDescriptionHelpFormatter,
    )
    commands = parser.add_subparsers(dest="command", required=True, metavar="COMMAND")
    commands.add_parser("list", help="list all tasks").set_defaults(run=cmd_list)
    commands.add_parser("profiles", help="list profiles available as recipients").set_defaults(
        run=cmd_profiles,
    )

    add = commands.add_parser("add", help="create a task from a JSON object")
    add.add_argument("task", help="full task as a JSON object")
    add.set_defaults(run=cmd_add)

    update = commands.add_parser("update", help="change fields of a task")
    update.add_argument("name", help="name of the task to change (name as is not as JSON)")
    update.add_argument("patch", help="fields to change as a JSON object")
    update.set_defaults(run=cmd_update)

    delete = commands.add_parser("delete", help="delete a task")
    delete.add_argument("name", help="name of the task to delete (name as is. Not as JSON)")
    delete.set_defaults(run=cmd_delete)
    return parser


def main() -> int:
    """Run the CLI and return the process exit code."""
    args = build_parser().parse_args()
    try:
        args.run(args)
    except CliError as e:
        sys.stderr.write(f"error: {e}\n")
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
