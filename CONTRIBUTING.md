## Definition update scripts

The `script/update-*` scripts create or modify definition files in `share/ruby-build/`.
Each definition is a shell fragment sourced by `bin/ruby-build` at install time.

### `script/update-cruby`

Adds a new CRuby definition file.

```
script/update-cruby VERSION OPENSSL_VERSION RELEASE_DIRECTORY
```

| Item | Detail |
|------|--------|
| **Args** | `VERSION` (e.g. `3.4.2`), `OPENSSL_VERSION` (e.g. `3.0.16`), `RELEASE_DIRECTORY` (path containing tarballs) |
| **Creates** | `share/ruby-build/<VERSION>` |
| **Pre-download** | `ruby-<VERSION>.tar.gz` from `https://cache.ruby-lang.org/pub/ruby/<major.minor>/` and `openssl-<OPENSSL_VERSION>.tar.gz` from `https://github.com/openssl/openssl/releases/download/openssl-<OPENSSL_VERSION>/` — both into `RELEASE_DIRECTORY` |
| **Dependencies** | `sha256sum` or `shasum` |
| **Version logic** | Ruby 4+ gets `needs_openssl:1.1.1-3.x.x`; Ruby 3 and below gets `needs_openssl:1.0.2-3.x.x` |

**Example:**

```bash
mkdir -p /tmp/release
curl -fL -o /tmp/release/ruby-3.4.2.tar.gz \
  https://cache.ruby-lang.org/pub/ruby/3.4/ruby-3.4.2.tar.gz
curl -fL -o /tmp/release/openssl-3.0.16.tar.gz \
  https://github.com/openssl/openssl/releases/download/openssl-3.0.16/openssl-3.0.16.tar.gz
script/update-cruby 3.4.2 3.0.16 /tmp/release
```

**CI automation:** The GitHub Actions workflow `.github/workflows/update-ruby.yml` wraps
this script. It can be triggered manually via `workflow_dispatch` (provide `ruby_version`
and `openssl_version`) or programmatically via `repository_dispatch` with type `update-ruby`
and a `client_payload` containing those two fields. The workflow downloads the tarballs,
runs the script, and commits the new definition directly.

**Verification:**

```bash
# file exists and has 2 lines (openssl + ruby)
wc -l share/ruby-build/3.4.2
# checksum looks like 64 hex chars
grep -oP '#[0-9a-f]{64}' share/ruby-build/3.4.2
# definition is listed
bin/ruby-build --definitions | grep '^3.4.2$'
# review the diff
git diff share/ruby-build/3.4.2
```

---

### `script/update-jruby`

Adds a new JRuby definition file. Downloads the tarball automatically if not already present.

```
script/update-jruby VERSION RELEASE_DIRECTORY
```

| Item | Detail |
|------|--------|
| **Args** | `VERSION` (e.g. `9.4.12.0`), `RELEASE_DIRECTORY` (download cache dir) |
| **Creates** | `share/ruby-build/jruby-<VERSION>` |
| **Downloads** | `jruby-dist-<VERSION>-bin.tar.gz` from Maven Central (`https://repo1.maven.org/maven2/org/jruby/jruby-dist/<VERSION>/`) if not already in `RELEASE_DIRECTORY` |
| **Dependencies** | `sha256sum`, `wget` |
| **Version logic** | JRuby 10+ requires Java 21; JRuby 9.x requires Java 8 |

**Example:**

```bash
mkdir -p /tmp/release
script/update-jruby 9.4.12.0 /tmp/release
```

**Verification:**

```bash
# file exists and has 2 lines (require_java + install_package)
head share/ruby-build/jruby-9.4.12.0
# check Java version requirement is correct
grep require_java share/ruby-build/jruby-9.4.12.0
bin/ruby-build --definitions | grep '^jruby-9.4.12.0$'
```

---

### `script/update-truffleruby`

Adds a new TruffleRuby (native) definition file with per-platform checksums.

```
script/update-truffleruby VERSION RELEASE_DIRECTORY
```

| Item | Detail |
|------|--------|
| **Args** | `VERSION` (e.g. `24.1.2`), `RELEASE_DIRECTORY` (path containing 3 platform tarballs) |
| **Creates** | `share/ruby-build/truffleruby-<VERSION>` |
| **Pre-download** | Three tarballs from `https://github.com/truffleruby/truffleruby/releases/download/graal-<VERSION>/`: `truffleruby-<VERSION>-linux-amd64.tar.gz`, `truffleruby-<VERSION>-linux-aarch64.tar.gz`, `truffleruby-<VERSION>-macos-aarch64.tar.gz` |
| **Dependencies** | `sha256sum` |

**Example:**

```bash
mkdir -p /tmp/release
base="https://github.com/truffleruby/truffleruby/releases/download/graal-24.1.2"
for p in linux-amd64 linux-aarch64 macos-aarch64; do
  curl -fL -o "/tmp/release/truffleruby-24.1.2-${p}.tar.gz" "${base}/truffleruby-24.1.2-${p}.tar.gz"
done
script/update-truffleruby 24.1.2 /tmp/release
```

**Verification:**

```bash
# file contains case/esac with 3 platforms
grep -c 'install_package' share/ruby-build/truffleruby-24.1.2   # expect 3
bin/ruby-build --definitions | grep '^truffleruby-24.1.2$'
```

---

### `script/update-truffleruby-graalvm`

Adds a new TruffleRuby+GraalVM (JVM) definition file. Structure mirrors `update-truffleruby`
but uses the `-jvm-` tarball variant.

```
script/update-truffleruby-graalvm VERSION RELEASE_DIRECTORY
```

