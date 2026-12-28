# tasks.md - `0206-make-installation-resumable-from-the-last-successful-step`

| ID  | Done | Task | Depends on | Type      | Verification |
| --- | ---- | ---- | ---------- | --------- | ------------ |
| 1   | [x]  | Declare a pure-Go SQLite driver in `go.mod`/`go.sum` and make its module available offline to the declared test and release images | -          | Automated | `bash tests/go-test.sh` passes; offline `go build -o /dev/null ./workstation/cmd/uw` passes with no C compiler in the image |
| 2   | [x]  | Write red, table-driven Go tests in `workstation/internal/phase/phase_test.go` for fresh install, resume after failure, converged rerun, OS-instance scope change, reset, advisory failure, storage unavailable, `report` always running and `register_flathub` side effect | 1          | Automated | `go test ./workstation/internal/phase` fails only on the absent resume behavior |
| 3   | [x]  | Implement the 4-table SQLite progress store (`phase`, `step`, `phase_run`, `step_result`) and wire it into `phase.Run` with OS-instance scope, per-step skip and completion recording, and warn-and-continue on store errors | 2          | Automated | `go test ./workstation/internal/phase` passes all new and existing tests |
| 4   | [x]  | Update `specs/constitution.md`, `AGENTS.md`, `README.md` and `docs/development-direction.md` for the convergence scope and data-store decision (ADR 0039, ADR 0040) | 3          | Manual    | Live scope text matches the approved spec; `docs/development-direction.md` points at ADR 0039 |
| 5   | [x]  | Run the full test gate and self-review every acceptance scenario in `spec.md` | 4          | Automated | Full gate green via `tests/test.sh` (including Docker isolation and Multipass e2e); every scenario checked against observed behavior |
