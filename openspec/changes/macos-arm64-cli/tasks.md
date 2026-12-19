## 1. Platform boundary
- [ ] 1.1 Add client parity and Linux regression tests, then separate platform and service dependencies (A1).
- [ ] 1.2 Implement Darwin root validation, read-only traversal, stream guards, locking, hashing, progress and benchmark support against generated fixtures (A2).

## 2. NAS and identity
- [ ] 2.1 Test and migrate local registration state and NAS alternate roots with backup and recovery coverage (A6, A8).
- [ ] 2.2 Implement authenticated listing, scope review and idempotent root authorization with rejection tests (A3).
- [ ] 2.3 Implement link, remote listing, local filter persistence and offline cross-client delivery (A4).
- [ ] 2.4 Add interactive prevention and future-only reassignment, preserving prior history and queued inventories (A5, A6).

## 3. Comparison
- [ ] 3.1 Test Unicode equivalence and collisions, then apply indexed comparison keys consistently without changing stored names (A7).

## 4. Release
- [ ] 4.1 Add native Apple Silicon CI, cross-platform inventory exchange, archive and first-launch instructions (A1–A4).
- [ ] 4.2 Document linking, upgrade order, credential scope, failure recovery and verification results. Run the full acceptance matrix and report limitations (A1–A8).
