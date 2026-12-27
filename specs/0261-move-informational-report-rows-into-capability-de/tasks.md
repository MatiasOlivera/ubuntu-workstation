# tasks.md - `0261-move-informational-report-rows-into-capability-de`

| ID | Done | Task | Depends on | Type | Verification |
| --- | --- | --- | --- | --- | --- |
| 1 | [x] | Update report tests and golden fixtures for removing the manual-steps row while retaining capability informational observations. | - | Automated | `GOCACHE=/tmp/uw-go-cache-0261 go test ./workstation/internal/report` |
| 2 | [x] | Remove the manual-steps row and fixed count increment from report generation. | 1 | Automated | `GOCACHE=/tmp/uw-go-cache-0261 go test ./workstation/internal/report ./workstation/internal/manifest` |
| 3 | [x] | Run the full verification gate and fresh-VM check. | 2 | Manual | `tests/test.sh --vm` |
