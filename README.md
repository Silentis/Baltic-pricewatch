# Baltic PriceWatch

Local-first price monitoring for Baltic hardware manufacturers. Written in Go with a dependency-free runtime.

## Features
- Six configurable commerce search adapters: WooCommerce, OpenCart, Magento 2, PrestaShop, Shopify and 1C-Bitrix.
- YAML retailer manifests.
- Structured-data-first extraction (JSON-LD, microdata, HTML fallback).
- Verified URL book: discover once, track known URLs thereafter.
- Human confirmation/rejection memory.
- Strict SKU/EAN/base-code variant guards, including suffix distinctions such as 406C vs 406C-35802/2 and 406Z.
- LV/LT/EE product terminology normalization.
- CSV/XLSX product master import, including merged two-row price headings.
- CSV/XML partner feed import.
- Canary checks, explicit failure classifications, local price history, XLSX and HTML reports.

## Status and limitations
This is a working starter release, not a retailer-validated production deployment. Persistence is an append-only JSONL ledger, not SQLite, to keep the Go build dependency-free. Real retailer manifests must be configured and individually canary-tested. Aggregator results are suggestions, not automatically approved stores. Browser automation, GUI review, scheduled email and multi-user operation are not included.

## Quick start
```sh
pricewatch init
pricewatch import-products --file "Cenas 2026.xlsx"
pricewatch check
pricewatch discover
pricewatch track
pricewatch report
```

Copy an example YAML manifest from `examples/` into `config/stores/`, configure the real domain/search route, and verify it with `pricewatch check` before enabling live discovery. The generated product CSV is a headers-only template; import the client's actual catalogue explicitly.

## Build and test
Requires Go 1.23+ to build; prebuilt binaries require no Go installation.
```sh
go test ./...
go vet ./...
go build -trimpath -ldflags="-s -w" -o pricewatch ./cmd/pricewatch
```

## Responsible use
Respect retailer terms, robots.txt, rate limits and access controls. Do not bypass CAPTCHAs, authentication or bot protections. Prefer partner feeds where available.

MIT licensed. See [LICENSE](LICENSE).
