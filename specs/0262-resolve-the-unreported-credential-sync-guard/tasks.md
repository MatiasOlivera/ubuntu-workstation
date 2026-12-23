# tasks.md - `0262-resolve-the-unreported-credential-sync-guard`

| ID | Done | Task | Depends on | Type | Verification |
| --- | --- | --- | --- | --- | --- |
| 1 | [x] | Add failing unit tests for observation outcomes and conformance roles, including role validation. | - | Automated | `workstation/internal/task/task_test.go` |
| 2 | [x] | Implement the observation value object and document its domain meaning. | 1 | Automated | `workstation/internal/task/task_test.go`; review `docs/domain/observation.md` |
| 3 | [x] | Add report behavior tests for informational PRESENT, MISSING, and NOT VERIFIABLE rows and verdict exclusion. | 2 | Automated | `workstation/internal/report/report_test.go` and report golden fixtures |
| 4 | [x] | Declare credential sync informational and render role-aware report rows without scoring informational outcomes. | 3 | Automated | `workstation/internal/report/report_test.go`; `workstation/internal/capability/registry_test.go` |
| 5 | [x] | Run focused checks and the full verification gate, including the fresh-VM check; review the change against the acceptance scenarios. | 4 | Automated | Repository verification gate and manual acceptance review |
