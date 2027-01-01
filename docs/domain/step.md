# Step

One declared unit of work that the Install process performs to converge the
machine toward the definition. A step invokes one capability on an Application,
Package, Repository or Task.

## Properties

| Term | Question it answers |
| --- | --- |
| Name | What do we call it? |
| Outcome | Did the work complete, fail, fail advisory, or get skipped as already complete? |

## Relationships

| Term | Question it answers |
| --- | --- |
| Capability | Which capability does the step invoke? |
| Dependencies | Which steps must finish before this one? |
| Install method | How does the capability's work get onto the machine? |
| Wave | Which set of independent steps does it belong to? |

A step's install method determines which shared machine facility, if any, admits
only one install at a time. That facility is a consequence of the method, not a
second fact declared on the step.
