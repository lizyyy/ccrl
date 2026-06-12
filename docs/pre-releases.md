# Manage pre-releases

With release-it, it's easy to create pre-releases: a version of your software that you want to make available, while
it's not in the stable semver range yet. Often "alpha", "beta", and "rc" (release candidate) are used as identifier for
pre-releases.

An example. The `awesome-pkg` is at version 1.3.0, and work is done for a new major update. To publish the latest beta
of the new major version:

```bash
release-it major --preRelease=beta
```

This will tag and release version `2.0.0-beta.0`. Notes:

- A normal `npm install` of `awesome-pkg` will still be at version 1.3.0.
- The [npm tag][1] will be "beta", install it using `npm install awesome-pkg@beta`
- A GitHub release will be marked as a "Pre-release".

The above command is actually a shortcut for:

```bash
release-it premajor --preReleaseId=beta --npm.tag=beta --github.preRelease
```

Consecutive beta releases (`2.0.0-beta.1` and so on):

```bash
release-it --preRelease
```

And when ready to release the next phase (e.g. release candidate, in this case `2.0.0-rc.0`):

```bash
release-it --preRelease=rc
```

And eventually, for `2.0.0`:

```bash
release-it major
```

<img src="./assets/release-it-prerelease.gif?raw=true" height="524">

When all commits since the latest major tag should be added to the changelog, use `--git.tagExclude`:

```bash
release-it major --git.tagExclude='*[-]*'
```

This will find the latest major matching tag, excluding the pre-release tags, which normally include `-` in their name.

Let's go back to when the latest release was `2.0.0-rc.0`. We added new features, which we don't want in the v2 release
yet, but instead in a later v2.1. A new pre-release id can be made for the minor release after in `2.1.0-alpha.0`:

```bash
release-it preminor --preRelease=alpha
```

Use `--preReleaseBase=1` to start counting at `1`. The first example at `1.3.0` will now bump to `2.0.0-beta.1` instead:

```bash
release-it major --preRelease=beta --preReleaseBase=1
```

Notes:

- Pre-releases work in tandem with [recommended bumps][2].
- You can still override individual options, e.g. `release-it --preRelease=rc --npm.tag=next`.
- See [semver.org][3] for more details about semantic versioning.

## Snapshots

Snapshots are a special kind of pre-release intended for continuous integration builds. They produce throw-away versions
like `0.0.0-feat.0`, `0.0.0-feat.1`, etc., resetting the version counter on each run so the build always produces the
next sequential number regardless of the project's actual version history.

```bash
release-it --snapshot=feat
```

### Version

When `--snapshot` is used:

- The increment is forced to `prerelease`.
- The latest version is reset to `0.0.0-0`, so the resulting version is always `0.0.0-<id>.<N>` where `<N>`
  increments from the previous snapshot tag (or starts at `0`).
- If `--snapshot` is given without a string value, the increment is still forced to `prerelease`, but no
  git/npm overrides are applied and the pre-release identifier falls through to `--preReleaseId` (if set).

### Git tag matching

When `--snapshot=<id>` is a string, the following git options are overridden:

| Option | Value | Effect |
| --- | --- | --- |
| `git.tagMatch` | `0.0.0-<id>.[0-9]*` | Only snapshot tags with the same identifier are considered |
| `git.getLatestTagFromAllRefs` | `true` | Uses `git for-each-ref` with version sort instead of `git describe` |
| `git.requireBranch` | `!main` | Prevents accidental snapshots on the main branch |
| `git.requireUpstream` | `false` | No upstream check needed for CI builds |

The changelog is also suppressed for snapshot releases.

### npm version source

When `--snapshot=<id>` is a string, `npm.ignoreVersion` is set to `true`. This skips the registry version check,
which is necessary because snapshot versions (`0.0.0-feat.N`) are not published as normal semver versions and
should not conflict with what the registry knows about.

The npm dist-tag is derived from the pre-release identifier (e.g. `feat`), unless `--npm.tag` is set explicitly.

### Configuration priority

CLI options take the highest priority for general settings (e.g. `git.push`, `npm.publish`). However, the five
snapshot-forced overrides (`git.tagMatch`, `git.getLatestTagFromAllRefs`, `git.requireBranch`, `git.requireUpstream`,
`npm.ignoreVersion`) are applied after config merging and always take effect when `--snapshot=<id>` is used.

For other options, the merge order is: constructor/CLI options > local config file > defaults.

The pre-release identifier is resolved in this order:

1. `--preRelease=<string>` (highest priority)
2. `--snapshot=<string>`
3. `--preReleaseId=<string>` (lowest priority)

[1]: https://docs.npmjs.com/cli/dist-tag
[2]: https://github.com/release-it/conventional-changelog
[3]: http://semver.org
