#!/usr/bin/env python3

import argparse
import re
import sys
from pathlib import Path
from typing import Final

MAX_SKILL_NAME_LENGTH: Final = 64
ALLOWED_RESOURCES: Final = frozenset({"scripts", "references", "assets"})
EXECUTABLE_MODE: Final = 0o755

SKILL_TEMPLATE = '''+++
name = '{skill_name}'
description = """
[TODO: Complete and informative explanation of what the skill does and when to use it.
Include WHEN to use this skill - specific scenarios, file types, or tasks that trigger it.]
"""
+++

# {skill_title}

## Overview

[TODO: 1-2 sentences explaining what this skill enables]

## Structuring This Skill

[TODO: Choose the structure that best fits this skill's purpose. Common patterns:

**1. Workflow-Based** (best for sequential processes)
- Works well when there are clear step-by-step procedures
- Example: DOCX skill with "Workflow Decision Tree" -> "Reading" -> "Creating" -> "Editing"
- Structure: ## Overview -> ## Workflow Decision Tree -> ## Step 1 -> ## Step 2...

**2. Task-Based** (best for tool collections)
- Works well when the skill offers different operations/capabilities
- Example: PDF skill with "Quick Start" -> "Merge PDFs" -> "Split PDFs" -> "Extract Text"
- Structure: ## Overview -> ## Quick Start -> ## Task Category 1 -> ## Task Category 2...

**3. Reference/Guidelines** (best for standards or specifications)
- Works well for brand guidelines, coding standards, or requirements
- Example: Brand styling with "Brand Guidelines" -> "Colors" -> "Typography" -> "Features"
- Structure: ## Overview -> ## Guidelines -> ## Specifications -> ## Usage...

**4. Capabilities-Based** (best for integrated systems)
- Works well when the skill provides multiple interrelated features
- Example: Product Management with "Core Capabilities" -> numbered capability list
- Structure: ## Overview -> ## Core Capabilities -> ### 1. Feature -> ### 2. Feature...

Patterns can be mixed and matched as needed. Most skills combine patterns (e.g., start with
task-based, add workflow for complex operations).

Delete this entire "Structuring This Skill" section when done - it's just guidance.]

## [TODO: Replace with the first main section based on chosen structure]

[TODO: Add content here. See examples in existing skills:
- Code samples for technical skills
- Decision trees for complex workflows
- Concrete examples with realistic user requests
- References to scripts/templates/references as needed]

## Resources (optional)

Create only the resource directories this skill actually needs. Delete this section if no
resources are required.

### scripts/
Executable code (Python/Bash/etc.) that can be run directly to perform specific operations.

**Examples from other skills:**
- PDF skill: `fill_fillable_fields.py`, `extract_form_field_info.py` - utilities for PDF
  manipulation
- DOCX skill: `document.py`, `utilities.py` - Python modules for document processing

**Appropriate for:** Python scripts, shell scripts, or any executable code that performs
automation, data processing, or specific operations.

**Note:** Scripts may be executed without loading into context, but can still be read by
Codex for patching or environment adjustments.

### references/
Documentation and reference material intended to be loaded into context to inform Codex's
process and thinking.

**Examples from other skills:**
- Product management: `communication.md`, `context_building.md` - detailed workflow guides
- BigQuery: API reference documentation and query examples
- Finance: Schema documentation, company policies

**Appropriate for:** In-depth documentation, API references, database schemas, comprehensive
guides, or any detailed information that Codex should reference while working.

### assets/
Files not intended to be loaded into context, but rather used within the output Codex produces.

**Examples from other skills:**
- Brand styling: PowerPoint template files (.pptx), logo files
- Frontend builder: HTML/React boilerplate project directories
- Typography: Font files (.ttf, .woff2)

**Appropriate for:** Templates, boilerplate code, document templates, images, icons, fonts,
or any files meant to be copied or used in the final output.

---

**Not every skill requires all three types of resources.**
'''

EXAMPLE_SCRIPT = """#!/usr/bin/env python3

def main() -> int:
    print("This is an example script for {skill_name}")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
"""