| Item | Detail |
|------|--------|
| **Args** | `VERSION` (e.g. `24.1.2`), `RELEASE_DIRECTORY` (path containing 3 platform tarballs) |
| **Creates** | `share/ruby-build/truffleruby+graalvm-<VERSION>` |
| **Pre-download** | Three tarballs from the same GitHub release: `truffleruby-jvm-<VERSION>-linux-amd64.tar.gz`, `truffleruby-jvm-<VERSION>-linux-aarch64.tar.gz`, `truffleruby-jvm-<VERSION>-macos-aarch64.tar.gz` |
| **Dependencies** | `sha256sum` |

**Example:**

```bash
mkdir -p /tmp/release
base="https://github.com/truffleruby/truffleruby/releases/download/graal-24.1.2"
for p in linux-amd64 linux-aarch64 macos-aarch64; do
  curl -fL -o "/tmp/release/truffleruby-jvm-24.1.2-${p}.tar.gz" "${base}/truffleruby-jvm-24.1.2-${p}.tar.gz"
done
script/update-truffleruby-graalvm 24.1.2 /tmp/release
```

**Verification:**

```bash
grep -c 'install_package' share/ruby-build/truffleruby+graalvm-24.1.2   # expect 3
grep 'truffleruby-jvm' share/ruby-build/truffleruby+graalvm-24.1.2      # URLs use -jvm-
bin/ruby-build --definitions | grep '^truffleruby+graalvm-24.1.2$'
```

---

### `script/update-openssl`

**Batch-updates** existing definition files to a new OpenSSL patch release within the same
major.minor series. This is the only script that *modifies* existing files rather than
creating new ones.

```
script/update-openssl NEW_VERSION
```

| Item | Detail |
|------|--------|
| **Language** | Ruby (not Bash) |
| **Args** | `NEW_VERSION` (e.g. `3.0.16`) |
| **Modifies** | Every file in `share/ruby-build/*` whose contents reference `openssl-<major.minor>` (e.g. all files referencing `openssl-3.0.*`) |
| **Downloads** | `openssl-<NEW_VERSION>.tar.gz` from GitHub releases to a temp file for checksum computation |
| **Dependencies** | Ruby (with `open-uri`, `digest/sha2`, `tempfile` — all stdlib) |

**Example:**

```bash
script/update-openssl 3.0.16
```

**What it does:** For each definition containing `"openssl-3.0` it replaces the old
version string and SHA-256 hash with those of the new version. For instance, running
`script/update-openssl 3.0.16` on a definition referencing `openssl-3.0.15` will update
the version to `3.0.16` and rewrite the hash.

**Verification:**

```bash
# see how many files were touched
git diff --stat share/ruby-build/
# confirm old version is gone and new version is present
git diff share/ruby-build/ | grep '^[-+].*openssl-3\.0\.'
# spot-check a known file
grep openssl share/ruby-build/3.4.2
```

---

### `script/update-eol`

Marks end-of-life and soon-to-be-EOL Ruby definitions with warning flags. Takes no
arguments; fetches live data from the [endoflife.date API](https://endoflife.date/api/ruby.json).

```
script/update-eol
```

| Item | Detail |
|------|--------|
| **Args** | None |
| **Modifies** | Existing definition files in `share/ruby-build/` (excluding `*-dev`) |
| **Data sources** | `https://endoflife.date/api/ruby.json` (CRuby lifecycle) plus hardcoded JRuby EOL dates (9.0–9.4) in the script itself |
| **Dependencies** | `curl`, `jq`, `sed`, `date` (BSD or GNU) |

**Rules applied:**

| Condition | Flag added | Effect at install time |
|-----------|-----------|----------------------|
| Past EOL (`days < 0`) | `warn_eol` | Prints EOL warning; also removes any prior `warn_unsupported` flag |
| Within 180 days of EOL (`0 <= days < 180`) | `warn_unsupported` | Prints nearing-EOL warning |

The flags are appended to the `install_package` line for the Ruby package (the script
skips lines that contain `openssl`).

**Example:**

```bash
script/update-eol
# output: "definition files updated: 42"
```

**Verification:**

```bash
# check which files were changed
git diff --name-only share/ruby-build/
# confirm flags were added correctly
git diff share/ruby-build/ | grep 'warn_eol\|warn_unsupported'
# make sure -dev files were NOT touched
git diff --name-only share/ruby-build/ | grep -v '\-dev$'
```

---

## Quick reference

| Script | Creates / Modifies | Needs pre-download? | Auto-downloads? |
|--------|--------------------|---------------------|-----------------|
| `update-cruby` | Creates new file | Yes (Ruby + OpenSSL tarballs) | No |
| `update-jruby` | Creates new file | Optional (cached) | Yes (wget from Maven Central) |
| `update-truffleruby` | Creates new file | Yes (3 platform tarballs) | No |
| `update-truffleruby-graalvm` | Creates new file | Yes (3 platform tarballs) | No |
| `update-openssl` | Modifies many existing files | No | Yes (Ruby `open-uri`) |
| `update-eol` | Modifies many existing files | No | Yes (`curl`) |

## Typical update workflow

1. **New CRuby release** — Download tarballs, run `script/update-cruby`, or trigger the
   `update-ruby` GitHub Actions workflow.
2. **OpenSSL patch release** — Run `script/update-openssl` to batch-update all definitions
   in the affected series.
3. **New JRuby release** — Run `script/update-jruby`; it downloads the tarball for you.
4. **New TruffleRuby release** — Download the 6 platform tarballs (3 native + 3 JVM),
   then run both `script/update-truffleruby` and `script/update-truffleruby-graalvm`.
5. **EOL housekeeping** — Run `script/update-eol` periodically (or when a Ruby series
   reaches end-of-life) to flag definitions with warnings.
6. **After any update** — Run `script/test` to verify nothing is broken, review the diff
   with `git diff`, then commit.
