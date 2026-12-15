#!/usr/bin/env python3

import argparse
import os
import re
import tomllib
from pathlib import Path

CONSOLIDATION_TASK_NAME = "system_memory_consolidation"
CRON_REGEX = r"^(?:\*|[0-5]?\d(?:-[0-5]?\d)?)(?:\/\d+)?(?:,(?:\*|[0-5]?\d(?:-[0-5]?\d)?)(?:\/\d+)?)* (?:\*|(?:[01]?\d|2[0-3])(?:-(?:[01]?\d|2[0-3]))?)(?:\/\d+)?(?:,(?:\*|(?:[01]?\d|2[0-3])(?:-(?:[01]?\d|2[0-3]))?)(?:\/\d+)?)* (?:\*|(?:[1-9]|[12]\d|3[01])(?:-(?:[1-9]|[12]\d|3[01]))?)(?:\/\d+)?(?:,(?:\*|(?:[1-9]|[12]\d|3[01])(?:-(?:[1-9]|[12]\d|3[01]))?)(?:\/\d+)?)* (?:\*|(?:[1-9]|1[0-2])(?:-(?:[1-9]|1[0-2]))?)(?:\/\d+)?(?:,(?:\*|(?:[1-9]|1[0-2])(?:-(?:[1-9]|1[0-2]))?)(?:\/\d+)?)* (?:\*|[0-7](?:-[0-7])?)(?:\/\d+)?(?:,(?:\*|[0-7](?:-[0-7])?)(?:\/\d+)?)*$"


class AlreadyInvalidConfigError(Exception):
    def __init__(self, excetion: Exception):
        super().__init__(f"Config is already invalid: {excetion}")


class EditConfigError(Exception):
    def __init__(self, excetion: Exception):
        super().__init__(f"Edit config failed: {excetion}")


class ReadConfigError(Exception):
    def __init__(self, excetion: Exception):
        super().__init__(f"Read config failed: {excetion}")


class ConsolidationAlreadyEnabledError(Exception):
    def __init__(self):
        super().__init__(
            "Consolidation already in config, script is init only. Edit it manually"
        )


class NoAgentDataPathError(ValueError):
    def __init__(self):
        super().__init__("agent folder path in env 'ARD_DATAPATH' required")


class InvalidCronError(ValueError):
    def __init__(self, expression: str):
        super().__init__(f"cron expression '{expression}' is invalid")


def validate_cron_expression(cron_expression):
    if not re.match(CRON_REGEX, cron_expression):
        raise InvalidCronError(cron_expression)


def get_agent_folder() -> str:
    agent_folder = os.getenv("ARD_DATAPATH")
    if agent_folder is None or agent_folder == "":
        raise NoAgentDataPathError
    return agent_folder


def create_consolidation_task(cron_expression: str) -> str:
    return f"""
[{CONSOLIDATION_TASK_NAME}]
description = "System task. Run memory consolidation. DO NOT DELETE IF NOT DIRECTLY ASKED"
recipients = ['default']
schedule = '{cron_expression}'
once = false
request = \"\"\"
You must read ard-memory-consolidation skill and perform consolidation for today.

Don't do anything else, do not report it to user. Just ensure your memory consistency.
Read consolidation protocol is skill and follow for it.
\"\"\"
"""


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Init consolidation task",
    )
    parser.add_argument(
        "--schedule",
        default="0 23 * * *",
        help="valid cron expression (default 0 23 * * *)",
    )
    return parser.parse_args()


def main():
    args = parse_args()

    agent_folder = get_agent_folder()
    tasks_path = Path(agent_folder) / "conf" / "tasks.toml"

    try:
        config_text = tasks_path.read_text()
    except Exception as err:
        raise ReadConfigError(err) from err

    try:
        config_entry = tomllib.loads(config_text)
    except tomllib.TOMLDecodeError as err:
        raise AlreadyInvalidConfigError(err) from err

    if config_entry.get(CONSOLIDATION_TASK_NAME) is not None:
        raise ConsolidationAlreadyEnabledError

    cron_expression = args.schedule
    validate_cron_expression(cron_expression)
    task = create_consolidation_task(cron_expression)
    config_text += f"\n\n{task}"

    try:
        # validation
        tomllib.loads(config_text)
    except tomllib.TOMLDecodeError as err:
        raise SystemExit("script is broken fix required") from err

    try:
        tasks_path.write_text(config_text)
    except Exception as err:
        raise EditConfigError(err) from err


if __name__ == "__main__":
    try:
        main()
    except Exception as err:  # noqa: BLE001
        print(f"error {err!s}")
