# Implementation status

This repository is the public source handoff for Baltic PriceWatch v0.1.0.

The application source and local release archives were built and tested in the development workspace. The initial local smoke tests covered initialization, import, canary, status, report generation and a mock retailer discovery-to-tracking flow.

Before production use:
- Import the client's actual Cenas 2026 workbook.
- Configure real retailer manifests and run canaries individually.
- Review ambiguous discovery candidates and confirm URLs.
- Validate price extraction and VAT semantics against retailer pages.
- Back up the local JSONL ledger and product master.

Known design limitation: local persistence is JSONL, not SQLite. The first release is single-user/local-first. Retailer integrations are configurable adapters, not blanket guarantees for every customized storefront.
