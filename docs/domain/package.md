# Package

A unit of software that can be installed to satisfy a dependency.

## Properties

Each property is a fact that makes up the desired state.

| Term | Question it answers |
| --- | --- |
| Name | What do we call it? |
| Install method | How does it get onto the machine? |

A package is a dependency target, not a dependency itself. A dependency is the
relationship that makes one application, repository or task rely on a package
or on another application. The same package can satisfy many dependencies.
