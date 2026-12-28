#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")"
./pricewatch aggregators
./pricewatch discover
./pricewatch report
