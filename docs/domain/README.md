# Domain

One file per model, so a reader can find a concept without scanning a single
long glossary. A term is added once its name is settled; only settled terms
appear. The code owns what a term does, these files own what we call it.

- [Application](application.md) — software the workstation definition manages
- [Repository](repository.md) — a configured package source shared by applications
- [Setup step](setup-step.md) — imperative setup work outside installing an application
- [Artifact](artifact.md) — a concrete downloadable file
- [Checksums file](checksums-file.md) — a file holding expected digests
- [Integrity](integrity.md) — evidence that an artifact's bytes are authentic
- [Metadata](metadata.md) — the description fetched before an artifact, with its three forms

## Relationships

How the domain models relate to each other, and how many of each are involved.
This documents the model, not its future implementation.

```mermaid
flowchart LR
    App[Application] -->|has many| Artifact[Artifact]
    Artifact -->|has one| Integrity[Integrity]
    CF[Checksums file] -->|serves many| Artifact
    Artifact -->|uses zero or one| CF
    CF -->|Resolve digest supplies| Integrity
    Meta[Metadata] -->|Resolve artifact supplies| Artifact
    Repo[Repository] -->|serves many| App
    Proc[Install process] -->|installs| App
    Proc -->|runs| Step[Setup step]
```

The three metadata forms are documented in [Metadata](metadata.md#forms); the
diagram shows the family only.

### Cardinality

| Relationship | Cardinality |
| --- | --- |
| Application → Artifact | one to many over time (per version and architecture) |
| Repository → Application | one source can serve many applications |
| Application → Repository | zero or more sources used per application |
| Artifact → Integrity | one to one |
| Artifact → Checksums file | zero or one used per artifact |
| Checksums file → Artifact | one file can serve many artifacts |
| Checksums file → Integrity | `Resolve digest` supplies the digest Integrity holds |
| Metadata → Artifact | `Resolve artifact` supplies one artifact per application and architecture |
| Metadata → forms | GitHub release, Homebrew formula, Publisher manifest |
| Publisher manifest → GitHub release | fallback when the manifest carries no integrity material |
| Install process → Application | installs it |
| Install process → Setup step | runs it |

The checksums-file relationship is asymmetric: an artifact may take its digest
from a companion file, but a single published file can hold digests for several
artifacts. `Resolve digest` is what turns one line of that file into the digest
value Integrity holds.
