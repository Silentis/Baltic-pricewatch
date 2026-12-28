#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")"
./pricewatch check
./pricewatch track
./pricewatch report
