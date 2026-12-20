# Acceptance

1. Synthetic event tests cover main, stale main, v1.2.3, a prerelease, invalid tags, latest, deletions, PRs and unrelated refs. Failed Linux tests prevent publication.
2. Both Linux platforms build from the expected revision. Verify anonymous pulls after enabling public visibility, manifest platforms and published tags after the first authorized main or tag run. Keep registry writes out of local tests.
3. Validate Compose with defaults plus a synthetic source, a pinned version and custom settings. Missing source fails. Run a local image, check health, read-only source integrity, non-root identity and catalog persistence across recreation.
4. Every supported FileScan environment variable has a documented scope and default. Test retention with and without an override. Verify that optional S3 settings and client credentials are absent from the default service.
