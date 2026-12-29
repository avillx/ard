#!/bin/bash

set -euo pipefail
shopt -s nullglob

##########################
# Entry point
#   Copy docs and skills to agent folder, run migrations and server
# Globals:
#   ARD_SERVER_BIN    path to server binary
#   ARD_DATAPATH      path to agent data directory
##########################
main() {

    readonly ard_server_bin="${ARD_SERVER_BIN:?ARD_SERVER_BIN is required}"

    export ARD_DATAPATH=${ARD_DATAPATH:?ARD_DATAPATH is required}
    export ARD_SHELL="${ARD_SHELL:-/bin/bash}"
    export ARD_SHELL_ATTRIBUTES="${ARD_SHELL_ATTRIBUTES:--c}"
    export PYTHONPYCACHEPREFIX="$HOME/.cache/pycache"

    exec "$ard_server_bin"
}
main
