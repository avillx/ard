#!/bin/bash

set -euo pipefail
shopt -s nullglob

##########################
# Entry point
#   Copy docs and skills to agent folder, run migrations and server
# Globals:
#   ARD_SERVER_BIN    path to server binary
#   ARD_MIGRATOR_BIN  path to migrator binary
#   ARD_DATAPATH      path to agent data directory
##########################
main() {

    readonly ard_server_bin="${ARD_SERVER_BIN:?ARD_SERVER_BIN is required}"
    readonly ard_migrator_bin="${ARD_MIGRATOR_BIN:?ARD_MIGRATOR_BIN is required}"

    export ARD_DATAPATH=${ARD_DATAPATH:?ARD_DATAPATH is required}
    export ARD_SHELL="${ARD_SHELL:-/bin/bash}"
    export ARD_SHELL_ATTRIBUTES="${ARD_SHELL_ATTRIBUTES:--c}"
    export PYTHONPYCACHEPREFIX="$HOME/.cache/pycache"

    # run migration
    "$ard_migrator_bin" --datapath "$ARD_DATAPATH"

    mkdir -p "$ARD_DATAPATH"/docs "$ARD_DATAPATH"/skills

    exec "$ard_server_bin"
}
main
