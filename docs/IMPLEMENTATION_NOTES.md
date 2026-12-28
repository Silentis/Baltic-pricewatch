# Implementation notes

## Data flow

`Product master -> aggregator/store discovery queries -> JSON API/JSON-LD/microdata/HTML candidates -> exact identifier + physical variant guards -> human review -> verified URL book -> recurring URL-only checks -> JSONL observations -> alert/report generation`

## Separation of responsibilities

- `internal/config`: YAML app settings, retailer manifests, six conventional platform route defaults, store-specific query terms and recorded bulk endpoint templates.
- `internal/engine`: HTTP/1.1-compatible client, per-host request spacing, response classification, WooCommerce Store API minor-unit/variable-price parsing and structured-data-first product extraction.
- `internal/matcher`: multilingual terminology, exact identifier precedence and full variant-code guards.
- `internal/db`: append-only JSONL event ledger, product import, URL book and history. XLSX ingestion combines merged two-row headers.
- `internal/feed`: CSV/XML partner-feed ingestion.
- `internal/report`: XLSX workbook and HTML morning briefing.
- `internal/app`: CLI workflows and orchestration.

## Safe rollout sequence

1. Import the client product master, preferably the original XLSX so merged price headers can be retained.
2. Run `aggregators` and review `reports/store-suggestions.csv` for regional shop leads.
3. Review the ten client-supplied LV manifests under `examples/stores/` and copy them into the runtime `config/stores/` directory.
4. Run `check` from the deployment network and manually inspect each route. Respect the per-store delay and stop on 403/429.
5. Run discovery for a small SKU sample and confirm the exact product URLs.
6. Inspect the discovery review CSV and verify false-positive rates, especially full article-code suffixes and EANs.
7. Adjust the product matching dictionary and store manifests.
8. Expand to the remaining retailers and schedule URL-only tracking after the verified URL book is trustworthy.

## Notes on extraction

JSON-LD is prioritized because it usually exposes product name, SKU/GTIN and Offer data in a more stable form than visual page layout. It is not guaranteed to be present or correct. HTML fallback is deliberately narrow; if a store uses a custom catalogue layout, add a store-specific selector adapter rather than silently accepting a weak match.
