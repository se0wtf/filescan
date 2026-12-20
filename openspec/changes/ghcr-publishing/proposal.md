# M13 · Publish FileScan containers

Approved by the owner after Q107–Q109. Q107 selects public GHCR visibility, Q108 accepts exact version tags and latest on main, and Q109 accepts the Compose and environment examples.

## Why
NAS operators should be able to pull a tested server image and configure it without building a local archive.

## What Changes
- Publish Linux AMD64 and ARM64 images to ghcr.io/se0wtf/filescan on successful main and tag pushes.
- Add a pull-based Compose example, a documented environment template and an installation guide. Preserve the existing local build and archive workflow.

## Capabilities
### New Capabilities
- `container-distribution` covers publishing and deployment examples.

### Modified Capabilities
None.

## Impact
GitHub Actions, packaging, synthetic tests and documentation only. Public distribution is required. No application changes or automatic deployment.
