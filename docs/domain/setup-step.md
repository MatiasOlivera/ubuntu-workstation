# Setup step

An imperative step in a setup phase that changes machine state other than
installing an application. It answers "what extra work does setup do besides
installing applications?"

## Properties

| Term | Question it answers |
| --- | --- |
| Name | What do we call this step? |
| Target | What value should hold? |
| Guard | How do we know it is already applied? |

## Capabilities

| Term | Question it answers |
| --- | --- |
| Apply | Make the target hold? |
| Guard | Does the target hold right now? |

`Guard` is read-only: it reports the state of the target without applying the
step. Reporting uses it to show whether the applied configuration still matches
what setup defines.

## Values

| Term | Meaning |
| --- | --- |
| Guard result | PRESENT when the target holds, MISSING when it does not, or NOT VERIFIABLE when the command needed to check is absent here. |
