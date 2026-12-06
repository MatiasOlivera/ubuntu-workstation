# Application

A piece of software the workstation definition manages.

## Properties

Each property is a fact that makes up the desired state.

| Term | Question it answers |
| --- | --- |
| Name | What do we call it? |
| Install method | How does it get onto the machine? |
| Source | Where do its artifacts come from? |
| Target version | Which version do we want? |
| Install location | Where does it land on disk? |
| Version command | How do we read the installed version? |

## Capabilities

Each capability is something we ask the application to do.

| Term | Question it answers |
| --- | --- |
| Install | Make the desired state true? |
| Version | What is the installed version right now? |

## Values

| Term | Meaning |
| --- | --- |
| Current version | The value `Version` returns, or MISSING when the application is absent. |
