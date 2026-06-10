---
title: PWA Assets Generation | Guide
---

# PWA Assets Generation

`vite-plugin-pwa` can automatically generate PWA icons (favicon, transparent, maskable, apple touch, apple splash screens) from a single source image. This feature is powered by the optional peer dependency [`@vite-pwa/assets-generator`](https://github.com/vite-pwa/assets-generator).

::: warning Experimental
This feature is experimental. The API may change in future releases.
:::

## Installation

```bash
npm install -D @vite-pwa/assets-generator
```

## Overview

The PWA assets integration supports two configuration modes:

- **Config file mode** — reads a `pwa-assets.config.{js,ts,mjs,cjs,cts,mts}` file from your project root
- **Inline mode** — configuration is provided directly in the `VitePWA()` plugin options

Both modes generate icons at build time and inject the corresponding `<link>` tags into your `index.html`. In dev mode, icons are served on-the-fly via middleware and head links are pushed through WebSocket.

## Config File Mode

Create a `pwa-assets.config.ts` in your project root:

```ts
// pwa-assets.config.ts
import {
  createAppleSplashScreens,
  defineConfig,
  minimal2023Preset,
} from '@vite-pwa/assets-generator/config'

export default defineConfig({
  headLinkOptions: {
    preset: '2023',
  },
  preset: {
    ...minimal2023Preset,
    appleSplashScreens: createAppleSplashScreens({
      padding: 0.3,
      resizeOptions: { fit: 'contain', background: 'white' },
      darkResizeOptions: { fit: 'contain', background: 'black' },
      linkMediaOptions: {
        log: true,
        addMediaScreen: true,
        basePath: '/',
        xhtml: true,
      },
    }, ['iPad Air 9.7"']),
  },
  images: 'public/favicon.svg',
})
```

Then enable it in your `vite.config.ts`:

```ts
// vite.config.ts
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    VitePWA({
      pwaAssets: {
        config: true,
      },
      manifest: {
        name: 'My App',
        short_name: 'My App',
        theme_color: '#ffffff',
      },
    }),
  ],
})
```

When `config` is `true`, the plugin searches for a config file in the project root:
- `pwa-assets.config.js`
- `pwa-assets.config.mjs`
- `pwa-assets.config.cjs`
- `pwa-assets.config.ts`
- `pwa-assets.config.cts`
- `pwa-assets.config.mts`

You can also pass a string path (relative to root): `config: 'custom-pwa-assets.config.ts'`.

::: warning
When `config` is enabled, the inline `preset` and `image` options are ignored.
:::

## Inline Mode

If you prefer not to create a separate config file, pass the preset and image directly:

```ts
// vite.config.ts
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    VitePWA({
      pwaAssets: {
        image: 'public/favicon.svg',
        preset: 'minimal-2023',
      },
    }),
  ],
})
```

### Custom inline preset

You can also provide a full preset object with custom sizes:

```ts
VitePWA({
  pwaAssets: {
    image: 'public/favicon.svg',
    preset: {
      transparent: {
        sizes: [48, 72, 96, 144, 192, 256, 384, 512],
        favicons: [
          [16, 'favicon-16x16.png'],
          [32, 'favicon-32x32.png'],
          [48, 'favicon.ico'],
        ],
      },
      maskable: {
        sizes: [192, 512],
        padding: 0,
      },
      apple: {
        sizes: [120, 152, 167, 180, 1024],
      },
    },
  },
})
```

Setting `preset: false` disables PWA assets generation (when `config` is also disabled).

## Source Image

The source image can be an SVG or PNG file. The path is resolved relative to the project root (or relative to the config file when using config file mode).

- **Config file mode**: set `images` in `pwa-assets.config.ts`
- **Inline mode**: set `image` in `pwaAssets` options (defaults to `public/favicon.svg`)

## Manifest Icons Override

By default, generated icons are **not** injected into your `manifest.icons` entry. Enable `overrideManifestIcons` to let the plugin populate `manifest.icons` automatically:

```ts
VitePWA({
  pwaAssets: {
    config: true,
    overrideManifestIcons: true,
  },
  manifest: {
    name: 'My App',
    short_name: 'My App',
    theme_color: '#ffffff',
    // no `icons` entry needed — the plugin will inject generated icons
  },
})
```

Override behavior:

| Manifest config | `overrideManifestIcons` | Result |
|---|---|---|
| No `manifest` option | any | Icons not injected (`false`) |
| `manifest` without `icons` | any | Icons **auto-injected** (`true`) |
| `manifest` with `icons` | `false` (default) | User's `icons` preserved |
| `manifest` with `icons` | `true` | User's `icons` **replaced** |

## HTML Head Injection

The plugin automatically injects `<link>` tags for generated icons and a `<meta name="theme-color">` tag into `index.html` at build time. This is controlled by two options:

```ts
VitePWA({
  pwaAssets: {
    includeHtmlHeadLinks: true, // default: true
    injectThemeColor: true,    // default: true
    htmlPreset: '2023',        // default: '2023'
  },
})
```

- `includeHtmlHeadLinks` — set to `false` to skip injecting icon `<link>` tags (useful when you manage them manually or via virtual modules)
- `injectThemeColor` — set to `false` to skip the `<meta name="theme-color">` tag
- `htmlPreset` — controls which icon links are generated (`'2023'` or `'minimal'`), see [assets-generator presets](https://vite-pwa-org.netlify.app/assets-generator/#preset-minimal-2023)

In dev mode, head links are pushed to the browser via WebSocket and injected client-side.

## Virtual Modules

::: warning
These virtual modules are primarily intended for **framework integrations** and advanced use cases. Most applications do not need to import them directly — the plugin handles HTML injection automatically.
:::

Two virtual modules are available for programmatic access to generated assets:

### `virtual:pwa-assets/head`

Returns the head links and theme color data:

```ts
import { pwaAssetsHead } from 'virtual:pwa-assets/head'

// pwaAssetsHead.links — array of { rel, href, sizes?, type?, media? }
// pwaAssetsHead.themeColor — { name, content } | undefined
```

### `virtual:pwa-assets/icons`

Returns the generated icons categorized by type:

```ts
import { pwaAssetsIcons } from 'virtual:pwa-assets/icons'

// pwaAssetsIcons.favicon       — Record<string, PWAAssetIcon<FaviconLink>>
// pwaAssetsIcons.transparent   — Record<string, PWAAssetIcon<HtmlLink>>
// pwaAssetsIcons.maskable      — Record<string, PWAAssetIcon<HtmlLink>>
// pwaAssetsIcons.apple         — Record<string, PWAAssetIcon<HtmlLink>>
// pwaAssetsIcons.appleSplashScreen — Record<string, PWAAssetIcon<AppleSplashScreenLink>>
```

Each `PWAAssetIcon` is an `IconAsset` without the `buffer` property (no binary data in the virtual module).

### TypeScript

Add the type declaration to your `tsconfig.json`:

```json
{
  "compilerOptions": {
    "types": [
      "vite/client",
      "vite-plugin-pwa/pwa-assets"
    ]
  }
}
```

## All `pwaAssets` Options

| Option | Type | Default | Description |
|---|---|---|---|
| `disabled` | `boolean` | `false` | Disable PWA assets generation entirely |
| `config` | `string \| boolean` | `false` | Enable config file mode (`true`) or specify a custom path |
| `preset` | `false \| BuiltInPreset \| Preset` | `'minimal-2023'` | Preset for icon generation (ignored when `config` is enabled) |
| `image` | `string` | `'public/favicon.svg'` | Source image path (ignored when `config` is enabled) |
| `htmlPreset` | `HtmlLinkPreset` | `'2023'` | Preset for HTML head links (ignored when `config` is enabled) |
| `includeHtmlHeadLinks` | `boolean` | `true` | Inject icon `<link>` tags into `index.html` |
| `overrideManifestIcons` | `boolean` | `false` | Replace `manifest.icons` with generated icons |
| `injectThemeColor` | `boolean` | `true` | Inject `<meta name="theme-color">` into `index.html` |
| `integration` | `object` | — | For framework integrations only (`baseUrl`, `publicDir`, `outDir`) |

## Running the Example

The repository includes a complete example under `examples/assets-generator/` with four build variants:

```bash
# Config file mode with SVG source (default)
cd examples/assets-generator
pnpm install
pnpm build

# Config file mode with PNG source
pnpm build:png

# Inline mode with SVG source
pnpm build:inline:svg

# Inline mode with PNG source
pnpm build:inline:png
```

Dev mode variants are also available:

```bash
pnpm dev            # config + svg
pnpm dev:png        # config + png
pnpm dev:inline:svg # inline + svg
pnpm dev:inline:png # inline + png
```

## Related

- [Static assets handling](/guide/static-assets) — configuring service worker precache for existing assets
- [`@vite-pwa/assets-generator` CLI](https://vite-pwa-org.netlify.app/assets-generator/cli.html) — standalone icon generation tool
- [PWA Minimal Requirements](/guide/pwa-minimal-requirements) — what a PWA needs to be installable
