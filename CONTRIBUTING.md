# Contributing to GrubDrops

Bug reports, fixes and features are welcome. Bugs and ideas go to
[GitHub issues](https://github.com/grubdrops/grubdrops/issues).

## Branches

| Branch | Holds |
|---|---|
| `next` | Everything for coming releases. The default branch: **every pull request goes here.** |
| `master` | The latest release, what `ghcr.io/grubdrops/grubdrops:latest` runs. It moves only when a release ships. |
| `hotfix/X.Y.Z` | An urgent fix to the latest release, cut from its tag. Maintainers only. |

A release moves `master` to `next` and tags it. A hotfix ships from its own
branch, then goes back into `next`, so nothing is lost.

## Pull requests

- Open it against `next`, and keep "Allow edits by maintainers" ticked.
- One change per pull request, with tests that show the behaviour.
- Add a line to `docs/CHANGELOG.md` under `## [Unreleased]`.
- Run the checks in the template's checklist before you push.
- If an AI agent helped, say so. [AGENTS.md](AGENTS.md) has the repo's rules,
  and most coding agents read it on their own.

## Review and merge

- Review notes come as comments. Small fit-ups (a conflict, a test, a
  changelog line) may come as a commit a maintainer pushes to your branch.
  Your commits keep your name.
- Merged pull requests ship in the next release. Changes to how watch time
  is credited or drops are claimed wait until they're confirmed on a live drop.
- Once it's merged, don't push to the branch again. A follow-up is a new pull
  request.

## Development

Build, test and run-locally commands are in [AGENTS.md](AGENTS.md) ("Build,
test, format" and "Run locally") and the README's
[Development](README.md#development) section.
