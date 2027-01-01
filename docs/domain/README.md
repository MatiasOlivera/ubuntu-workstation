# Domain

One file per model, so a reader can find a concept without scanning a single
long glossary. A term is added once its name is settled; only settled terms
appear. The code owns what a term does, these files own what we call it.

- [Application](application.md) — software the workstation definition manages
- [Package](package.md) — an installable unit that satisfies a dependency
- [Repository](repository.md) — a configured package source shared by applications
- [Task](task.md) — imperative work outside installing an application
- [Observation](observation.md) — a guard result and its conformance role
- [Artifact](artifact.md) — a concrete downloadable file
- [Checksums file](checksums-file.md) — a file holding expected digests
- [Integrity](integrity.md) — evidence that an artifact's bytes are authentic
- [Metadata](metadata.md) — the description fetched before an artifact, with its three forms
- [Step](step.md) — one declared unit of work in the Install process
- [Wave](wave.md) — steps with no dependency between them whose work may overlap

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
    App -->|depends on| Pkg[Package]
    App -->|depends on| OtherApp[Application]
    Repo -->|depends on| Pkg
    Step -->|depends on| Pkg
    Proc[Install process] -->|installs| App
    Proc -->|runs| Wave
    Wave -->|contains| Step
    Step -->|depends on| OtherStep[Step]
    Step -->|uses install method of| App
    Method[Install method] -->|determines| Res[Serialized resource]
```

The three metadata forms are documented in [Metadata](metadata.md#forms); the
diagram shows the family only.

### Cardinality

| Relationship | Cardinality |
| --- | --- |
| Application → Artifact | one to many over time (per version and architecture) |
| Repository → Application | one source can serve many applications |
| Application → Repository | zero or more sources used per application |
| Application → Package | zero or more packages used per application |
| Application → Application | zero or more applications used per application |
| Repository → Package | zero or more packages used per repository |
| Task → Package | zero or more packages used per task |
| Package → dependent | one package can serve many applications, repositories or tasks |
| Artifact → Integrity | one to one |
| Artifact → Checksums file | zero or one used per artifact |
| Checksums file → Artifact | one file can serve many artifacts |
| Checksums file → Integrity | `Resolve digest` supplies the digest Integrity holds |
| Metadata → Artifact | `Resolve artifact` supplies one artifact per application and architecture |
| Metadata → forms | GitHub release, Homebrew formula, Publisher manifest |
| Publisher manifest → GitHub release | fallback when the manifest carries no integrity material |
| Install process → Application | installs it |
| Install process → Task | runs it |
| Install process → Wave | one to many over a phase |
| Wave → Step | one to many independent steps |
| Step → Step | zero or more dependencies |
| Install method → Serialized resource | zero or one shared machine facility |

The checksums-file relationship is asymmetric: an artifact may take its digest
from a companion file, but a single published file can hold digests for several
artifacts. `Resolve digest` is what turns one line of that file into the digest
value Integrity holds.
