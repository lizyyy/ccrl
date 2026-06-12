# Tests

Automated tests for `n`, written with [Bats](https://github.com/bats-core/bats-core).

## Prerequisites

Install the JavaScript dev dependencies (Bats and its helper libraries) before
running any tests:

```sh
npm install
```

This installs `bats`, `bats-assert`, and `bats-support` into `node_modules/`.
The Docker Compose setup also relies on these — it volume-mounts them directly
into containers so every environment uses the same Bats version.

### System packages

Running tests on the **host** requires `bats` (available at
`node_modules/.bin/bats` after `npm install`) and whichever download tool the
tests exercise (`curl` or `wget`).

Running tests via **Docker Compose** requires a working Docker installation
(`docker` and `docker compose`). No extra packages are needed on the host —
each container image provides its own download tool.

## Quick Start

Run the full test suite across multiple environments:

```sh
npm test
```

This invokes `test/bin/run-all-tests`, which:

1. Runs all `.bats` files inside the **fedora-curl** container (Fedora, curl).
2. Runs all `.bats` files inside the **ubuntu-wget** container (Ubuntu, wget).
3. Runs all `.bats` files on the **host** system.

## Running Tests on the Host

Run all Bats tests on the current machine:

```sh
cd test
../node_modules/.bin/bats tests
```

Run a single test file:

```sh
cd test
../node_modules/.bin/bats tests/install-contents.bats
```

You can also use `npx bats` as a shorthand:

```sh
cd test
npx bats tests
npx bats tests/lookup.bats
```

## Running Tests with Docker Compose

Docker Compose is used to test `n` inside isolated Linux containers. The
advantage over plain `docker run` is that the `n` script, the test files, and
Bats itself are volume-mounted — changes to tests or to `bin/n` are reflected
immediately without rebuilding the container images.

### Available services

| Service        | Base image      | Download tool |
|----------------|-----------------|---------------|
| `ubuntu-curl`  | `ubuntu:latest` | wget (*)      |
| `ubuntu-wget`  | `ubuntu:latest` | curl (*)      |
| `fedora-curl`  | `fedora:latest` | curl          |

> (*) Note: the contents of `Dockerfile-ubuntu-curl` and
> `Dockerfile-ubuntu-wget` are currently swapped relative to their names. The
> service names describe the *intended* download tool.

### Run all tests in one container

```sh
cd test
docker compose run --rm ubuntu-curl bats /mnt/test/tests
docker compose run --rm ubuntu-wget bats /mnt/test/tests
docker compose run --rm fedora-curl bats /mnt/test/tests
```

### Run a single test file in one container

```sh
cd test
docker compose run --rm fedora-curl bats /mnt/test/tests/install-contents.bats
```

### Open a shell in a container (for debugging)

```sh
cd test
docker compose run --rm ubuntu-curl
  # inside the container:
  n --version
  bats /mnt/test/tests
```

### Building / rebuilding container images

The images are built automatically on first `docker compose run`. Rebuild them
after editing a Dockerfile:

```sh
cd test
docker compose build
# or build a single service:
docker compose build fedora-curl
```

## What Gets Mounted into Containers

Defined in `test/docker-base.yml` (shared by all services):

| Host path                              | Container path                        | Purpose                        |
|----------------------------------------|---------------------------------------|--------------------------------|
| `bin/n`                                | `/usr/local/bin/n`                    | The `n` script under test      |
| `test/tests/`                          | `/mnt/test/tests/`                    | Bats test files                |
| `node_modules/bats/bin/bats`           | `/usr/local/bin/bats`                 | Bats executable                |
| `node_modules/bats/libexec/bats-core`  | `/usr/local/libexec/bats-core`        | Bats core libraries            |
| `node_modules/bats/lib/bats-core`      | `/usr/local/lib/bats-core`            | Bats shell helpers             |
| `node_modules/bats-support`            | `/mnt/node_modules/bats-support`      | Bats support library           |
| `node_modules/bats-assert`             | `/mnt/node_modules/bats-assert`       | Bats assertion library         |

Bats is mounted directly out of `node_modules/` rather than installed inside
the container. This avoids needing `git` or `npm` in the image and guarantees
every environment runs the same Bats version.

## Network and Download Considerations

The tests exercise real download paths (`curl`, `wget`) against
`nodejs.org` to fetch Node.js version listings and binaries. Keep the
following in mind:

- **Internet access is required.** Several tests (e.g. `install-contents`,
  `install-versions`, `lookup`) make live network requests. They will fail
  without connectivity or if `nodejs.org` is unreachable.
- **Tests may be slow on poor connections.** Downloading actual Node.js
  tarballs can take time, especially on the first run when nothing is cached.
- **Offline tests** are grouped in `tests/offline.bats` and can be run in
  isolation when network access is unavailable:

  ```sh
  cd test
  ../node_modules/.bin/bats tests/offline.bats
  ```

- **Proxy debugging (optional).** You can intercept HTTP traffic with
  [mitmproxy](https://mitmproxy.org/) to inspect or debug download requests:

  ```sh
  # macOS (Homebrew)
  brew install mitmproxy
  ```

## Test Files

| File                                  | What it covers                           |
|---------------------------------------|------------------------------------------|
| `install-contents.bats`               | Installed file layout and contents       |
| `install-options.bats`                | Install flags and options                |
| `install-versions.bats`               | Installing specific Node.js versions     |
| `lookup.bats`                         | Version lookup from remote listings      |
| `ls.bats`                             | `n ls` — listing installed versions      |
| `lsr.bats`                            | `n lsr` — listing remote versions        |
| `offline.bats`                        | Tests that do not require network access |
| `run-which.bats`                      | `n which` / `n run` — resolving binaries |
| `uninstall.bats`                      | Removing installed Node.js versions      |
| `version-auto-priority.bats`          | Auto-detection version priority          |
| `version-resolve.bats`                | Resolving version specifiers             |
| `version-resolve-auto-engine.bats`    | Auto version from `engines` field        |
| `version-resolve-auto-file.bats`      | Auto version from `.n-node-version`      |
| `version-resolve-auto-nvmrc.bats`     | Auto version from `.nvmrc`               |

Shared helpers live in `tests/shared-functions.bash`.
