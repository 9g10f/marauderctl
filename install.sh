#!/usr/bin/env bash
set -euo pipefail
APP=marauderctl
SOURCE_APP=marauderctl

git clone https://codeberg.org/9g10f/marauderctl /tmp/marauderctl
cd /tmp/marauderctl
make
mv /tmp/marauderctl/build/marauderctl ~/.local/bin/
rm -rf /tmp/marauderctl
