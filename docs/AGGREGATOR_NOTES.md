# Baltic aggregator integration notes

Research snapshot: 28 December 2026. These are integration candidates, not claims
that live scraping has been validated.

## Latvia: Salidzini.lv

Salidzini describes itself as a search engine for online-store prices and documents
searching by product model/name. An experimental manifest is provided at
`examples/salidzini.yaml`, using the public `/cena?q=` URL pattern. It is deliberately
disabled. Run a live canary, inspect the result HTML, and confirm that external shop
links are extracted correctly before enabling it.

Website: https://www.salidzini.lv/
Information: https://www.salidzini.lv/info.php

## Lithuania: Kainos.lt

Kainos.lt is a price-comparison portal and its category tree includes door hardware
and locks. Merchant product-feed onboarding is also documented. It is a good candidate
for a partner feed first; a direct search manifest should be added only after the actual
search request URL and result markup have been inspected.

Website: https://www.kainos.lt/

## Estonia: Hind.ee

Hind.ee is a price-comparison portal whose FAQ describes product data collected from
merchant feeds. Prefer an authorized merchant feed where available. A crawler search
manifest is intentionally not included until a stable public search route and result
markup have been verified.

Website: https://www.hind.ee/
FAQ: https://www.hind.ee/faq

## Operating principle

A public search interface is not automatically permission to crawl it at high volume.
Check the portal's terms and access rules, use conservative per-host delays, and prefer
consenting merchant feeds. A canary confirms that a request and parser work; it does not
confirm legal permission or product-match accuracy.
