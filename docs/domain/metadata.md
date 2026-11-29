# Metadata

The description fetched before an artifact: data about what is available and
how to obtain it. It answers "what document are we parsing to find an
artifact?" It is not the artifact, and not the checksums file.

## Properties

| Term | Question it answers |
| --- | --- |
| Origin | Where did the description come from? |

## Capabilities

| Term | Question it answers |
| --- | --- |
| Download | Get its bytes? |
| Resolve artifact | Which artifact in this description fits this application and architecture? |

`Resolve artifact` validates the description and returns one Artifact or fails
closed.

## Forms

Each form has its own shape and validation rules. All three provide the same
family capabilities above.

### GitHub release

GitHub's description of a release and its assets: version, file names,
download URLs and sometimes digests. It answers "what does GitHub say is
published for this project?" It may describe one release or a list of releases.

Validation is specific to this shape: tag format, a unique asset name, an
exact download URL prefix, and integrity material from the asset or a
companion checksums file.

### Homebrew formula

A Homebrew Ruby formula describing a version, its download URL and digest. It
answers "what download does Homebrew's recipe describe?"

Validation is specific to this shape: a single version string, URL and digest
pairs for the requested asset, the expected path shape, and a lowercase
64-hex digest.

### Publisher manifest

The application publisher's own manifest giving version, URL and integrity
material. It answers "what does the application's own manifest say is
available?"
