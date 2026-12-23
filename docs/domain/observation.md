# Observation

A guard observation is a value describing both what a check found and whether
that finding contributes to the workstation's conformance verdict.

## Properties

| Term | Question it answers |
| --- | --- |
| Result | What did the check observe? |
| Conformance role | Does the result contribute to the defined-state verdict? |

## Values

| Term | Meaning |
| --- | --- |
| Result | PRESENT when the target holds, MISSING when it does not, or NOT VERIFIABLE when the check cannot determine the state. |
| Conformance role | CONFORMANCE when the result contributes to the verdict, or INFORMATIONAL when it is visible but does not affect the verdict. |

The result and role are independent: any result can have either role.
Informational observations remain useful to readers without making the defined
state incomplete.
