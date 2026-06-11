# Definition Update Scripts Reference

This document is the authoritative index for `script/update-*` — the scripts
that add, bump, or retire Ruby version definitions under `share/ruby-build/`.

## Quick Reference Table

| Script | Purpose | Args | Creates / Modifies |
|---|---|---|---|
| `update-cruby` | Add a CRuby (MRI) definition | `VERSION OPENSSL_VERSION DIR` | `share/ruby-build/{VERSION}` |
| `update-jruby` | Add a JRuby definition | `VERSION DIR` | `share/ruby-build/jruby-{VERSION}` |
| `update-truffleruby` | Add a TruffleRuby definition | `VERSION DIR` | `share/ruby-build/truffleruby-{VERSION}` |
| `update-truffleruby-graalvm` | Add a TruffleRuby+GraalVM definition | `VERSION DIR` | `share/ruby-build/truffleruby+graalvm-{VERSION}` |
| `update-openssl` | Bump bundled OpenSSL across all defs | `NEW_VERSION` | **All** defs referencing the same OpenSSL major.minor |
| `update-eol` | Mark EOL / near-EOL versions | _(none)_ | CRuby & JRuby defs matching EOL cycles |

---

## Per-Script Detail

### `script/update-cruby`

**Language:** Bash

**Usage:**
```bash
script/update-cruby <VERSION> <OPENSSL_VERSION> <RELEASE_DIRECTORY>
# Example:
script/update-cruby 3.4.9 3.0.19 /tmp/releases
```

**Arguments:**

| # | Name | Example | Description |
|---|---|---|---|
| 1 | `VERSION` | `3.4.9` | Ruby version (must exist on cache.ruby-lang.org) |
| 2 | `OPENSSL_VERSION` | `3.0.19` | OpenSSL version to bundle |
| 3 | `RELEASE_DIRECTORY` | `/tmp/releases` | Local dir containing both tarballs (pre-downloaded) |

**Prerequisites — download these tarballs before running:**

```
https://cache.ruby-lang.org/pub/ruby/{X.Y}/ruby-{VERSION}.tar.gz
https://github.com/openssl/openssl/releases/download/openssl-{VERSION}/openssl-{VERSION}.tar.gz
```

**What it does:**
1. Computes SHA-256 of both tarballs via `sha256sum` / `shasum`.
2. Determines the `needs_openssl` range:
   - Ruby >= 4.0 → `needs_openssl:1.1.1-3.x.x`
   - Ruby < 4.0 → `needs_openssl:1.0.2-3.x.x`
3. Writes `share/ruby-build/{VERSION}`.

**Output file example** (`share/ruby-build/3.4.9`):
```bash
install_package "openssl-3.0.19" "https://github.com/.../openssl-3.0.19.tar.gz#<sha256>" openssl --if needs_openssl:1.0.2-3.x.x
install_package "ruby-3.4.9" "https://cache.ruby-lang.org/.../ruby-3.4.9.tar.gz#<sha256>" enable_shared standard
```

**Verification checklist:**
- [ ] Definition file created at `share/ruby-build/{VERSION}`.
- [ ] SHA-256 hashes match `sha256sum` of the downloaded tarballs.
- [ ] `openssl --if` range is correct for the Ruby major version.
- [ ] `bin/ruby-build --definitions | grep ^{VERSION}$` lists it.
- [ ] CI passes: `script/test`.
- [ ] Automated workflow (`.github/workflows/update-ruby.yml`) exists for this path — can be used instead of manual invocation.

---

### `script/update-jruby`

**Language:** Bash

**Usage:**
```bash
script/update-jruby <VERSION> <RELEASE_DIRECTORY>
# Example:
script/update-jruby 9.4.9.0 /tmp/releases
```

**Arguments:**

| # | Name | Example | Description |
|---|---|---|---|
| 1 | `VERSION` | `9.4.9.0` | JRuby version (must exist on Maven Central) |
| 2 | `RELEASE_DIRECTORY` | `/tmp/releases` | Local dir for tarballs; auto-downloads via `wget` if missing |

**External source:** Maven Central
```
https://repo1.maven.org/maven2/org/jruby/jruby-dist/{VERSION}/jruby-dist-{VERSION}-bin.tar.gz
```

**What it does:**
1. Downloads tarball to `RELEASE_DIRECTORY` if not present.
2. Computes SHA-256.
3. Determines minimum Java version:
   - JRuby >= 10 → `require_java 21`
   - JRuby < 10 → `require_java 8`
