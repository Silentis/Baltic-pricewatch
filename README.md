# Baltic PriceWatch

**Local-first price monitoring for Baltic hardware manufacturers.**

Baltic PriceWatch is a Go command-line application that separates product discovery from recurring price checks. Discovery searches configured retailer and aggregator manifests, scores product matches, and builds a verified URL book. Once a `(SKU, store)` mapping exists, later discovery runs skip it unless the mapped URL has failed; tracking revisits only the known product URLs. Observations, decisions and run history are stored locally in an append-only JSONL event ledger.

It is designed around the practical realities of Baltic door and lock hardware catalogues: mixed Latvian, Lithuanian and Estonian product titles, near-identical variants, backset/centre measurements, cylinder configurations, finishes and kit scope.

> **Integration status:** the source tree now includes ten Latvia-specific retailer/aggregator manifests populated from client-supplied live HTTP checks. Their routes are configured and enabled, but the client-supplied live results are not a substitute for a fresh canary run from the deployment machine. The product master still needs importing, and the HTML card parsers/matching thresholds need validation against the client's real catalogue.

## Why this architecture

- **Six commerce route adapters:** WooCommerce, OpenCart, Magento 2, PrestaShop, Shopify and 1C-Bitrix each have a conventional default search route. Retailer-specific `search_template` values override those defaults because stores often customize their storefronts. All routes feed the same structured-data-first extraction pipeline.
- **Small manifests:** a store's domain, engine, search URL template, country, channel and politeness delay live outside the binary.
- **Structured-data first:** Schema.org Product JSON-LD is parsed first, followed by Product microdata and conservative HTML card/link fallbacks.
- **Verified URL book:** discovery and tracking are separate commands. Tracking does not search retailer websites.
- **Human review memory:** candidates can be confirmed or rejected once for a specific SKU/store/URL combination. Decisions persist across runs.
- **Variant suffix guards:** identifiers such as `406C` and `406C-35802/2` are treated as different full article codes; `406C` never passes by substring against `406C-35802/2`, and `406C` never matches `406Z`.
- **Merged Excel headers:** XLSX import understands two-row, merged group headings such as `4.cena` over `bez PVN` and `ar PVN 21%`, retaining net and gross values separately and using VAT-inclusive `4.cena` as the default comparison price when present.
- **Local history:** An append-only local JSONL event ledger stores the product master, known URLs, observations, decisions, runs and alerts. This first release deliberately avoids a database driver so the Go build has no third-party runtime dependencies. It is not SQLite; a SQLite-backed store is a sensible next step for larger deployments.
- **Operational visibility:** every discovery/tracking run performs a local HTTP-client and JSON-LD parser preflight. `check` additionally performs live store-search canaries. HTTP errors, access restrictions, parser-zero-card warnings, genuine no-match results and out-of-stock states are not collapsed into one zero count.
- **Partner feeds:** CSV and XML feed rows can be imported without scraping a partner's website.
- **Reports:** an XLSX workbook and a lightweight HTML morning briefing are generated locally.

## Requirements

- Windows, Linux or macOS.
- No Python, browser runtime, virtual environment or third-party Go modules.
- No Go installation is required to run a prebuilt binary. Go 1.23+ is required only to build from source.

## Quick start

```bash
# 1. Create a workspace
pricewatch init

# 2. Add real stores: copy an example manifest into config/stores/
#    Then edit its domain, search_template, country, and enabled: true.

# 3. Put the client's product master in data/products.csv or pass an XLSX file.
pricewatch import-products --file "Cenas 2026.xlsx"

# 4. The pre-seeded Latvia manifests include Salidzini as an aggregator.
#    Run the optional domain-suggestion scan separately if you want more leads.
pricewatch aggregators
# Review reports/store-suggestions.csv before adding any suggested domain.

# 5. Check every enabled store before discovery.
pricewatch check

# 6. Discover exact product URLs once.
pricewatch discover

# 7. Review any ambiguous listings, then confirm or reject them.
pricewatch confirm --sku 406Z --store shop.example.lv --url https://shop.example.lv/example-product
pricewatch reject --sku 406Z --store shop.example.lv --url https://shop.example.lv/wrong-variant --reason "406C is not 406Z"

# 8. Daily/weekly run: recheck the verified URL book only.
pricewatch track

# 9. Generate the Excel workbook and morning briefing.
pricewatch report
```

The generated `data/products.csv` is a headers-only template, not a loaded product catalogue. `examples/products.sample.csv` contains one clearly fictional/demo row for testing only. Import the client master explicitly. When an XLSX master is supplied, the importer detects the product table and combines merged two-row column headings. For `4.cena`, it keeps both net and VAT-inclusive values; the VAT-inclusive value is used as the default retail comparison when available.

## Product master format

CSV and XLSX are supported. XLSX import scans the workbook for a likely product table. The selected table should have a SKU/article-code column and a product title/name column. The recommended column set is:

