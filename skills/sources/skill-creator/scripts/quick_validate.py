#!/usr/bin/env python3

import argparse
import re
import sys
import tomllib
from pathlib import Path
from typing import Final

MAX_SKILL_NAME_LENGTH: Final = 64
MAX_DESCRIPTION_LENGTH: Final = 1024
ALLOWED_PROPERTIES: Final = frozenset(
    {"name", "description", "version", "author", "required_environment_variables"},
)
FRONTMATTER_PATTERN = re.compile(r"^\+\+\+\n(.*?)\n\+\+\+", re.DOTALL)
SKILL_NAME_PATTERN = re.compile(r"^[a-z0-9-]+$")

ValidationResult = tuple[bool, str]


def parse_frontmatter(content: str) -> tuple[dict[str, object], ValidationResult | None]:
    if not content.startswith("+++"):
        return {}, (False, "No TOML frontmatter found")
    match = FRONTMATTER_PATTERN.match(content)
    if match is None:
        return {}, (False, "Invalid frontmatter format")
    try:
        frontmatter = tomllib.loads(match.group(1))
    except tomllib.TOMLDecodeError as error:
        return {}, (False, f"Invalid TOML in frontmatter: {error}")
    return frontmatter, None


def check_allowed_keys(frontmatter: dict[str, object]) -> ValidationResult | None:
    unexpected_keys = sorted(set(frontmatter) - ALLOWED_PROPERTIES)
    if not unexpected_keys:
        return None
    allowed = ", ".join(sorted(ALLOWED_PROPERTIES))
    return (
        False,
        (
            f"Unexpected key(s) in SKILL.md frontmatter: {', '.join(unexpected_keys)}. "
            f"Allowed properties are: {allowed}"
        ),
    )


def name_error(name: object) -> str | None:
    if not isinstance(name, str):
        return f"Name must be a string, got {type(name).__name__}"
    name = name.strip()
    if not name:
        return None
    if not SKILL_NAME_PATTERN.fullmatch(name):
        return f"Name '{name}' should be hyphen-case (lowercase letters, digits, and hyphens only)"
    if name.startswith("-") or name.endswith("-") or "--" in name:
        return f"Name '{name}' cannot start/end with hyphen or contain consecutive hyphens"
    if len(name) > MAX_SKILL_NAME_LENGTH:
        return (
            f"Name is too long ({len(name)} characters). "
            f"Maximum is {MAX_SKILL_NAME_LENGTH} characters."
        )
    return None


def check_name(frontmatter: dict[str, object]) -> ValidationResult | None:
    if "name" not in frontmatter:
        return False, "Missing 'name' in frontmatter"
    error = name_error(frontmatter["name"])
    if error is not None:
        return False, error
    return None


def check_description(frontmatter: dict[str, object]) -> ValidationResult | None:
    if "description" not in frontmatter:
        return False, "Missing 'description' in frontmatter"
    description = frontmatter["description"]
    if not isinstance(description, str):
        return False, f"Description must be a string, got {type(description).__name__}"
    description = description.strip()
    if not description:
        return None
    if "<" in description or ">" in description:
        return False, "Description cannot contain angle brackets (< or >)"
    if len(description) > MAX_DESCRIPTION_LENGTH:
        return (
            False,
            (
                f"Description is too long ({len(description)} characters). "
                f"Maximum is {MAX_DESCRIPTION_LENGTH} characters."
            ),
        )
    return None


def validate_skill(skill_path: str) -> ValidationResult:
    skill_md = Path(skill_path) / "SKILL.md"
    if not skill_md.exists():
        return False, "SKILL.md not found"

    frontmatter, error = parse_frontmatter(skill_md.read_text())
    if error is not None:
        return error

    for check in (check_allowed_keys, check_name, check_description):
        error = check(frontmatter)
        if error is not None:
            return error
    return True, "Skill is valid!"


def main() -> int:
    parser = argparse.ArgumentParser(description="Validate a skill directory structure.")
    parser.add_argument("skill_directory", help="directory containing SKILL.md")
    args = parser.parse_args()
    valid, message = validate_skill(args.skill_directory)
    sys.stdout.write(f"{message}\n")
    return 0 if valid else 1


if __name__ == "__main__":
    raise SystemExit(main())