4. Writes `share/ruby-build/jruby-{VERSION}`.

**Output file example** (`share/ruby-build/jruby-9.4.9.0`):
```bash
require_java 8
install_package "jruby-9.4.9.0" "https://repo1.maven.org/.../jruby-dist-9.4.9.0-bin.tar.gz#<sha256>" jruby
```

**Verification checklist:**
- [ ] Definition file created at `share/ruby-build/jruby-{VERSION}`.
- [ ] SHA-256 matches `sha256sum` of the tarball.
- [ ] `require_java` value is correct for the JRuby major version.
- [ ] `bin/ruby-build --definitions | grep ^jruby-{VERSION}$` lists it.
- [ ] CI passes: `script/test`.

---

### `script/update-truffleruby`

**Language:** Bash

**Usage:**
```bash
script/update-truffleruby <VERSION> <RELEASE_DIRECTORY>
# Example:
script/update-truffleruby 34.0.1 /tmp/releases
```

**Arguments:**

| # | Name | Example | Description |
|---|---|---|---|
| 1 | `VERSION` | `34.0.1` | TruffleRuby version (must exist on GitHub Releases) |
| 2 | `RELEASE_DIRECTORY` | `/tmp/releases` | Local dir containing **all 3 platform tarballs** |

**Prerequisites — download all 3 tarballs before running:**
```
https://github.com/truffleruby/truffleruby/releases/download/graal-{VERSION}/truffleruby-{VERSION}-linux-amd64.tar.gz
https://github.com/truffleruby/truffleruby/releases/download/graal-{VERSION}/truffleruby-{VERSION}-linux-aarch64.tar.gz
https://github.com/truffleruby/truffleruby/releases/download/graal-{VERSION}/truffleruby-{VERSION}-macos-aarch64.tar.gz
```

**What it does:**
1. Computes SHA-256 for each platform tarball.
2. Writes `share/ruby-build/truffleruby-{VERSION}` with a `case` dispatch on `$(uname -s)-$(uname -m)`.

**Supported platforms:** `Linux-x86_64`, `Linux-aarch64`, `Darwin-arm64`

**Output file example** (`share/ruby-build/truffleruby-34.0.1`):
```bash
platform="$(uname -s)-$(uname -m)"
case $platform in
Linux-x86_64)
  install_package "truffleruby-34.0.1" "...linux-amd64.tar.gz#<sha256>" truffleruby
  ;;
Linux-aarch64)
  install_package "truffleruby-34.0.1" "...linux-aarch64.tar.gz#<sha256>" truffleruby
  ;;
Darwin-arm64)
  install_package "truffleruby-34.0.1" "...macos-aarch64.tar.gz#<sha256>" truffleruby
  ;;
*)
  colorize 1 "Unsupported platform: $platform"
  return 1
  ;;
esac
```

**Verification checklist:**
- [ ] Definition file created at `share/ruby-build/truffleruby-{VERSION}`.
- [ ] All 3 SHA-256 hashes match.
- [ ] `bin/ruby-build --definitions | grep ^truffleruby-{VERSION}$` lists it (no `+graalvm`).
- [ ] CI passes: `script/test`.

---

### `script/update-truffleruby-graalvm`

**Language:** Bash

**Usage:**
```bash
script/update-truffleruby-graalvm <VERSION> <RELEASE_DIRECTORY>
# Example:
script/update-truffleruby-graalvm 34.0.1 /tmp/releases
```

**Arguments:**

| # | Name | Example | Description |
|---|---|---|---|
| 1 | `VERSION` | `34.0.1` | TruffleRuby version (same GitHub Release as above) |
| 2 | `RELEASE_DIRECTORY` | `/tmp/releases` | Local dir containing **all 3 JVM-distribution tarballs** |

**Prerequisites — download all 3 JVM tarballs before running:**
```
https://github.com/truffleruby/truffleruby/releases/download/graal-{VERSION}/truffleruby-jvm-{VERSION}-linux-amd64.tar.gz
https://github.com/truffleruby/truffleruby/releases/download/graal-{VERSION}/truffleruby-jvm-{VERSION}-linux-aarch64.tar.gz
https://github.com/truffleruby/truffleruby/releases/download/graal-{VERSION}/truffleruby-jvm-{VERSION}-macos-aarch64.tar.gz
```

