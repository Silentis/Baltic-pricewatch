# Release status

The repository currently contains the project documentation, manifest examples, license, Go module declaration, and the HTTP transport compatibility patch.

**The complete application source tree has not yet been published to this repository.** In particular, `cmd/pricewatch` and the remaining `internal/*` packages must be uploaded from the v0.1.0 source archive before the repository can build. Do not tag a release or advertise this repository as a complete source release until that is done.

## Recent additions

- Explicit HTTP/1.1-only transport fallback, disabling automatic HTTP/2 negotiation for compatibility with older reverse proxies.
- Regression test for the transport configuration.
- Disabled starter manifests for the ten retailer/aggregator domains supplied for the project: mfr.lv, vairema.lv, helmand.lv, salidzini.lv, kursi.lv, prof.lv, buvdarbiem.lv, sledzenes.lv, eurolocks.lv and hermestt.lv.

The manifests intentionally omit guessed search routes and remain disabled. Confirm each domain, identify its actual platform/search route, add `search_template`, and pass a live canary before enabling it.

## Release automation

A release workflow should be added only after the complete source tree is present. It should run `go test ./...` and `go vet ./...`, build Windows amd64 and Linux amd64 binaries, and attach both binaries to a GitHub Release on `v*` tags.
