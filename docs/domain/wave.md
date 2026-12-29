# Wave

A set of Steps in the Install process with no dependency between them.

## Properties

| Term | Question it answers |
| --- | --- |
| Steps | Which declared units of work have no dependency on one another? |
| Serialized resources | Which shared machine facilities limit how many of those steps can proceed together? |

## Values

| Term | Meaning |
| --- | --- |
| Serialized resource | A shared machine facility that admits one install at a time, determined by the install method of the steps' capabilities. |

A wave ends at the first step that depends on earlier work. Steps in one wave may
overlap while their individual outcomes, failure reporting and observability
records remain attributable to each step.