Note the `truffleruby-jvm-` prefix (JVM distribution) vs. `truffleruby-` (native).

**What it does:**
1. Computes SHA-256 for each platform tarball.
2. Writes `share/ruby-build/truffleruby+graalvm-{VERSION}` — same `case` structure as `update-truffleruby`, but with the `+graalvm` suffix in the definition name and `truffleruby-jvm-` in filenames.

**Verification checklist:**
- [ ] Definition file created at `share/ruby-build/truffleruby+graalvm-{VERSION}`.
- [ ] All 3 SHA-256 hashes match.
- [ ] `bin/ruby-build --definitions | grep ^truffleruby+graalvm-{VERSION}$` lists it.
- [ ] CI passes: `script/test`.

---

### `script/update-openssl`

**Language:** Ruby (requires `ruby`, `open-uri`, `digest`)

**Usage:**
```bash
script/update-openssl <NEW_VERSION>
# Example:
script/update-openssl 3.0.19
```

**Arguments:**

| # | Name | Example | Description |
|---|---|---|---|
| 1 | `NEW_VERSION` | `3.0.19` | New OpenSSL version to bump to |

**External source:** Downloads directly
```
https://github.com/openssl/openssl/releases/download/openssl-{VERSION}/openssl-{VERSION}.tar.gz
```

**What it does:**
1. Downloads the new OpenSSL tarball via `open-uri`.
2. Computes SHA-256 via `Digest::SHA2`.
3. Scans **every file** in `share/ruby-build/*`.
4. For each file referencing `"openssl-{MAJOR.MINOR}` (same series as `NEW_VERSION`):
   - Replaces the old version string with the new one.
   - Replaces the old SHA-256 hash with the new one.

**Files modified:** Potentially **hundreds** of definition files — all CRuby defs that bundle the same OpenSSL major.minor series.

**Verification checklist:**
- [ ] `git diff --stat` shows the expected number of changed files.
- [ ] Spot-check a few files: old version and hash are gone, new ones present.
- [ ] `grep -r "openssl-<OLD_VERSION>" share/ruby-build/` returns nothing (for the same major.minor).
- [ ] `grep -r "<OLD_SHA256>" share/ruby-build/` returns nothing.
- [ ] No files outside the target OpenSSL major.minor were touched.
- [ ] CI passes: `script/test`.

---

### `script/update-eol`

**Language:** Bash (requires `curl`, `jq`)

**Usage:**
```bash
script/update-eol
# No arguments
```

**External sources:**
- CRuby EOL data: `https://endoflife.date/api/ruby.json` (fetched via `curl`)
- JRuby EOL dates: **hardcoded** in the script (jruby-9.0 through jruby-9.4)

**What it does:**
1. Fetches the Ruby EOL calendar from `endoflife.date`.
2. For each Ruby cycle, computes days remaining until EOL:
   - **Past EOL** (days < 0):
     - Appends `warn_eol` to matching `install_package` lines.
     - Removes any existing `warn_unsupported` (superseded by `warn_eol`).
   - **Within 180 days of EOL**:
     - Appends `warn_unsupported` to matching `install_package` lines.
3. For JRuby: applies the same logic using the hardcoded dates.

**Skips:** `-dev` definitions and files already tagged.

**Files modified:** CRuby definitions matching EOL cycles (e.g., `2.5.*`, `3.0.*`) and JRuby definitions (`jruby-9.x.*`).

**Verification checklist:**
- [ ] `git diff` shows `warn_eol` added to past-EOL versions.
- [ ] `git diff` shows `warn_unsupported` added to versions within 180 days of EOL.
- [ ] No `-dev` definitions were touched.
- [ ] No `warn_unsupported` remains on versions that are now past EOL (should be `warn_eol` only).
- [ ] `bin/ruby-build --list` no longer shows EOL versions (it filters `warn_eol`).
- [ ] `bin/ruby-build --definitions` still shows EOL versions (they are not deleted).
- [ ] CI passes: `script/test`.

**Maintenance note:** JRuby EOL dates are hardcoded. When adding a new JRuby major series or updating EOL dates, edit the script directly.

---

## Definition File Anatomy

Each definition file under `share/ruby-build/` is a shell snippet sourced by
`bin/ruby-build`. The filename is the version identifier (e.g., `3.4.9`,
`jruby-9.4.9.0`, `truffleruby-34.0.1`).

