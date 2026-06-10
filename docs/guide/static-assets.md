---
title: Static assets handling | Guide
---

# Static assets handling

`vite-plugin-pwa` provides several options that control which static assets end up in the service worker's precache manifest. Understanding each one's scope and target directory prevents duplicate entries and missing-resource errors.

## Who does what

| Option | Target directory | Purpose |
|---|---|---|
| `includeAssets` | `publicDir` | Glob patterns for extra public assets (favicons, fonts, SVGs, etc.) that are **not** listed in the manifest |
| `manifest.icons` | `publicDir` | Icon entries written into the Web App Manifest; automatically precached when `includeManifestIcons` is `true` (default) |
| `manifest.shortcuts[].icons` | `publicDir` | Shortcut icon entries; handled identically to `manifest.icons` |
| `globPatterns` | `dist` (build output) | Workbox-build patterns for **build-generated** files (`js`, `css`, `html`, images copied by Vite, etc.) |
| `additionalManifestEntries` | — | Manually specified `{ url, revision }` entries appended to the precache manifest; useful for resources hosted elsewhere or not covered by the other options |

::: info Key distinction
`includeAssets` and manifest icons are resolved against Vite's **`publicDir`** (default `public/`).
`globPatterns` is resolved against the **`dist`** build output folder by `workbox-build`.
They serve different directories and are complementary, not alternatives.
:::

## `includeAssets`

Use `includeAssets` to precache static files in `publicDir` that are **not** declared in the manifest — for example, favicons, web fonts, or SVG illustrations.

