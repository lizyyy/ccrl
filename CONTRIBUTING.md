# Contributing Guide

Hi! We are really excited that you are interested in contributing to `vite-plugin-pwa`. Before submitting your contribution, please make sure to take a moment and read through the following guide.

Refer also to https://github.com/antfu/contribute.
## Set up your local development environment

The `vite-plugin-pwa` repo is a monorepo using pnpm workspaces. The package manager used to install and link dependencies must be [pnpm](https://pnpm.io/).

To develop and test the `vite-plugin-pwa` package:

1. Fork the `vite-plugin-pwa` repository to your own GitHub account and then clone it to your local device.

2. Ensure using the latest Node.js (16.x), from version 0.16.0 `vite-plugin-pwa` requires Node.js 16.x.

3. `vite-plugin-pwa` uses pnpm v8. If you are working on multiple projects with different versions of pnpm, it's recommend to enable [Corepack](https://github.com/nodejs/corepack) by running `corepack enable`.

4. Check out a branch where you can work and commit your changes:
```shell
git checkout -b my-new-branch
```

5. Run `pnpm i` in `vite-plugin-pwa`'s root folder

6. Run `pnpm run build` in `vite-plugin-pwa`'s root folder.

## Testing changes

The `vite-plugin-pwa` repo includes a set of examples where you can test the changes (you can find them on examples folder), you should check your changes against each framework using the `cli` for running examples:
- `pnpm run examples`: select `vue` framework and default options on the cli (you can also test another options)
- `pnpm run examples`: select `react` framework and default options on the cli (you can also test another options)
- `pnpm run examples`: select `preact` framework and default options on the cli (you can also test another options)
- `pnpm run examples`: select `svelte` framework and default options on the cli (you can also test another options)
- `pnpm run examples`: select `sveltekit` framework and default options on the cli (you can also test another options)
- `pnpm run examples`: select `solid` framework and default options on the cli (you can also test another options)

> The default options from the `cli` are just to check your changes are not breaking major ui/app frameworks build: `generateSW` strategy, `Prompt for update` behavior and `Enable periodic SW updates` to `no`.

> If your changes are specific to some behavior, just use the corresponding option on the `cli`.

## Running tests

Before running tests, you'll need to install [Playwright](https://playwright.dev/) Chromium browser: `pnpm playwright install chromium`.

Run `pnpm run test` in root folder or inside each examples folder after build `vite-plugin-pwa`.

## Testing website docs changes

The docs site lives in the `docs/` folder and is built with VitePress. A full build runs through three stages — understanding this pipeline helps when you change docs content, PWA config, or the post-build scripts.

### Build pipeline

Running `pnpm docs:build` from the repo root (or `pnpm run build` inside `docs/`) executes:

1. **VitePress static build** — `vitepress build` compiles all Markdown into static HTML under `docs/.vitepress/dist/`. The PWA Vite plugin (`docs/scripts/pwa.ts`) is registered during this step so the manifest and icon assets are copied to the output directory.

2. **HTML post-processing** — `optimizePages()` in `docs/scripts/assets.ts` rewrites every generated `.html` file to inject font preconnect/preload hints, convert stylesheets to async-loading, add `<link rel="manifest">`, prefetch icons, and apply an accessibility fix (`tabindex="-1"` on `aria-hidden` elements).

3. **Service worker regeneration** — `buildEnd()` in `docs/scripts/build.ts` resolves a fresh Vite config with the `pwa()` plugin and calls the `vite-plugin-pwa` API's `generateSW()` to produce the final `sw.js` and Workbox precache manifest against the complete set of HTML files. This step runs via VitePress's `buildEnd` hook, ensuring the service worker sees the fully-rendered site.

Steps 2 and 3 are orchestrated by `docs/scripts/build.ts`, which is invoked both by the `buildEnd` hook during VitePress build and as a standalone `esno scripts/build.ts` call in the npm script.

### Build output

All build artifacts land in `docs/.vitepress/dist/`:

- Static HTML pages (post-processed)
- `sw.js` and `workbox-*.js` — service worker and precache manifest
- `manifest.webmanifest` — PWA manifest
- Bundled CSS/JS assets from VitePress

### Local verification

```bash
# Install dependencies (from repo root)
pnpm i

# Build the plugin first (docs depend on workspace package)
pnpm run build

# Dev server with hot reload — for content edits
pnpm docs

# Full production build
pnpm docs:build

# Build and serve locally to verify the output (including service worker)
pnpm docs:serve
# or
pnpm docs:preview
```

> **Tip**: The dev server (`pnpm docs`) does **not** run the post-build pipeline (HTML optimization and service worker generation). To verify PWA behavior or the final HTML output, use a full build (`pnpm docs:build`) followed by `pnpm docs:serve`.

> No credentials or environment variables are required to build the docs site locally. Algolia search is configured but will gracefully no-op without valid keys.
