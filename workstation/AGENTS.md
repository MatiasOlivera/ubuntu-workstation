# Workstation Go code

These rules apply to code added or changed under `workstation/`. Existing files
predate them: where older code differs, treat it as a behavior reference, not a
style reference. Untouched files are not reformatted as part of a behavior
change.

- New code passes `gofmt` and `go vet` even where older code does not. Rename an
  import only to resolve a collision.
- Avoid meaningless package names (`util`, `common`, `api`, `types`,
  `interfaces`) and package-name stutter. Keep initialisms consistent in exported
  identifiers (`URL`, `ID`, `CLI`, `SHA`, `HTTP`), never `Url` or `Id`.
- Every exported top-level name and every non-trivial unexported declaration has
  a doc comment: a full sentence beginning with the name and ending in a period.
  A new package has a package comment adjacent to its `package` clause, starting
  with `Package <name>`. Comment the reason for non-obvious code, never the code
  itself, and do not carry Bash-style `[Architecture]` markers into Go files.
- Errors use sentinel values returned wrapped with `%w`, even when adding no
  context yet, so context can be added later. Callers check them with
  `errors.Is` / `errors.As` and use `errors.Join` for independent failures; never
  compare error strings or sentinels with `==`. Never discard an error with `_`
  or use `panic` for normal control flow.
- Do not store `context.Context` in a struct or define a custom Context type;
  pass it explicitly through the call chain.
- Define an interface in the package that consumes it, after a real use shows it
  is needed; do not define one on the implementing side for mocking. Use concrete
  types and the existing `WithRunner` / `WithFetch` function-field pattern
  instead of an interface framework or a global client.
- Prefer synchronous functions. If a goroutine is introduced, make its exit
  obvious or document when and why it exits.
- Domain packages do not dispatch on string verbs or kind names; parse those
  only at the CLI boundary.
- Prefer standard library `slices` and `maps` helpers over hand-written loops.
  Introduce generics only where they remove real duplication, not as a default
  abstraction.
- Tests added here are table-driven `_test.go` files using `t.Run` subtests with
  fixtures under `testdata/`; use `t.TempDir()` and `t.Context()`, and capture
  the range variable when a subtest calls `t.Parallel()`. Failures report the
  input, what was got and what was wanted, in that order. A new package includes
  a runnable `Example` with an `// Output` comment or one test showing a
  complete call sequence.

Migration-specific contracts and stage sequencing live in
`specs/0227-migrate-legacy-bash-and-python-capabilities-to-go/plan.md`.

## Sources

- [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments)
- [Go Doc Comments](https://go.dev/doc/comment)
- [Errors in Go 1.13](https://go.dev/blog/go1.13-errors) and [Go 1.20 release notes](https://go.dev/doc/go1.20)
- [Contexts and structs](https://go.dev/blog/context-and-structs)
- [Subtests](https://go.dev/blog/subtests) and [Testable Examples](https://go.dev/blog/examples)
- [Package names](https://go.dev/blog/package-names)
- [Generic slice functions](https://go.dev/blog/generic-slice-functions) and [When to use generics](https://go.dev/blog/when-generics)