| Column | Purpose |
|---|---|
| `sku` | Manufacturer SKU; required and unique |
| `brand` | Brand or manufacturer name |
| `family` | Product family, e.g. ZV45 |
| `base_code` | Variant-defining base code, e.g. 406Z |
| `ean` | EAN/GTIN, strongest exact-match signal |
| `title` | Master product title; required |
| `category` | Product type, e.g. iemontējamā slēdzene |
| `language` | `lv`, `lt` or `et` (informational) |
| `finish` | zinc, chrome, white, brown, etc. |
| `cylinder` | CMH, CMP or bez cil.meh. |
| `backset` | e.g. `45/72`, `55/72`, `55/55` |
| `kit_scope` | e.g. `lock_only` or `kit` |
| `reference_price` | Optional additional reference |
| `mfr_price` | Manufacturer website/master price |
| `price_4` | The `4.cena` comparison price (generic single-column fallback) |
| `price_4_net` / `price_4_gross` | Optional VAT-exclusive and VAT-inclusive values |
| `price_5_net` / `price_5_gross` | Optional corresponding `5.cena` values |

Common Latvian, Lithuanian and Estonian headers such as `MFR SKU`, `artikuls`, `prekes_kodas`, `tootekood`, `nosaukums`, `4.cena`, `4.cena ar PVN 21%`, `4.cena bez PVN`, `MFR cena` and `manufacturer_price` are normalized during import. Latvian decimal commas are accepted in quoted CSV fields. If the original XLSX layout is unusual, export the relevant master-data sheet as CSV using the recommended headers.

## Store manifests

One YAML file equals one retailer or aggregator. Copy the appropriate file from `examples/stores/` into `config/stores/`. The `examples/stores/` directory contains the ten Latvia routes supplied and live-checked by the client. They are enabled in the example set; run `check` on the deployment network before relying on them.

Example:

```yaml
name: Example WooCommerce retailer
domain: shop.example.lv
engine: woocommerce
search_template: "https://shop.example.lv/?s={query}&post_type=product"
country: LV
channel: web
enabled: true
delay_ms: 1800
```

Template variables:

- `{query}`: URL-escaped discovery term.
- `{sku}`: manufacturer SKU.
- `{ean}`: EAN/GTIN.
- `{brand}`: brand name.
- `{domain}`: configured hostname.

`search_template` is optional for the six named engines. If omitted, PriceWatch uses a conventional route for that platform. Explicit templates override the default. `extra_queries` is a comma-separated list of additional discovery terms; it is used for MFR's family-name search coverage. `bulk_template` records a known bulk endpoint for a store, but bulk pagination/import is not yet implemented. Every enabled route must pass a live canary check from the deployment machine before production discovery.

Supported `engine` values: `woocommerce`, `opencart`, `magento2`, `prestashop`, `shopify`, `bitrix`, `generic`, `aggregator`, and `feed`.

## Latvia starter manifests

The following routes are configured from the client's live LV runs:

| Store | Engine / endpoint | Notes |
|---|---|---|
| `mfr.lv` | WooCommerce Store API | Variable-product price ranges; additional family queries; bulk URL recorded (bulk importer not yet implemented). |
| `vairema.lv` | WooCommerce Store API | Search API; client reported 1,554 products in bulk catalogue. |
| `helmand.lv` | Shopify Suggest JSON | Uses `/search/suggest.json`, not `/products.json`; 250 ms spacing. |
| `salidzini.lv` | Aggregator HTML | HTML entity decoding applied to outbound links. |
| `kursi.lv` | Magento 2 HTML | Conservative 2.5 s spacing due to intermittent 403. |
| `prof.lv` | Magento 2 HTML | 1.2 s spacing to stay above the observed 1 s minimum. |
| `buvdarbiem.lv` | OpenCart HTML | Verified product search route. |
| `sledzenes.lv` | OpenCart HTML | Verified product search route. |
| `eurolocks.lv` | OpenCart HTML | Verified product search route. |
| `hermestt.lv` | 1C-Bitrix HTML | Uses `/catalog/?q=`; `/lv/search/?q=` returned 404. |

The current JSON API parser handles WooCommerce Store API minor-unit prices and variable-product `prices.price_range` values. A blank parent SKU remains blank and must be matched using title/family/base-code evidence or human review. HTML fallback is still generic and may need store-specific selectors if a search page returns zero parsed cards.

## Commands

| Command | Purpose |
|---|---|
| `init` | Create folders and starter files |
| `import-products` | Import product master from CSV/XLSX |
| `check` | Check HTTP access, parser operation and each enabled store's search page |
| `discover [--sku SKU]` | Search products, score matches and build the verified URL book |
| `confirm` | Confirm a candidate URL and remember the decision |
| `reject` | Remember that a candidate URL is the wrong variant |
| `track [--sku SKU]` | Recheck only verified URLs |
| `import-feed` | Import partner CSV/XML feed data |
| `aggregators` | Extract possible retailer domains from aggregator search results |
| `report` | Generate XLSX and HTML reports |
| `status` | Show local ledger and manifest counts |

`discover` produces `reports/discovery-review.csv` for candidates that need a human decision. Exact EAN or base-code matches can be placed in the verified URL book automatically, unless a conflicting physical-spec mismatch is detected. Candidates that do not clear the conservative match threshold remain in the review CSV. Confirm or reject those explicitly before relying on them.

