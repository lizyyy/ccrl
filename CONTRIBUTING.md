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

The documentation site lives in the `docs/` directory and is built with [VitePress](https://vitepress.dev/).

### How the build works

The `docs build` script (`pnpm run docs:build`) runs two stages:

1. **VitePress build** — `vitepress build` compiles the site into static HTML, CSS, and JS under `docs/.vitepress/dist/`.

2. **Post-build processing** (`docs/scripts/build.ts`) — this is the non-obvious part. After VitePress finishes, a `buildEnd` hook runs two additional steps in order:

   a. **HTML optimization** (`docs/scripts/assets.ts` → `optimizePages()`): rewrites every `.html` file in the dist folder to inject DNS-prefetch/preconnect hints for Google Fonts, convert stylesheets to preload-then-load patterns, add the PWA manifest link, prefetch theme icons, and fix `aria-hidden` accessibility attributes.

   b. **Service worker regeneration** (`vite-plugin-pwa` API → `generateSW()`): creates a temporary Vite config with the PWA plugin (`docs/scripts/pwa.ts`), resolves the `vite-plugin-pwa` plugin instance, and calls its `generateSW()` method. This **must** run after step (a) because the HTML files have changed — the service worker's precache manifest needs hashes that match the optimized HTML, not the original VitePress output.

### Local development

Start the VitePress dev server with hot reload:

```shell
pnpm run docs
```

### Building and previewing locally

Run a full production build (VitePress + post-processing):

```shell
pnpm run docs:build
```

Then serve the result locally to verify the optimized output and service worker behavior:

```shell
# Using VitePress's built-in server
pnpm run docs:preview

# Or using the `serve` package
pnpm run docs:serve
```

### Build artifacts

All output goes to `docs/.vitepress/dist/`. Key generated files:

| Path | Description |
|------|-------------|
| `docs/.vitepress/dist/**/*.html` | Optimized HTML pages (with injected preload/prefetch hints) |
| `docs/.vitepress/dist/sw.js` | Generated Workbox service worker |
| `docs/.vitepress/dist/workbox-*.js` | Workbox runtime bundle |
| `docs/.vitepress/dist/manifest.webmanifest` | PWA web app manifest |

> **Note:** The `docs/.vitepress/dist/` directory is git-ignored. Do not commit build artifacts.