EXAMPLE_REFERENCE = """# Reference Documentation for {skill_title}

This is a placeholder for detailed reference documentation.
Replace with actual reference content or delete if not needed.

Example real reference docs from other skills:
- product-management/references/communication.md - Comprehensive guide for status updates
- product-management/references/context_building.md - Deep-dive on gathering context
- bigquery/references/ - API references and query examples

## When Reference Docs Are Useful

Reference docs are ideal for:
- Comprehensive API documentation
- Detailed workflow guides
- Complex multi-step processes
- Information too lengthy for main SKILL.md
- Content that's only needed for specific use cases

## Structure Suggestions

### API Reference Example
- Overview
- Authentication
- Endpoints with examples
- Error codes
- Rate limits

### Workflow Guide Example
- Prerequisites
- Step-by-step instructions
- Common patterns
- Troubleshooting
- Best practices
"""

EXAMPLE_ASSET = """# Example Asset File

This placeholder represents where asset files would be stored.
Replace with actual asset files (templates, images, fonts, etc.) or delete if not needed.

Asset files are NOT intended to be loaded into context, but rather used within
the output Codex produces.

Example asset files from other skills:
- Brand guidelines: logo.png, slides_template.pptx
- Frontend builder: hello-world/ directory with HTML/React boilerplate
- Typography: custom-font.ttf, font-family.woff2
- Data: sample_data.csv, test_dataset.json

## Common Asset Types

- Templates: .pptx, .docx, boilerplate directories
- Images: .png, .jpg, .svg, .gif
- Fonts: .ttf, .otf, .woff, .woff2
- Boilerplate code: Project directories, starter files
- Icons: .ico, .svg
- Data files: .csv, .json, .xml, .yaml

Note: This is a text placeholder. Actual assets can be any file type.
"""


def emit(line: str) -> None:
    """Write a line to stdout."""
    sys.stdout.write(f"{line}\n")


class SkillError(Exception):
    """Raised when a skill cannot be initialized."""


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Create a new skill directory with a SKILL.md template.",
    )
    parser.add_argument("skill_name", help="Skill name (normalized to hyphen-case)")
    parser.add_argument("--path", required=True, help="Output directory for the skill")
    parser.add_argument(
        "--resources",
        default="",
        help="Comma-separated list: scripts,references,assets",
    )
    parser.add_argument(
        "--examples",
        action="store_true",
        help="Create example files inside the selected resource directories",
    )
    return parser.parse_args()


def normalize_skill_name(skill_name: str) -> str:
    normalized = skill_name.strip().lower()
    normalized = re.sub(r"[^a-z0-9]+", "-", normalized)
    return re.sub(r"-{2,}", "-", normalized).strip("-")


def title_case_skill_name(skill_name: str) -> str:
    return " ".join(word.capitalize() for word in skill_name.split("-"))


def prepare_skill_name(raw_name: str) -> str:
    skill_name = normalize_skill_name(raw_name)
    if not skill_name:
        msg = "Skill name must include at least one letter or digit."
        raise SkillError(msg)
    if len(skill_name) > MAX_SKILL_NAME_LENGTH:
        msg = (
            f"Skill name '{skill_name}' is too long ({len(skill_name)} characters). "
            f"Maximum is {MAX_SKILL_NAME_LENGTH} characters."
        )
        raise SkillError(msg)
    if skill_name != raw_name:
        emit(f"Note: normalized skill name from '{raw_name}' to '{skill_name}'.")
    return skill_name


def parse_resources(raw_resources: str) -> list[str]:
    resources = [item.strip() for item in raw_resources.split(",") if item.strip()]
    unknown = sorted(set(resources) - ALLOWED_RESOURCES)
    if unknown:
        allowed = ", ".join(sorted(ALLOWED_RESOURCES))
        msg = f"Unknown resource type(s): {', '.join(unknown)}. Allowed: {allowed}"
        raise SkillError(msg)
    return list(dict.fromkeys(resources))


