## ADDED Requirements

### Requirement: Canonically equivalent filenames
Comparisons SHALL use case-sensitive NFC equivalence for valid Unicode paths and filenames while retaining exact original bytes and preserving invalid UTF-8 bytewise. Normalization MUST NOT collapse observations, overstate copy coverage or override stronger evidence.

#### Scenario: Equivalent spellings
- **WHEN** two otherwise identical verified paths differ only by composed versus decomposed accent encoding
- **THEN** exact structure matches in either direction and each original path remains available

#### Scenario: Ambiguous normalized path
- **WHEN** multiple distinct entries in one snapshot normalize to the same path
- **THEN** retain all entries, prefer unambiguous raw matches and report unresolved ambiguity instead of inventing a structural match

#### Scenario: Case or digest difference
- **WHEN** names differ in case or stronger digests conflict
- **THEN** case remains significant and conflicting content cannot become verified or probable through normalization
