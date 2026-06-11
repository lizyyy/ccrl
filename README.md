# ruby-build

ruby-build is a command-line tool that simplifies installation of any Ruby version from source on Unix-like systems.

It is available as a plugin for [rbenv][] as the `rbenv install` command, or as a standalone program as the `ruby-build` command.

## Installation

### Homebrew package manager
```sh
brew install ruby-build
```

Upgrade with:
```sh
brew upgrade ruby-build
```

### Clone as rbenv plugin using git
```sh
git clone https://github.com/rbenv/ruby-build.git "$(rbenv root)"/plugins/ruby-build
```

Upgrade with:
```sh
git -C "$(rbenv root)"/plugins/ruby-build pull
```

### Install manually as a standalone program

First, download a tarball from https://github.com/rbenv/ruby-build/releases/latest. Then:
```sh
tar -xzf ruby-build-*.tar.gz
PREFIX=/usr/local ./ruby-build-*/install.sh
```

## Usage

### Basic Usage

```sh
# As a standalone program
$ ruby-build --list                        # lists latest stable releases for each Ruby
$ ruby-build --definitions                 # lists all definitions, including outdated ones
$ ruby-build 3.4.9 ~/.rubies/ruby-3.4.9    # installs Ruby 3.4.9
$ ruby-build -d ruby-3.4.9 ~/.rubies       # alternate form for the previous example
$ ruby-build -d ruby-3.4 ~/.rubies         # installs latest Ruby 3.4.x

# As an rbenv plugin
$ rbenv install 3.4.9  # installs Ruby 3.4.9 to ~/.rbenv/versions/3.4.9
$ rbenv install 3      # installs latest Ruby 3.x
```

> [!WARNING]
> ruby-build mostly does not verify that system dependencies are present before downloading and attempting to compile Ruby from source. Please ensure that [all requisite libraries][build-env] such as build tools and development headers are already present on your system.

Basically, what ruby-build does when installing a Ruby version is this:
- Downloads an official tarball of Ruby source code;
- Extracts the archive into a temporary directory on your system;
- Executes `./configure --prefix=/path/to/destination` in the source code;
- Runs `make install` to compile Ruby;
- Verifies that the installed Ruby is functional.

Depending on the context, ruby-build does a little bit more than the above: for example, it will try to link Ruby to the appropriate OpenSSL version, even if that means downloading and compiling OpenSSL itself; it will discover and link to Homebrew-installed instances of some libraries like libyaml and readline, etc.

### Ruby versions

