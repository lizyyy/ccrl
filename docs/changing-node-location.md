# Switching To `n` Managed Node.js

If you already have Node.js installed to a different root than `n` uses, you can easily end up with multiple copies of node (and npm, and npx, and globally installed packages!). Some common situations are you already had Node.js installed using your Linux package manager, or using another node version manager, or using say Homebrew. The two main ways you might resolve this are:

- uninstall from the old location, then let `n` manage the install to its own prefix
- put the `bin` directory that `n` uses earlier in the `PATH` environment variable, so the `n` installed node is found first

The simplest setup to understand is the first one: just have one copy of `node` on your `PATH`.

## Understanding "installed" vs "active"

When `n` installs a Node.js version it copies the files into its own prefix (by default `/usr/local`). That is the **installed** location. But the **active** node—the one your shell actually runs when you type `node`—is whatever `PATH` resolves first. If another Node.js prefix appears earlier in `PATH`, the active and installed versions diverge:

```
 installed : v20.18.1 to /usr/local/bin/node     ← n wrote here
    active : v22.4.0  at /opt/homebrew/bin/node   ← but PATH finds this first
```

This mismatch is the root cause of most "I installed a version but nothing changed" confusion. The walkthrough below shows how to detect it and how to fix it.

## Walk-through: switching from Homebrew on macOS

This example uses a Mac with Apple Silicon, where Homebrew's prefix is `/opt/homebrew`. The `n` default prefix is `/usr/local`. The two prefixes at play are:

| | prefix | `bin` on `PATH` |
|---|---|---|
| **old** (Homebrew) | `/opt/homebrew` | `/opt/homebrew/bin` |
| **new** (`n`) | `/usr/local` | `/usr/local/bin` |

If you use a different old prefix (e.g. `/usr/local` from an Intel Mac, or `~/.nvm/versions/node/...`), the commands are the same—just substitute your paths.

### Step 1 — Inventory your current global npm packages

Before touching anything, record what is installed globally under the **old** prefix. You will need this list later to reinstall under `n`.

```console
% npm prefix --global
/opt/homebrew

% npm list --global
/opt/homebrew/lib
├── @shadowspawn/forest-arborist@12.0.0
├── typescript@5.5.3
└── npm@10.8.1
```

Write down or copy the package names (excluding `npm` itself, which ships with Node.js). For example:

```
@shadowspawn/forest-arborist
typescript
```

> **Why exclude `npm`?** `n` installs `npm` as part of the Node.js tarball. You will upgrade it again afterwards if you want a newer version.

### Step 2 — Install `n` and a first Node.js version

```console
% brew install n
% n lts
  installing : node-v20.18.1
       mkdir : /usr/local/n/versions/node/20.18.1
       fetch : https://nodejs.org/dist/v20.18.1/node-v20.18.1-darwin-arm64.tar.xz
     copying : node/20.18.1
   installed : v20.18.1 to /usr/local/bin/node
      active : v22.4.0 at /opt/homebrew/bin/node
```

Notice the output: `n` reports both where it **installed** and what is currently **active**. They differ because `/opt/homebrew/bin` still comes before `/usr/local/bin` in `PATH`.

Confirm the overlap:

```console
% command -v node
/opt/homebrew/bin/node
% command -v npm
/opt/homebrew/bin/npm
% which -a node
/opt/homebrew/bin/node
/usr/local/bin/node
```

### Step 3 — Run `n doctor` to diagnose the mismatch

`n doctor` runs a set of checks and flags common problems. At this stage you should expect warnings:

```console
% n doctor

...

CHECKS

Checking n install destination is in PATH...
good

Checking n install destination priority in PATH...
⚠️ There is a version of node installed which will be found in PATH before the n installed version.

Checking npm install destination...
⚠️ There is an active version of npm shadowing the version installed by n. Check order of entries in PATH.
   installed : /usr/local/bin/npm
      active : /opt/homebrew/bin/npm

Checking prefix folders...
good

Checking permissions for cache folder...
good

Checking permissions for install folders...
good

Checking mirror is reachable...
good
```

The two warnings tell you exactly what to fix: the Homebrew `node` and `npm` are shadowing the ones `n` just installed.

### Step 4 — Remove the old Node.js installation

Work through the old location in order: global packages first, then `npm` itself, then the Homebrew formula.

```console
# remove each global package you noted in Step 1
npm uninstall --global @shadowspawn/forest-arborist
npm uninstall --global typescript

# remove the npm that was bootstrapped by Homebrew's node
npm uninstall --global npm

# finally, remove the Homebrew node formula
brew uninstall node
```

> **Why uninstall packages before removing node?** `npm uninstall --global` cleans up the package files **and** their metadata under the old prefix. If you just `brew uninstall node`, orphan files can remain in `/opt/homebrew/lib/node_modules/`.

### Step 5 — Verify the switch

Open a new shell (or `hash -r` / `rehash` to clear your shell's command cache), then confirm the active binaries are now the `n`-managed ones:

```console
% command -v node
/usr/local/bin/node
% command -v npm
/usr/local/bin/npm
% command -v npx
/usr/local/bin/npx
```

Run `n doctor` again—every check should now pass:

```console
% n doctor

...

CHECKS

Checking n install destination is in PATH...
good

Checking n install destination priority in PATH...
good

Checking npm install destination...
good

Checking prefix folders...
good

Checking permissions for cache folder...
good

Checking permissions for install folders...
good

Checking mirror is reachable...
good
```

### Step 6 — Reinstall your global npm packages

Using the list from Step 1, reinstall under the new prefix:

```console
% npm prefix --global
/usr/local

% npm install --global npm@latest
% npm install --global @shadowspawn/forest-arborist
% npm install --global typescript

% npm list --global
/usr/local/lib
├── @shadowspawn/forest-arborist@12.0.0
├── typescript@5.5.3
└── npm@10.8.1
```

You are done. `n` now fully manages your Node.js, and all your previous global packages are restored under the same prefix.

## Quick reference: the six steps

| # | Action | Key command |
|---|--------|-------------|
| 1 | Inventory old global packages | `npm list --global` |
| 2 | Install `n` + first Node.js | `brew install n && n lts` |
| 3 | Diagnose the overlap | `n doctor` |
| 4 | Remove old installation | `npm uninstall -g ...` then `brew uninstall node` |
| 5 | Verify the switch | `command -v node` + `n doctor` (all green) |
| 6 | Reinstall global packages | `npm install -g ...` |

## Adapting for other setups

- **nvm** — old prefix is something like `~/.nvm/versions/node/v22.4.0`. Use `nvm uninstall <version>` in Step 4 instead of `brew uninstall`.
- **fnm** — old prefix is under `~/.local/share/fnm/aliases/default`. Use `fnm uninstall <version>`.
- **Linux apt / yum** — old prefix is usually `/usr`. Use `apt remove nodejs` or `dnf remove nodejs`.
- **Intel Mac Homebrew** — old prefix is `/usr/local` (same as `n`'s default!). In this case the overlap is actually helpful: `n` will overwrite the Homebrew binaries in place. You may still want to `brew uninstall node` to avoid Homebrew's `brew upgrade` silently replacing your `n`-managed version.