The value is a string or string array of glob patterns, resolved using [tinyglobby](https://github.com/SuperchupuDev/tinyglobby) with `cwd` set to `publicDir`.

```ts
VitePWA({
  includeAssets: [
    'favicon.ico',
    'fonts/**/*.woff2',
    'images/**/*.svg',
  ],
})
```

You do **not** need to repeat `manifest.icons` entries here — they are handled separately (see below).

### Leading-slash handling

Both `includeAssets` and manifest icon `src` values support paths with or without a leading `/`. Internally, the plugin strips any leading slash before globbing so that `tinyglobby` can match the file relative to `publicDir`:

```
"/favicon.svg"  →  stripped to "favicon.svg"  →  globbed from publicDir
"favicon.svg"   →  used as-is                →  globbed from publicDir
```

You can write whichever style you prefer — both resolve to the same file.

::: tip
The leading-slash stripping only affects **file lookup for precaching**. The original `src` value you write in `manifest.icons` is preserved verbatim in the generated `manifest.webmanifest`. For example, if you write `src: '/pwa-512x512.png'`, the manifest JSON will contain `"/pwa-512x512.png"`, while the precache entry URL will be `"pwa-512x512.png"` (without the slash). Both work correctly at runtime because browsers resolve relative and root-relative icon URLs against the manifest's scope.
:::

## Manifest icons (`includeManifestIcons`)

When `includeManifestIcons` is `true` (the **default**), the plugin automatically collects icon paths from two sources in the `manifest` option:

1. **`manifest.icons[].src`** — the primary app icons
2. **`manifest.shortcuts[].icons[].src`** — icons for each shortcut entry

Each icon `src` is normalized (leading `/` stripped), deduplicated, and globbed from `publicDir`. The matched files are hashed (MD5) and added to the precache manifest with a `revision` field.

Set `includeManifestIcons: false` if you want to handle icon precaching yourself — for example, when icons are large and you prefer a network-first strategy for them:

```ts
VitePWA({
  includeManifestIcons: false,
  manifest: {
    icons: [
      { src: 'pwa-192x192.png', sizes: '192x192', type: 'image/png' },
      { src: 'pwa-512x512.png', sizes: '512x512', type: 'image/png' },
    ],
  },
})
```

## `globPatterns`

`globPatterns` tells `workbox-build` which **build-output** files (in `dist/`) to add to the precache manifest. The default value is:

```
**/*.{js,css,html}
```

This is configured under `workbox` (for `generateSW`) or `injectManifest` (for `injectManifest`):

```ts
// generateSW (default strategy)
VitePWA({
  workbox: {
    globPatterns: ['**/*.{js,css,html,ico,png,svg}'],
  },
})

// injectManifest
VitePWA({
  injectManifest: {
    globPatterns: ['**/*.{js,css,html,ico,png,svg}'],
  },
})
```

::: warning
If you customize `globPatterns`, you **MUST** include `js`, `css`, and `html` patterns, or the service worker will fail with **WorkboxError non-precached-url** at runtime.

`globPatterns` scans the **`dist`** folder — it does **not** touch `publicDir`. Use `includeAssets` for files in `publicDir`.
:::

## `additionalManifestEntries`

Use `additionalManifestEntries` to inject precache entries that cannot be discovered by globbing — for example, CDN-hosted resources or files generated outside the build:

```ts
VitePWA({
  workbox: {
    additionalManifestEntries: [
      { url: 'https://cdn.example.com/sprite.svg', revision: 'v2' },
      { url: 'legacy-page.html', revision: '1.0.0' },
    ],
  },
})
```

::: info Deduplication
If a file URL appears in both `additionalManifestEntries` and the resolved results of `includeAssets` / manifest icons, the manually specified entry takes priority — the duplicate from globbing is skipped. This lets you override the auto-generated `revision` for a specific asset if needed.
:::

## The manifest file itself

When a `manifest` option is configured, the plugin also adds the generated manifest file (default `manifest.webmanifest`) to the precache manifest. Its `revision` is computed from the MD5 hash of the serialized manifest JSON, so the service worker will re-fetch the manifest whenever its content changes.

## Processing order

Understanding the internal processing order (implemented in `src/assets.ts`) helps debug unexpected precache behavior:

1. **Collect** any user-provided `additionalManifestEntries`
2. **Collect** `includeAssets` glob patterns (strip leading `/` from each)
3. **Collect** `manifest.icons` and `manifest.shortcuts[].icons` `src` paths (if `includeManifestIcons` is `true`; strip leading `/`)
4. **Glob** all collected patterns from `publicDir` using `tinyglobby`
5. **Deduplicate** — remove files already present in `additionalManifestEntries`
6. **Hash** each remaining file (MD5) and push `{ url, revision }` entries
7. **Add the manifest file** itself with an MD5 hash of its JSON content
8. **Write** all entries to `workbox.additionalManifestEntries` or `injectManifest.additionalManifestEntries`

## Full React example

A complete `vite.config.ts` for a React PWA that demonstrates all the options above:

```ts
import react from '@vitejs/plugin-react'
import { defineConfig } from 'vite'
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    react(),
    VitePWA({
      registerType: 'autoUpdate',

      // 1. Extra public assets not in the manifest
      includeAssets: [
        'favicon.ico',
        'apple-touch-icon.png',
        'fonts/**/*.woff2',
      ],

      // 2. Manifest — icons are auto-precached by default
      manifest: {
        name: 'My React PWA',
        short_name: 'ReactPWA',
        theme_color: '#ffffff',
        icons: [
          {
            src: 'pwa-64x64.png',      // no leading / — works
            sizes: '64x64',
            type: 'image/png',
          },
          {
            src: '/pwa-192x192.png',    // leading / — also works (stripped internally)
            sizes: '192x192',
            type: 'image/png',
          },
          {
            src: 'pwa-512x512.png',
            sizes: '512x512',
            type: 'image/png',
            purpose: 'any',
          },
          {
            src: 'maskable-512x512.png',
            sizes: '512x512',
            type: 'image/png',
            purpose: 'maskable',
          },
        ],
        shortcuts: [
          {
            name: 'Dashboard',
            url: '/dashboard',
            icons: [{ src: 'shortcut-dashboard.png', sizes: '96x96' }],
          },
        ],
      },

      // 3. Build-output patterns (dist/)
      workbox: {
        globPatterns: ['**/*.{js,css,html,ico,png,svg,woff2}'],
        // 4. Manual entries for external/special resources
        // additionalManifestEntries: [
        //   { url: 'https://cdn.example.com/sprite.svg', revision: 'v1' },
        // ],
      },
    }),
  ],
})
```

With this configuration the precache manifest will contain:

| Source | Entries |
|---|---|
| `globPatterns` | All `.js`, `.css`, `.html`, `.ico`, `.png`, `.svg`, `.woff2` files in `dist/` |
| `manifest.icons` | `pwa-64x64.png`, `pwa-192x192.png`, `pwa-512x512.png`, `maskable-512x512.png` from `public/` |
| `manifest.shortcuts[].icons` | `shortcut-dashboard.png` from `public/` |
| `includeAssets` | `favicon.ico`, `apple-touch-icon.png`, matched `fonts/**/*.woff2` from `public/` |
| (automatic) | `manifest.webmanifest` |
