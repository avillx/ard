#!/bin/bash

set -euo pipefail
shopt -s nullglob

export ARD_DATAPATH=${ARD_DATAPATH:?ARD_DATAPATH is required}
export ARD_SHELL="${ARD_SHELL:-/bin/bash}"
export ARD_SHELL_ATTRIBUTES="${ARD_SHELL_ATTRIBUTES:--c}"
export PYTHONPYCACHEPREFIX="$HOME/.cache/pycache"

##########################
# Entry point
#   Copy docs and skills to agent folder, run migrations and server
# Globals:
#   AGENT_DATA_DIR      path to agent data
#   SERVER_BIN          path to server binary
#   MIGRATOR_BIN        path to migrator binary
#   DEFAULT_SKILLS_DIR  path to default skills
#   DEFAULT_DOCS_DIR    path to default docs
##########################
main() {

    agent_data_dir="${AGENT_DATA_DIR:?AGENT_DATA_DIR is required}"
    ard_server_bin="${ARD_SERVER_BIN:?ARD_SERVER_BIN is required}"
    ard_migrator_bin="${ARD_SERVER_BIN:?ARD_SERVER_BIN is required}"
    default_skills_dir="${DEFAULT_SKILLS_DIR:?DEFAULT_SKILLS_DIR is required}"
    default_docs_dir="${DEFAULT_DOCS_DIR:?DEFAULT_DOCS_DIR is required}"

    # run migration
    "$ard_migrator_bin" --datapath "$ARD_DATAPATH"

    mkdir -p "$agent_data_dir"/docs "$agent_data_dir"/skills

    # docs: always rewrite
    cp -rf "$default_docs_dir"/. "$agent_data_dir"/docs

    # skills: enforced copy system skills
    for src in "$default_skills_dir"/*/; do
        dst="$agent_data_dir/skills/$(basename "$src")"
        if [ -e "$dst" ]; then
            chmod -R u+w "$dst"
            rm -rf "$dst"
        fi
        cp -R "${src%/}" "$dst"
    done

    exec "$ard_server_bin"
}
main
