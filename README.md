# FileScan

FileScan is a planned read-only inventory for a NAS, external drives, network storage and S3-compatible backups. It answers two questions. Where was a file last seen? Which contents are still missing from a selected collection of backups?

For example, a photo renamed during migration can have a verified match. A file with the same name and size on a network drive provides weaker evidence. A changed file at the expected path can coexist with a verified copy elsewhere.

## Review the V1 draft

Discovery is complete. The V1 draft is ready for owner review. OpenSpec is the canonical source of requirements. Implementation awaits explicit owner approval.

1. Read the [proposal and capability scenarios](openspec/changes/filescan-v1/proposal.md) for scope.
2. Check the [discovery record for Q1–Q88](openspec/changes/filescan-v1/discovery.md) against the original decisions.
3. Review the [technical design and decision records](openspec/changes/filescan-v1/design.md#decision-records).
4. Walk through the [generated three-library acceptance test](openspec/changes/filescan-v1/acceptance.md) and [implementation milestones](openspec/changes/filescan-v1/tasks.md).

The [glossary](GLOSSARY.md) distinguishes a scan from its inventory and a retained snapshot. It also defines the evidence behind comparison findings.

## Validate the documentation

Run `openspec validate filescan-v1 --strict` at the repository root. This checks the OpenSpec change structure. Application tests are planned in the acceptance document.