`reject` stores a negative decision for the exact `(SKU, store, URL)` tuple. A later discovery run ignores that exact listing. A changed URL is treated as a new candidate and should be reviewed again.

## Partner feeds

CSV feed headers: `sku` (or `ean`), `url`, `title`, `price`, `currency`, `availability`.

XML feeds can use `<item>` or `<product>` records with equivalent child fields. Imported feed observations are marked `partner_feed`. Re-import the partner feed on its agreed cadence to refresh those rows; the `track` command skips feed-only records rather than pretending an exported feed is a website endpoint.

Example:

```bash
pricewatch import-feed --file partner-feed.csv --store "Partner feed A" --country LV
```

## Matching logic

The matcher uses deterministic signals, not an LLM:

1. Exact EAN/GTIN is the strongest signal; conflicting EANs are a hard rejection when both sides provide one.
2. Exact manufacturer SKU, followed by exact full base code. Suffixes are significant: `406C`, `406C-35802/2` and `406Z` are distinct.
3. Family and brand.
4. Backset/centre (`45/72`, `55/72`, etc.).
5. Cylinder configuration (`CMH`, `CMP`, no cylinder).
6. Finish and kit scope as lower-weight tie-breakers.
7. Cross-language product-type synonyms for Latvian, Lithuanian and Estonian lock terminology.

The matcher is deliberately conservative. Ambiguous candidates go to the review CSV instead of being silently promoted to verified URLs. Human confirmation and rejection are stored in the local JSONL event ledger.

## Outcome classifications

- `genuine_zero`: retailer search endpoint responded successfully, but no matching SKU was found in that discovery pass.
- `broken_url`: product/search URL returned 404 or a 5xx response.
- `parser_zero_cards`: the page loaded but the parser could not identify a product card or expected product identity.
- `variant_mismatch`: product cards were parsed, but all candidate variants failed strict SKU/EAN/base-code or physical-spec checks.
- `access_restricted`: 401, 403 or 429; the application records the state and does not retry aggressively.
- `genuine_zero_stock`: product page was recognized and reported out-of-stock.
- `price_missing`: product page was recognized but no usable price was extracted.

`check` also reports an enabled store that returns a non-empty search page but zero parsed product cards. This can be an ordinary no-results page, a search-path change, or a parser gap; inspect it rather than treating it as proof of a broken shop.

## Reports and local data

`pricewatch report` creates:

- `reports/baltic-pricewatch-YYYYMMDD-HHMMSS.xlsx`: Morning Brief, Latest Prices, History, Alerts and Product Master sheets.
- `reports/morning-briefing-YYYYMMDD-HHMMSS.html`: three high-level cards for undercuts, website drift and market moves.

The local event ledger is stored at `data/pricewatch.jsonl` by default. It remains local and can be backed up as a single file alongside the product master and manifests. Each observation is appended rather than rewriting the full history file. The report's undercut/drift counts depend on reference prices imported into the product master.

## Building a single binary

From the repository root:

```bash
go test ./...
go build -trimpath -ldflags="-s -w" -o pricewatch ./cmd/pricewatch
```

Windows build from Linux/macOS:

```bash
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o pricewatch.exe ./cmd/pricewatch
```

Linux x86-64 build:

```bash
GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o pricewatch-linux ./cmd/pricewatch
```

The project uses only the Go standard library, so it can build offline with Go 1.23+. Binary size depends on target platform and build flags; the project does not guarantee a 15 MB binary.

## Scheduling

Use Windows Task Scheduler, cron or systemd to run `pricewatch track` and `pricewatch report` on a daily or weekly cadence. A suspended or powered-off laptop cannot run scheduled work; configure the host OS to wake the machine if that is required. Automatic email delivery is not configured in this first release; the workbook and HTML briefing are written locally.

## Responsible operation

- Monitor public product pages only, and respect each retailer's terms, `robots.txt`, rate limits and access controls.
- Set a contactable User-Agent and a conservative `delay_ms` per store.
- Do not bypass CAPTCHAs, authentication, bot protection or rate limits. A 403/429 is a stop signal, not an invitation to rotate identities.
- Prefer partner feeds where a retailer offers them.
- Do not use this tool to place orders or interact with customer accounts.

## Current limitations

This version gives you the configurable core and an end-to-end local workflow. Its persistence backend is an append-only JSONL journal rather than SQLite, chosen to keep the build completely dependency-free. The journal supports a single-user office workflow and can be backed up as one file, but SQLite should replace it before very large catalogues or concurrent multi-user deployments. It does **not** yet include a browser automation plugin, autonomous retailer-domain onboarding, guaranteed compatibility with every customized store, a GUI review queue, expiring/disk-backed HTTP caching, scheduled email, or an installer. Aggregator scans search brand, family, base-code, SKU and EAN terms and are suggestion-only: they do not prove that a discovered domain is a retailer or that it carries the SKU. Add and verify a suggested store manifest before tracking it. These are sensible next increments after the client-specific catalogue and first batch of real stores are tested.

## License

MIT. See [LICENSE](LICENSE).
