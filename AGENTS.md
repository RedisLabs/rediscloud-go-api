# Agent instructions

## Release metadata

For SDK behavior changes and exported API additions, update `Version` in
`version.go` and add a matching entry in `CHANGELOG.md` as part of the same change.
Documentation-only, agent-instruction-only, and test-only changes do not require a
version bump.

Read the [release process](README.md#releasing) before selecting a version.
Check the version on `origin/main` and published `vX.Y.Z` tags. Follow the existing
release convention of a minor bump for new public fields, methods, or constants
and a patch bump for bug fixes. If the branch already includes an appropriate
unpublished version bump, add the changelog entry under that version instead of
bumping again for each edit.

The [Tag Release workflow](.github/workflows/tag-release.yml) creates and pushes
`v<Version>` when `version.go` changes on `main`. Merging a change without updating
`version.go` does not trigger a release. Leave existing release tags unchanged.
Remote publication still requires the user's approval.

If the user explicitly defers the version bump, honor that instruction and state
in the handoff and PR description that the change will not trigger a release.

Before handing off a release change, verify that `Version` matches its changelog
heading and run `make ci`.
