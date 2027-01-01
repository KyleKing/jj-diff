# Contributing to jj-diff

## Setup

Prerequisites: Go (see `go.mod`), [mise](https://mise.jdx.dev/), [hk](https://hk.jdx.dev/)

```bash
mise install
hk install --mise
mise run ci
```

## Tasks

Shared tasks live in `.config/mise/conf.d/template.toml` (managed by the copier template).
Project-specific tasks go in additional `.config/mise/conf.d/*.toml` files.

mise loads `conf.d/*.toml` files in alphabetical order, and a task defined in more
than one file resolves to whichever file loaded last. Name your project file so it
sorts after `template.toml` (`user.toml` works; `project.toml` does not, since
`p` < `t`) or a same-named task override will silently do nothing.

mise runs an inline `run` script with `sh -o errexit -c`. `sh` is bash in POSIX mode on
macOS and dash on Ubuntu, so `set -o pipefail`, `(( ))`, and `[[ ]]` pass on a Mac and
fail in CI with "Illegal option -o pipefail". A task that uses them sets
`shell = "bash -c"`.

| Command | Description |
|---------|-------------|
| `mise run bench` | Run benchmarks |
| `mise run build` | Build binary |
| `mise run ci` | Full CI check (tests + build) |
| `mise run clean` | Clean build artifacts |
| `mise run demo` | Generate VHS demo recordings (needs [vhs](https://github.com/charmbracelet/vhs) on `PATH`; it is not pinned in `[tools]`) |
| `mise run demo:stills` | Render still PNGs per breakpoint from `demo/stills.tape` (`STILLS_BREAKPOINTS`, `STILLS_FONT` override the sizes and font) |
| `mise run dev` | Run from source (`go run`, always reflects current code) |
| `mise run format` | Auto-fix lint and formatting |
| `mise run hooks` | Run git hooks |
| `mise run lint` | Run linter |
| `mise run test` | Run tests with coverage |
| `mise run test:coverage-min` | Fail below the 70% coverage threshold |
| `mise run test:golden-orphans` | Fail on any `.golden` file no test regenerates (`GOLDEN_TAGS=golden mise run test:golden-orphans` when the golden tests sit behind a build tag) |
| `mise run test:view-coverage` | Open the coverage report in a browser |
| `mise tasks` | List all available tasks |

## Code Guidelines

Follow [AGENTS.md](AGENTS.md) for code organization, testing patterns, and error handling.
[docs/go-best-practices.md](docs/go-best-practices.md) carries the worked examples.

Linting is configured in `.golangci.toml`. Run `mise run format` to auto-fix.

## Git Workflow

Conventional commits enforced via [commitizen](https://commitizen-tools.github.io/commitizen/):

```
<type>(<scope>): <subject>
```

Types: `feat`, `fix`, `docs`, `style`, `refactor`, `test`, `chore`

Git hooks run automatically via hk on commit and push.

The maintainer works trunk-based on `main`: no feature branches and no pull requests for personal projects. Commit small Conventional Commits straight to `main` and push, which also cuts a release (see Releases). Contributors other than the maintainer fork the repository and open a pull request instead of pushing to `main`.


## Development Install

Run straight from source with `go run`, which always reflects the current code, so there's no built binary or installed extension to go stale between edits:

```bash
go run ./cmd/jj-diff [args]
```

Or through mise, which runs the same thing:

```bash
mise run dev [args]
```

To test a released install (a Homebrew cask), use the released version rather than installing from this checkout. Install steps are in the [README](README.md#installation).


## Releases

The Bump Version workflow releases automatically.

### Creating a Release

1. Land a `fix:` or `feat:` commit on `main`. Commit types commitizen does not bump (`docs:`, `build(deps):`) cut no tag and publish nothing.

2. GitHub Actions then:
   - Wait for the CI workflow to pass on the pushed commit. A failed or cancelled run stops the release before any tag is cut, and goreleaser runs no tests of its own
   - Bump the version, update CHANGELOG.md, and push a `bump:` commit
   - Tag the new version
   - Run goreleaser to build every target `.goreleaser.yml` lists and publish the release

   goreleaser runs inside that same workflow because a tag pushed with `GITHUB_TOKEN` does not trigger any other workflow.
   CI compiles for its own runner's OS alone, so `cmd/jj-diff/crossbuild_test.go` builds every target `.goreleaser.yml` lists during `go test` (skipped under `-short`, and for a `CGO_ENABLED=1` build) to catch a platform-specific call before the tag is cut.

3. Verify the release by distinct hash, not by asset count. Every target is a separate build, so the checksums must all differ; a repeated hash means one binary was published under several names:

   ```bash
   gh release download <tag> -p checksums.txt -O - | awk '{print $1}' | sort -u | wc -l
   ```

   Expect one line per binary. Names should read `jj-diff-linux-amd64`, `jj-diff-darwin-arm64`, `jj-diff-windows-amd64.exe`, and so on.

### Homebrew cask

goreleaser pushes the cask to `https://github.com/kyleking/homebrew-tap` as part of the release, with the SHA256 values taken from the artifacts it just built. Install steps are in the [README](README.md#homebrew).

The push needs a `TAP_DEPLOY_KEY` secret in the `release` environment, which only `main` can read; run `scripts/provision-tap-deploy-key.sh` to create both. Without the secret the release still publishes every binary and skips the cask with a warning.


## Troubleshooting

```bash
mise install --force   # Reinstall tools
hk install --mise --force  # Reinstall hooks
go test -v -run TestName ./package  # Debug specific test
go test ./... -update  # Refresh golden fixtures, where the project has them
```

[docs/troubleshooting.md](docs/troubleshooting.md) covers the toolchain failures that
look like project bugs: an empty `GOPROXY` from a corrupt mise Go install, a
`compile` loaded from a second `GOROOT`, and golden fixtures rewritten on commit.