When listing "latest" Ruby versions, such as in `ruby-build --list` output, ruby-build only knows of Ruby versions that are bundled with this project. That means that when a new Ruby version comes out, ruby-build will not know about it immediately— you will have to upgrade ruby-build before you can use it to install the new Ruby version. This is because ruby-build bundles [definition files](#custom-build-definitions) for each individual Ruby version.

If it's important to you that your installer tool always consults remote resources to download the list of latest Ruby versions (without having to upgrade the tool itself), check out [ruby-install][] as an alternative to ruby-build.

### Ruby implementations

ruby-build ships with definitions for the following Ruby implementations, denoted by version prefixes in the `ruby-build --list` output:

- [CRuby][]: listed in ruby-build as unprefixed version numbers in the `X.Y.Z` format. This is the main Ruby implementation that most people use and is also historically known as "MRI". ruby-build allows adding the `ruby-` prefix to CRuby version numbers for compatibility with other version managers.

- `jruby`: [JRuby][] is a high-performance Ruby implementation with real threading built on top of the Java virtual machine (JVM).

- `mruby`: [mruby][] is a lightweight, embeddable Ruby implementation for microcontrollers.

- `picoruby`: [PicoRuby][] is an alternative mruby implementation for one-chip microcontrollers.

- `truffleruby`: The Native standalone distribution of [TruffleRuby][], an implementation of Ruby on top of GraalVM's Truffle framework.

- `truffleruby+graalvm`: The JVM standalone distribution of TruffleRuby.

### Advanced Usage

#### Custom Build Definitions

To install a version of Ruby that is not available in ruby-build, you can specify the path to a custom build definition file in place of a Ruby version number.

```sh
# As a standalone program
$ ruby-build -d /path/to/3.4-custom /opt/rubies  # installs to /opt/rubies/3.4-custom

# As an rbenv plugin
$ rbenv install /path/to/3.4-custom              # installs to $(rbenv root)/versions/3.4-custom
```

You can also provide a _directory_ of custom build definition files.
The path(s) will be searched along with ruby-build's bundled `share/ruby-build/` directory.
(Perhaps a collection of 3rd-party build definitions published as a git repo,
or an organization's custom build definitions distributed in-house.)

```sh
# As a standalone program
$ RUBY_BUILD_DEFINITIONS=/path/to/custom/defs ruby-build --definitions              # lists all available versions of Ruby, including custom defs
$ RUBY_BUILD_DEFINITIONS=/path/to/custom/defs ruby-build -d 3.5-custom /opt/rubies  # installs to /opt/rubies/3.5-custom

# As an rbenv plugin
$ RUBY_BUILD_DEFINITIONS=/path/to/custom/defs rbenv install --list                  # lists all available versions of Ruby, including custom defs
$ RUBY_BUILD_DEFINITIONS=/path/to/custom/defs rbenv install 3.5-custom              # installs to $(rbenv root)/versions/3.5-custom
```

Check out [default build definitions][definitions] as examples on how to write definition files.

#### Custom Build Configuration

The build process may be configured through the following environment variables:

| Variable                        | Function                                                                                         |
| ------------------------------- | ------------------------------------------------------------------------------------------------ |
| `TMPDIR`                        | Where temporary files are stored.                                                                |
| `RUBY_BUILD_BUILD_PATH`         | Where sources are downloaded and built. (Default: a timestamped subdirectory of `TMPDIR`)        |
| `RUBY_BUILD_CACHE_PATH`         | Where to cache downloaded package files. (Default: `~/.rbenv/cache` if invoked as rbenv plugin)  |
| `RUBY_BUILD_HTTP_CLIENT`        | One of `aria2c`, `curl`, or `wget` to use for downloading. (Default: first one found in PATH)    |
| `RUBY_BUILD_ARIA2_OPTS`         | Additional options to pass to `aria2c` for downloading.                                          |
| `RUBY_BUILD_CURL_OPTS`          | Additional options to pass to `curl` for downloading.                                            |
| `RUBY_BUILD_WGET_OPTS`          | Additional options to pass to `wget` for downloading.                                            |
| `RUBY_BUILD_MIRROR_URL`         | Custom mirror URL root.                                                                          |
| `RUBY_BUILD_MIRROR_PACKAGE_URL` | Custom complete mirror URL (e.g. http://mirror.example.com/package-1.0.0.tar.gz).                |
| `RUBY_BUILD_SKIP_MIRROR`        | Bypass the download mirror and fetch all package files from their original URLs.                 |
| `RUBY_BUILD_TARBALL_OVERRIDE`   | Override the URL to fetch the ruby tarball from, optionally followed by `#checksum`.             |
| `RUBY_BUILD_DEFINITIONS`        | Colon-separated list of paths to search for build definition files.                              |
| `RUBY_BUILD_ROOT`               | The path prefix to search for build definitions files. *Deprecated:* use `RUBY_BUILD_DEFINITIONS`|
| `RUBY_BUILD_VENDOR_OPENSSL`     | Build and vendor openssl even if the system openssl is compatible                                |
| `CC`                            | Path to the C compiler.                                                                          |
| `RUBY_CFLAGS`                   | Additional `CFLAGS` options (_e.g.,_ to override `-O3`).                                         |
| `CONFIGURE_OPTS`                | Additional `./configure` options.                                                                |
| `MAKE`                          | Custom `make` command (_e.g.,_ `gmake`).                                                         |
| `MAKE_OPTS` / `MAKEOPTS`        | Additional `make` options.                                                                       |
| `MAKE_INSTALL_OPTS`             | Additional `make install` options.                                                               |
| `RUBY_CONFIGURE_OPTS`           | Additional `./configure` options (applies only to Ruby source).                                  |
| `RUBY_MAKE_OPTS`                | Additional `make` options (applies only to Ruby source).                                         |
| `RUBY_MAKE_INSTALL_OPTS`        | Additional `make install` options (applies only to Ruby source).                                 |
| `NO_COLOR`                      | Disable ANSI colors in output. The default is to use colors for output connected to a terminal.  |
| `CLICOLOR_FORCE`                | Use ANSI colors in output even when not connected to a terminal.                                 |
| `RUBY_REPO`                     | The URL of the git repository to use when building `ruby-dev`                                    |
| `RUBY_REF`                      | The git branch (or revision) to use when building `ruby-dev`, e.g. `some-branch@af12decf`        |

#### OpenSSL Resolution

Most CRuby definition files bundle a vendored OpenSSL alongside the Ruby install line, guarded by a `--if needs_openssl:<range>` condition. At build time, ruby-build runs a multi-step detection to decide whether to compile the bundled OpenSSL or link Ruby to one already available on the system.

##### Decision order in `needs_openssl()`

The check runs the following steps in order; the first matching condition wins:

1. **`RUBY_BUILD_VENDOR_OPENSSL` is set** → always compile the bundled OpenSSL. No further detection is performed.
2. **`RUBY_CONFIGURE_OPTS` already contains `--with-openssl-dir=`** → skip vendoring entirely. The user-supplied path is used as-is.
3. **System OpenSSL is detected and falls within the definition's range** → skip vendoring. Detection uses:
   - `pkg-config --modversion openssl`, but only if pkg-config's prefix is _not_ inside the Homebrew Cellar (to avoid double-counting Homebrew installations);
   - otherwise, the C preprocessor on `<openssl/opensslv.h>` (i.e. whatever `cc` would actually compile against);
   - on macOS, `/usr/bin/openssl` is explicitly skipped when it reports `OpenSSL 0.9.8` or `LibreSSL`, since Apple prevents linking against these.
4. **A Homebrew-installed `openssl@*` formula falls within the range** → skip vendoring and pass `--with-openssl-dir=<prefix>` to Ruby's configure. When multiple formulae match, the _highest_ matching version is chosen.
5. **Nothing matched** → compile the bundled OpenSSL from source into `<prefix>/openssl/`, then pass `--with-openssl-dir` pointing to it. CA certificates are symlinked from the system store (macOS keychain, `/etc/ssl/certs`, etc.).

##### Version ranges in definition files

Each definition file declares the OpenSSL range its Ruby version can compile against. The syntax is `needs_openssl:<lower>-<upper>`, where `.x` in the upper bound expands to `.99`. For example, `needs_openssl:1.0.2-3.x.x` means "system OpenSSL >= 1.0.2 and < 3.99.99".

The ranges currently used across bundled definitions:

| Range | Vendored OpenSSL | Ruby versions using it | Origin |
|---|---|---|---|
| `0.9.6-1.x.x` | openssl-1.0.2u | 1.9.3 – 2.3.x, all `rbx-*` | openssl gem ≤ 1.1.1 requires OpenSSL 0.9.6 – 1.0.x |
| `1.0.1-1.x.x` | openssl-1.1.1w | 2.4.x – 3.0.x | openssl gem 2.x requires OpenSSL 1.0.1 – 1.1.x |
| `1.0.2-3.x.x` | openssl-3.0.x | 3.1.x – 3.4.x | openssl gem 3.x supports OpenSSL 1.0.2 – 3.x |
| `1.1.1-3.x.x` | openssl-3.0.x | 4.0.x, ruby-dev, 4.1-dev | Ruby 4.x drops OpenSSL 1.0.x support |

The lower bound is the minimum OpenSSL version the Ruby openssl extension can compile against. The upper bound (`3.x.x`) reflects the latest OpenSSL major series that the ruby openssl extension is known to work with. When a new OpenSSL major version ships (e.g. 4.x), definitions will need to be updated to widen the upper bound _and_ the vendored OpenSSL may need to be upgraded.

##### How ranges are assigned when creating definitions

`script/update-cruby` generates new CRuby definition files. It selects the range based on the Ruby major version:

- Ruby major ≥ 4 → `needs_openssl:1.1.1-3.x.x`
- Ruby major < 4 → `needs_openssl:1.0.2-3.x.x`

For dev/pre-release definitions (`ruby-dev`, `4.1-dev`, etc.) the range and vendored version are set manually and may differ from stable releases.

##### Updating the vendored OpenSSL version

`script/update-openssl <new-version>` bumps the vendored OpenSSL patch version across all definitions that share the same major.minor series. For example, running `script/update-openssl 3.0.19` rewrites every definition file whose openssl line references `"openssl-3.0` to point to the new tarball and its SHA-256. It does _not_ change the `needs_openssl:` range.

This means that updating the vendored version and updating the accepted range are independent operations. When a new OpenSSL series is adopted (e.g. 3.0 → 3.5), the definitions that should move to it must be edited individually or via a new script, since the major.minor prefix in the tarball name changes.

##### Ruby < 2.7.7 `--with-openssl-dir` workaround

Ruby versions before 2.7.7 are known to prioritize the result of `pkg-config --libs openssl` over the directory explicitly supplied by `--with-openssl-dir` ([ruby/openssl#486](https://github.com/ruby/openssl/pull/486)). When ruby-build detects this situation, it prepends the supplied directory's `pkgconfig/` to `PKG_CONFIG_PATH` so that `pkg-config` resolves to the same OpenSSL that `--with-openssl-dir` points to.

##### Forcing the openssl extension

For Ruby ≥ 2.5, ruby-build automatically adds `--with-ext=openssl,psych,+` to Ruby's configure flags (unless `--with-ext` or `--without-ext` was already specified). This causes `make` to fail if the openssl extension could not be compiled, preventing a silent build of a Ruby that would be broken at runtime.

#### Applying Patches

Both `rbenv install` and `ruby-build` commands support the `-p/--patch` flag to apply a patch to the Ruby source code before building. Patches are read from standard input:

```sh
# applying a single patch
$ rbenv install --patch 1.9.3-p429 < /path/to/ruby.patch

# applying a patch from HTTP
$ rbenv install --patch 1.9.3-p429 < <(curl -sSL http://git.io/ruby.patch)

# applying multiple patches
$ cat fix1.patch fix2.patch | rbenv install --patch 1.9.3-p429
```

#### Checksum Verification

All Ruby definition files bundled with ruby-build include checksums for packages, meaning that all externally downloaded packages are automatically checked for integrity after fetching.

See the next section for more information on how to author checksums.

#### Package Mirrors

You may specify a custom mirror by setting `RUBY_BUILD_MIRROR_URL`. When set,
ruby-build will first attempt to download packages from the mirror before falling
back to the original URL.

```sh
# example:
export RUBY_BUILD_MIRROR_URL="https://my-mirror.example.com"
install_package "ruby-2.6.5" "https://ruby-lang.org/ruby-2.6.5.tgz#<SHA2>"
# Will first try: https://my-mirror.example.com/<SHA2>
```

ruby-build will first try to fetch this package from `$RUBY_BUILD_MIRROR_URL/<SHA2>`
(note: this is the complete URL), where `<SHA2>` is the checksum for the file. It
will fall back to downloading the package from the original location if:
- the package was not found on the mirror;
- the mirror is down;
- the download is corrupt, i.e. the file's checksum doesn't match;
- no tool is available to calculate the checksum; or
- `RUBY_BUILD_SKIP_MIRROR` is enabled.

If a mirror site doesn't conform to the above URL format, you can specify the
complete URL by setting `RUBY_BUILD_MIRROR_PACKAGE_URL`. It behaves the same as
`RUBY_BUILD_MIRROR_URL` except being a complete URL.

#### Keeping the build directory after installation

Both `ruby-build` and `rbenv install` accept the `-k` or `--keep` flag, which
tells ruby-build to keep the downloaded source after installation. This can be
useful if you need to use `gdb` and `memprof` with Ruby.

Source code will be kept in a parallel directory tree `~/.rbenv/sources` when
using `--keep` with the `rbenv install` command. You should specify the
location of the source code with the `RUBY_BUILD_BUILD_PATH` environment
variable when using `--keep` with `ruby-build`.

## Getting Help

Please see the [ruby-build wiki][wiki] for solutions to common problems.

If you can't find an answer on the wiki, open an issue on the [issue tracker][].
Be sure to include the full build log for build failures.


  [rbenv]: https://github.com/rbenv/rbenv#readme
  [definitions]: https://github.com/rbenv/ruby-build/tree/master/share/ruby-build
  [wiki]: https://github.com/rbenv/ruby-build/wiki
  [build-env]: https://github.com/rbenv/ruby-build/wiki#suggested-build-environment
  [issue tracker]: https://github.com/rbenv/ruby-build/issues
  [cruby]: https://www.ruby-lang.org/
  [truffleruby]: https://truffleruby.dev/
  [picoruby]: https://github.com/picoruby/picoruby#readme
  [mruby]: https://mruby.org/
  [jruby]: https://www.jruby.org/
  [ruby-install]: https://github.com/postmodern/ruby-install#readme
