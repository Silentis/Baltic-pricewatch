# Release validation

Validated on 28 December 2026 with Go 1.23.2.

## Automated checks

```sh
go test -count=1 ./...
go vet ./...
```

Both passed for v0.1.0.

## Local end-to-end smoke test

A small local HTTP mock shop (not a public retailer) served a search-results page with
a product link and a product page containing Schema.org JSON-LD. The packaged Linux
binary successfully:

1. initialized a clean workspace and imported a one-product master row;
2. passed its local HTTP/JSON-LD preflight and the store HTTP canary;
3. discovered and verified the exact product URL using SKU/base-code and physical specs;
4. skipped the mapped `(SKU, store)` on a second discovery pass;
5. tracked a €10.00 EUR price from JSON-LD;
6. raised the configured `4.cena` and manufacturer-reference undercut alerts; and
7. generated the XLSX workbook and HTML morning briefing.

The workbook passed ZIP/OOXML container validation. This is a controlled mock-store test,
not a claim that any live retailer or aggregator has been validated.

## Build outputs

- Windows x64: `pricewatch.exe` (PE32+ console executable).
- Linux x64: `pricewatch` (ELF x86-64 executable).
- Both targets are built with `-trimpath -ldflags='-s -w'` and no third-party modules.