### Key directives

| Directive | Meaning |
|---|---|
| `install_package "name" "url#sha256" [flags]` | Download, verify checksum, build |
| `install_git "name" "repo" "ref" [flags]` | Clone repo at ref, build |
| `require_java N` | Assert Java >= N is available (JRuby only) |
| `openssl` | Build step: compile OpenSSL from source |
| `enable_shared` | Build step: `--enable-shared` |
| `standard` | Build step: `./configure && make install` |
| `jruby` | Build step: install pre-built JRuby |
| `truffleruby` | Build step: install pre-built TruffleRuby |
| `warn_eol` | Runtime EOL warning; hidden from `--list` |
| `warn_unsupported` | Runtime warning for near-EOL versions |
| `--if condition` | Conditional (e.g., `--if needs_openssl:1.0.2-3.x.x`) |

### Naming conventions

| Pattern | Implementation | Example |
|---|---|---|
| `{X.Y.Z}` (no prefix) | CRuby (MRI) | `3.4.9` |
| `jruby-{VERSION}` | JRuby | `jruby-9.4.9.0` |
| `truffleruby-{VERSION}` | TruffleRuby (native) | `truffleruby-34.0.1` |
| `truffleruby+graalvm-{VERSION}` | TruffleRuby (JVM) | `truffleruby+graalvm-34.0.1` |
| `*-dev` | Dev/git-based builds | `ruby-dev`, `3.4-dev` |

---

## End-to-End Workflows

### Adding a new CRuby version

1. Download tarballs:
   ```bash
   mkdir /tmp/ruby-release && cd /tmp/ruby-release
   wget https://cache.ruby-lang.org/pub/ruby/3.4/ruby-3.4.9.tar.gz
   wget https://github.com/openssl/openssl/releases/download/openssl-3.0.19/openssl-3.0.19.tar.gz
   ```
2. Run the script:
   ```bash
   script/update-cruby 3.4.9 3.0.19 /tmp/ruby-release
   ```
3. Or use the GitHub Actions workflow:
   - Go to **Actions** → **Update Ruby** → **Run workflow**
   - Enter `ruby_version: 3.4.9` and `openssl_version: 3.0.19`
   - The workflow handles download, script execution, and commit.

4. Verify:
   ```bash
   cat share/ruby-build/3.4.9
   bin/ruby-build --definitions | grep '^3.4.9$'
   script/test
   ```

### Adding a new JRuby version

1. Run the script (auto-downloads if needed):
   ```bash
   script/update-jruby 9.4.9.0 /tmp/releases
   ```
2. Verify:
   ```bash
   cat share/ruby-build/jruby-9.4.9.0
   bin/ruby-build --definitions | grep '^jruby-9.4.9.0$'
   script/test
   ```

### Adding a new TruffleRuby version

Both native and GraalVM variants are usually updated together:

1. Download all 6 tarballs (3 native + 3 JVM) from the GitHub release.
2. Run both scripts:
   ```bash
   script/update-truffleruby 34.0.1 /tmp/releases
   script/update-truffleruby-graalvm 34.0.1 /tmp/releases
   ```
3. Verify both definitions exist:
   ```bash
   bin/ruby-build --definitions | grep 'truffleruby.*34.0.1'
   script/test
   ```

### Bumping OpenSSL for existing definitions

1. Run the script:
   ```bash
   script/update-openssl 3.0.19
   ```
2. Verify the diff scope:
   ```bash
   git diff --stat
   grep -r "openssl-3.0.18" share/ruby-build/  # should be empty
   script/test
   ```

### Marking EOL versions (periodic maintenance)

1. Run the script:
   ```bash
   script/update-eol
   ```
2. Review the diff:
   ```bash
   git diff --stat
   bin/ruby-build --list          # EOL versions should be absent
   bin/ruby-build --definitions   # EOL versions still present
   script/test
   ```

---

## Automation Coverage

| Script | Automated? | Mechanism |
|---|---|---|
| `update-cruby` | Yes | `.github/workflows/update-ruby.yml` (manual or `repository_dispatch`) |
| `update-jruby` | No | Manual only |
| `update-truffleruby` | No | Manual only |
| `update-truffleruby-graalvm` | No | Manual only |
| `update-openssl` | No | Manual only |
| `update-eol` | No | Manual only |

Only CRuby has a CI workflow. All other scripts require a maintainer to run
them locally and commit the result.