def validate_examples_flag(resources: list[str], *, include_examples: bool) -> None:
    if include_examples and not resources:
        msg = "--examples requires --resources to be set."
        raise SkillError(msg)


def print_plan(
    skill_name: str,
    output_path: str,
    resources: list[str],
    *,
    include_examples: bool,
) -> None:
    emit(f"Initializing skill: {skill_name}")
    emit(f"   Location: {output_path}")
    if resources:
        emit(f"   Resources: {', '.join(resources)}")
    else:
        emit("   Resources: none (create as needed)")
    if include_examples:
        emit("   Examples: enabled")
    emit("")


def create_skill_dir(output_path: str, skill_name: str) -> Path:
    skill_dir = Path(output_path).resolve() / skill_name
    if skill_dir.exists():
        msg = f"Skill directory already exists: {skill_dir}"
        raise SkillError(msg)
    skill_dir.mkdir(parents=True)
    emit(f"[OK] Created skill directory: {skill_dir}")
    return skill_dir


def write_text_lf(path: Path, content: str) -> None:
    path.write_text(content, newline="\n")


def write_skill_template(skill_dir: Path, skill_name: str, skill_title: str) -> None:
    skill_md = skill_dir / "SKILL.md"
    write_text_lf(
        skill_md,
        SKILL_TEMPLATE.format(skill_name=skill_name, skill_title=skill_title),
    )
    emit("[OK] Created SKILL.md")


def write_example(
    resource_dir: Path,
    resource: str,
    skill_name: str,
    skill_title: str,
) -> Path:
    if resource == "scripts":
        path = resource_dir / "example.py"
        write_text_lf(path, EXAMPLE_SCRIPT.format(skill_name=skill_name))
        path.chmod(EXECUTABLE_MODE)
        return path
    if resource == "references":
        path = resource_dir / "api_reference.md"
        write_text_lf(path, EXAMPLE_REFERENCE.format(skill_title=skill_title))
        return path
    if resource == "assets":
        path = resource_dir / "example_asset.txt"
        write_text_lf(path, EXAMPLE_ASSET)
        return path
    msg = f"Unknown resource type: {resource}"
    raise SkillError(msg)


def create_resources(
    skill_dir: Path,
    resources: list[str],
    skill_name: str,
    skill_title: str,
    *,
    include_examples: bool,
) -> None:
    for resource in resources:
        resource_dir = skill_dir / resource
        resource_dir.mkdir()
        if not include_examples:
            emit(f"[OK] Created {resource}/")
            continue
        example = write_example(resource_dir, resource, skill_name, skill_title)
        emit(f"[OK] Created {resource}/{example.name}")


def print_next_steps(
    skill_dir: Path,
    resources: list[str],
    *,
    include_examples: bool,
) -> None:
    emit(f"\n[OK] Skill '{skill_dir.name}' initialized successfully at {skill_dir}")
    emit("\nNext steps:")
    emit("1. Edit SKILL.md to complete the TODO items and update the description")
    if not resources:
        emit("2. Create resource directories only if needed (scripts/, references/, assets/)")
    elif include_examples:
        emit("2. Customize or delete the example files in scripts/, references/, and assets/")
    else:
        emit("2. Add resources to scripts/, references/, and assets/ as needed")
    emit("3. Run the validator when ready to check the skill structure")


def main() -> int:
    args = parse_args()
    try:
        skill_name = prepare_skill_name(args.skill_name)
        resources = parse_resources(args.resources)
        validate_examples_flag(resources, include_examples=args.examples)
        skill_title = title_case_skill_name(skill_name)
        print_plan(skill_name, args.path, resources, include_examples=args.examples)
        skill_dir = create_skill_dir(args.path, skill_name)
        write_skill_template(skill_dir, skill_name, skill_title)
        create_resources(
            skill_dir,
            resources,
            skill_name,
            skill_title,
            include_examples=args.examples,
        )
        print_next_steps(skill_dir, resources, include_examples=args.examples)
    except (SkillError, OSError) as error:
        sys.stderr.write(f"[ERROR] {error}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
