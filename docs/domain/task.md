# Task

Imperative work in workstation provisioning that changes machine state beyond
installing an application. It answers "what work does provisioning do besides
installing applications?"

## Properties

| Term | Question it answers |
| --- | --- |
| Name | What do we call this task? |
| Target | What value should hold? |
| Guard | How do we know it is already applied? |

## Capabilities

| Term | Question it answers |
| --- | --- |
| Apply | Make the target hold? |
| Guard | Does the target hold right now? |

`Guard` is read-only: it describes whether the target holds without applying
the task.

## Values

| Term | Meaning |
| --- | --- |
| Guard result | PRESENT when the target holds, MISSING when it does not, or NOT VERIFIABLE when the command needed to check is absent here. |

An observation combines a guard result with its conformance role; see
[Observation](observation.md) for that value object.
