# Repository

A configured source of packages that applications are installed from.

## Properties

Each property is a fact that makes up the desired state.

| Term | Question it answers |
| --- | --- |
| Name | What do we call it? |
| Source | Where is it published? |
| Trust material | How do we know its packages are authentic? |

## Capabilities

| Term | Question it answers |
| --- | --- |
| Register | Make the source available for installs? |

`Register` is idempotent: registering an already-configured repository leaves
it as it is.
