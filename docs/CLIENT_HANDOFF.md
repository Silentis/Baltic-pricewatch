# Client handoff checklist

## Included in v0.1.0

- Dependency-free Go CLI for Windows x64 and Linux x64.
- YAML store manifests and conventional route templates for WooCommerce, OpenCart, Magento 2, PrestaShop, Shopify and 1C-Bitrix.
- Discovery/track separation and a persistent `(SKU, store) -> URL` book.
- Structured data extraction (JSON-LD first), with product-link/HTML fallbacks.
- Deterministic LV/LT/EE terminology normalization and exact product-code suffix guards.
- Human confirm/reject decisions.
- CSV and XLSX import, including horizontally/vertically merged two-row price headings.
- Local JSONL history, alert lifecycle, XLSX report and HTML briefing.
- Partner CSV/XML feed import.
- Ten-second startup self-check and live store canaries.

## Needed from the client before production validation

1. The original `Cenas 2026.xlsx` workbook (not a screenshot or re-export if the merged headers matter).
2. A confirmed manufacturer catalogue/export with canonical SKU, EAN/GTIN, product family, exact variant/article code, backset/centre, cylinder option, finish and kit scope where available.
3. The actual retailer list, starting with the manufacturer website and the priority Baltic shops. Include country, storefront platform if known, and any retailer-approved feeds.
4. A contact email for the crawler User-Agent.
5. A small gold-set of known correct and known incorrect product/retailer URL pairs for matcher calibration.
6. Confirmation of which price column is the commercial comparison baseline (`4.cena ar PVN 21%`, another price, or store-specific rule).

## First rollout

1. Import the original workbook and inspect the `Product Master` sheet in the generated report.
2. Configure one manufacturer site plus two retailer manifests.
3. Run `pricewatch check`; resolve route, access and parser warnings before discovery.
4. Discover a small set of SKUs and review `reports/discovery-review.csv`.
5. Confirm the URL book against the gold-set, then expand the catalogue.
6. Schedule `pricewatch track` and `pricewatch report` only after the mappings are trustworthy.

## Explicit limits of this starter release

The local event store is JSONL, not SQLite. It is intended for a single-user local office workflow, not concurrent multi-user writes. There is no JavaScript/headless-browser adapter, GUI review queue, email delivery or autonomous store onboarding. Aggregator results are suggestions that require manual review. The examples are not claims of verified retailer compatibility. A canary proves an endpoint responds and the parser is available; it does not prove that the correct product variant is being extracted.
