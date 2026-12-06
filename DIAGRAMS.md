# Diagrams

Standing architecture diagrams for this repository, per the diagram standard in
the coding-agent standards hub. The System diagram lives here; deeper levels
live beside the scope they depict and get a row below. Verdicts for every scope
live as `[Architecture]` tags in code files and folder `AGENTS.md` files; this
table carries none.

## System

```mermaid
flowchart LR
    Owner([Repository owner]) -->|clone and run| Install["install.sh (Template Method)"]
    Install -->|install steps| Apps["apt, flatpak and snap apps"]
    Install -->|chezmoi apply| Dotfiles["dotfiles/"]
    Install -->|then| Post["post-install.sh (Template Method)"]
    Apps --> Machine["Ubuntu workstation"]
    Dotfiles --> Machine
    Post --> Machine
```

The owner clones the repo and runs `install.sh`; `post-install.sh` finishes the
interactive shell setup afterward.

## Installation process

The target installation flow, described as it should work rather than
transcribed from the current scripts. It shows the command layer, the
already-installed guard, the parallel fetch of the artifact and its integrity
material, and staging before the final replacement. Verification completes
before staging or installation starts.

```mermaid
sequenceDiagram
    participant O as Owner
    participant C as CLI
    participant H as Command handler
    participant R as Resolve
    participant S as Source
    participant F as Artifact
    participant I as Integrity
    participant A as Application
    participant T as Task
    O->>C: request install
    C->>H: dispatch install
    H->>A: Guard: already installed?
    alt already installed
        A-->>H: skip
    else needs installation
        H->>R: resolve metadata
        R->>S: read description
        S-->>R: description
        R-->>H: Artifact and Integrity
        par download artifact
            H->>F: Download
            F-->>H: artifact bytes
        and download integrity material
            H->>I: Download material when needed
            I-->>H: checksum material
        end
        H->>I: Verify
        I-->>H: ok
        H->>A: Stage verified artifact
        A-->>H: staged
        H->>A: Replace final artifact
        H->>T: Guard: already applied?
        T-->>H: no
        H->>T: Apply
    end
    H-->>C: result
    C-->>O: outcome
```

## Registry

| Scope                  | Level     | Type      | Where                                     |
| ---------------------- | --------- | --------- | ----------------------------------------- |
| `.`                    | System    | Context   | this file                                 |
| `docs/domain/`         | Component | Flowchart | `docs/domain/README.md#relationships`     |
| `.`                    | Component | Sequence  | `this file#installation-process`          |
| `tests/`               | Component | Flowchart | `tests/README.md#test-strategy`           |
| `tests/observability/` | Container | Flowchart | `tests/observability/README.md#data-flow` |

## Levels not diagrammed

- **Setup**: `provision/` is one file per app and the phase order is already stated
  in `provision/install.sh`. A diagram would repeat the source.
- **Skills**: `.agents/skills/` is a flat set of manifests discovered by their
  frontmatter `description`; there is no selection flow to draw.
- **Reports and dotfiles**: small, flat scopes with no structure worth showing.
