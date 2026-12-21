## ADDED Requirements

### Requirement: Hide comparison paths without changing coverage
Compare SHALL apply each library's display rules to original paths in file lists, folder summaries and candidate lists before paging. Matching, findings, coverage, overall totals and warnings SHALL remain unchanged and the interface SHALL distinguish filtered results from overall totals.

#### Scenario: Only destination copy hidden
- **WHEN** Photos/a.jpg is covered only by Documents/a.jpg on the destination and Documents/* is hidden there
- **THEN** the source remains covered, the candidate path is hidden and the report indicates hidden evidence

#### Scenario: Hide every missing path
- **WHEN** all missing rows match active rules
- **THEN** the filtered list explains the empty view and the original missing total remains visible

#### Scenario: Reverse comparison
- **WHEN** the comparison is reversed with a rule for library A
- **THEN** the rule stays with A regardless of side and leaves equally named paths in B visible
