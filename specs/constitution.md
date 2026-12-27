# Constitution

## Goal

Rebuild a fresh Ubuntu machine—or converge an already-installed Ubuntu
machine—into the owner's workstation from a defined source. A reinstall has so far meant rebuilding the workstation by hand, so the
outcome depends on what the owner remembers to do. This project makes the
rebuild deliberate: the source can be reviewed before it is trusted, and the
result is repeatable rather than improvised.

The owner has reinstalled Ubuntu several times over the years and rebuilt the
workstation from scratch each time. This is not a frequent event: the point is
to be prepared for the next reinstall with an automated, reproducible and
faster rebuild instead of doing it by hand. A reinstall is uncertain in timing
but certain in effort, so the work is done now while there is no pressure.

Here, the defined source means a reviewable description of the apps, tools and
configuration the owner wants on the machine.

## Constraints

### Hard

- Rerun-safe convergence: an already-set-up machine is left alone on rerun.
- One source of truth per environment fact.

### Preferred

- A downloaded package or app artifact has its integrity checked before
  installation proceeds.

### Out of scope

- Other people's environments.
- OS release upgrades.

## Team

Owner and sole decider: **Matías Olivera**. No team.

## Definition of done

- A fresh or already-installed Ubuntu machine ends up in the defined
  workstation state, observable through reports.

## High-level design

- **What it does:** defines the desired workstation and converges a fresh or
  already-installed Ubuntu machine to that definition.
- **For whom:** the owner's Ubuntu machines.
- **Boundary:** the out-of-scope list above.

## Trade-offs

None found.
