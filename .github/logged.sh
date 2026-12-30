#!/usr/bin/env bash
# Runs a step of a workflow and keeps its output in check.log. Usage: logged.sh SCRIPT
set -euo pipefail

bash --noprofile --norc -euo pipefail "$1" 2>&1 | tee -a check.log
