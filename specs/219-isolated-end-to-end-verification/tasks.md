# tasks.md - `219-isolated-end-to-end-verification`

| ID | Done | Task | Depends on | Type | Verification |
|---|---|---|---|---|---|
| 1 | [x] | Add spec.md, plan.md, tasks.md and ADR 0033 for the isolated e2e verification decision | - | Manual | Files follow repo templates; ADR uses MADR skeleton |
| 2 | [x] | Record the decision in `docs/decisions/0033-end-to-end-verification-tier.md`, status `accepted` (decision-only, no issue/session references) | 1 | Manual | ADR read-back confirms chosen option and considered options; body has no issue/PR/session references or implementation mechanics |
| 3 | [x] | Split `tests/test.sh` into `static-test.sh` (static checks body) and `e2e-test.sh` (VM phase body), with `test.sh` as thin facade preserving the static-before-VM gate | 2 | Manual | `test.sh --vm` still runs static then e2e; `compose.yml` and `scripts/dev.sh` unchanged; no caller changes |
| 4 | [ ] | Verify all provision packages install or skip on Ubuntu 26.04 via Multipass | 3 | Automated | `multipass launch 26.04`, then `apt-cache policy` for each package name in `provision/` |
| 5 | [ ] | Run the full gate (`bash scripts/dev.sh check`) to confirm no regression | 2, 3 | Manual | Compose static gate passes; no check skipped or weakened |
| 6 | [ ] | Run Multipass e2e (`tests/test.sh --vm`) to confirm the baseline still works | 4, 5 | Automated | `--vm` passes; install + post-install phases complete; records collected |

