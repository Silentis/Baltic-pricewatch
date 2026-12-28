# Verified Latvia store manifests

These ten manifests are populated from client-supplied live LV endpoint checks. Copy the YAML files you intend to use into `config/stores/`, then run `pricewatch check` from the deployment network before discovery.

The manifests intentionally use conservative per-host delays. Do not reduce them to increase throughput. A 403 or 429 is an access restriction; stop and investigate rather than retrying aggressively.

`bulk_template` records the known WooCommerce pagination endpoint for MFR and Vairema. The current CLI does not yet implement bulk catalogue pagination/import. `extra_queries` currently adds the MFR lock-family terms to normal discovery.
