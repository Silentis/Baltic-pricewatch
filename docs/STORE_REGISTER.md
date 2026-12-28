# Baltic PriceWatch store register

This register consolidates the 34 selected stores shown in the client's 2026-12-28 screenshot. Ten stores have live route details supplied by the client. The other 24 are selected FastHTTP integrations; exact routes and platform types were not included in the supplied evidence and are not guessed.

## Latvia (25)
| Store | Integration / route status |
|---|---|
| mfr.lv | WooCommerce Store API; bulk + search routes supplied; 200 OK |
| kursi.lv | Magento 2 HTML; search route supplied; rate-sensitive/intermittent 403 |
| zum.lv | Existing FastHTTP list; route/platform not documented |
| sledzenes.lv | OpenCart HTML; search route supplied; 200 OK |
| sbunpartneri.lv | Existing FastHTTP list; route/platform not documented |
| helmand.lv | Shopify Suggest JSON; search route supplied; 200 OK; ~250 ms spacing |
| arbowindows.lv | Existing FastHTTP list; route/platform not documented |
| online.depo.lv | Existing FastHTTP list; route/platform not documented |
| 220.lv | Existing FastHTTP list; route/platform not documented |
| salidzini.lv | Aggregator HTML; search route supplied; 200 OK |
| kruza.lv | Existing FastHTTP list; route/platform not documented |
| diana.lv | Existing FastHTTP list; route/platform not documented |
| eurolocks.lv | OpenCart HTML; search route supplied; 200 OK |
| hermestt.lv | 1C-Bitrix HTML; /catalog/?q= supplied; 200 OK |
| ksenukai.lv | Existing FastHTTP list; route/platform not documented |
| buvniecibas-abc.lv | Existing FastHTTP list; route/platform not documented |
| fermeris.lv | Existing FastHTTP list; route/platform not documented |
| ceno.lv | Existing FastHTTP list; route/platform not documented |
| prof.lv | Magento 2 HTML; search route supplied; 200 OK; >=1 s spacing |
| buvserviss.lv | Existing FastHTTP list; route/platform not documented |
| buvdarbiem.lv | OpenCart HTML; search route supplied; 200 OK |
| vairema.lv | WooCommerce Store API; bulk + search routes supplied; 200 OK |
| ripointinternational.lv | Existing FastHTTP list; route/platform not documented |
| 1a.lv | Existing FastHTTP list; route/platform not documented |
| rokturis.lv | Existing FastHTTP list; route/platform not documented |

## Lithuania (5)
| Store | Integration / route status |
|---|---|
| lytagra.lt | Existing FastHTTP list; route/platform not documented |
| senukai.lt | Existing FastHTTP list; route/platform not documented |
| jarosprekyba.lt | Existing FastHTTP list; route/platform not documented |
| ermitazas.lt | Existing FastHTTP list; route/platform not documented |
| arlangawood.lt | Existing FastHTTP list; route/platform not documented |

## Estonia (4)
| Store | Integration / route status |
|---|---|
| bauhof.ee | Existing FastHTTP list; route/platform not documented |
| valnes.ee | Existing FastHTTP list; route/platform not documented |
| fiskostar.ee | Existing FastHTTP list; route/platform not documented |
| k-rauta.ee | Existing FastHTTP list; route/platform not documented |

## Client-supplied verified routes

- mfr.lv bulk: `https://mfr.lv/wp-json/wc/store/v1/products?per_page=100&page={page}`
- mfr.lv search: `https://mfr.lv/wp-json/wc/store/v1/products?search={q}&per_page=20`
- vairema.lv bulk: `https://vairema.lv/wp-json/wc/store/v1/products?per_page=100&page={page}`
- vairema.lv search: `https://vairema.lv/wp-json/wc/store/v1/products?search={q}&per_page=20`
- helmand.lv search: `https://www.helmand.lv/search/suggest.json?q={q}&resources[type]=product&resources[limit]=15`
- salidzini.lv search: `https://www.salidzini.lv/cena?q={q}`
- kursi.lv search: `https://www.kursi.lv/lv/catalogsearch/result/?q={q}`
- prof.lv search: `https://prof.lv/lv/catalogsearch/result/?q={q}`
- buvdarbiem.lv search: `https://www.buvdarbiem.lv/index.php?route=product/search&search={q}`
- sledzenes.lv search: `https://sledzenes.lv/index.php?route=product/search&search={q}`
- eurolocks.lv search: `https://eurolocks.lv/index.php?route=product/search&search={q}`
- hermestt.lv search: `https://www.hermestt.lv/catalog/?q={q}`

## Scope

Selected is not synonymous with live-verified. Only ten of the 34 stores have concrete route details in the project context. The other 24 still need request routes, response shape, extraction rules, and rate limits recorded before they can be marked operational. Respect 403/429 responses; do not bypass access controls.