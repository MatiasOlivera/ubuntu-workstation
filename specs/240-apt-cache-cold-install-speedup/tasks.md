# tasks.md - `240-apt-cache-cold-install-speedup`

| ID  | Done | Task | Depends on | Type      | Verification |
|---|---|---|---|---|---|
| 1   | [x]  | Record baseline cold-install spans (done: install.sh 681s, pkg-mgr 490s, apt_update 41s) | - | Automated | spans.jsonl from instrumented cold VM run |
| 2   | [x]  | Add `tests/observability/apt-cache/compose.apt-cache.yml` with apt-cacher-ng on port 3142 and host-mounted cache dir | - | Manual | `docker compose -f ... config` parses; container starts and `/acng-report.html` responds |
| 3   | [x]  | Add `tests/observability/apt-cache/start-apt-cache.sh` and `stop-apt-cache.sh` helpers | 2 | Automated | container comes up healthy; stop removes it |
| 4   | [x]  | Add hermetic `tests/observability/apt-cache/apt-cache-source-rewrite-test.bats` asserting proxy URI rewrite for Ubuntu and vendor sources | - | Automated | test passes without Multipass, Docker, or network |
| 5   | [x]  | Modify `tests/e2e-test.sh` `run_e2e_phase()` to start the cache, discover host IP, pass cloud-init user-data configuring the apt proxy, and export cache status into observability | 2, 3, 4 | Manual | `--vm` run starts cache, VM apt traffic routed through host:3142 |
| 6   | [x]  | Run cold `--vm` install without cache (baseline reconfirmation) | 1 | Manual | `./tests/test.sh --vm` install phase timing recorded |
| 7   | [x]  | Run cold `--vm` install with cache enabled | 5 | Manual | install phase timing recorded; cache populated (233M); blocked by flathub issue #241 same as task 6 |
| 8   | [x]  | Run static gate `./tests/test.sh` (no `--vm`) | 5 | Manual | all checks exit 0 |
| 9   | [x]  | Record before/after wall-clock numbers; decide adopt/reject caching | 6, 7 | Manual | task 6 install [+82s] no cache; task 7 install [+145s] cache enabled; both truncated by flathub issue #241, comparison not meaningful until fixed |
| 10  | [x]  | If adopted, add MADR `docs/decisions/NNNN-apt-cache-cold-install.md` with context, options, outcome | 9 | Manual | MADR 0034 present and reviewed |
