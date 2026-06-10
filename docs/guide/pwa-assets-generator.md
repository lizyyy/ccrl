---
title: PWA Assets Generator | Guide
---

# PWA Assets Generator

::: info
This feature is **experimental**. The `pwaAssets` option on `VitePWA` plugin may change in future releases.
:::

`vite-plugin-pwa` can automatically generate all the PWA assets (favicons, apple touch icons, maskable icons, and manifest icons) from a single source image. This is powered by the [`@vite-pwa/assets-generator`](https://github.com/vite-pwa/assets-generator) package.

Instead of manually creating icons at every required size and maintaining them in your `public` directory, you provide one high-quality source image (SVG or PNG) and the plugin handles the rest — at both dev time and build time.

## Installation

You need to install `@vite-pwa/assets-generator` as a dev dependency:

```shell
pnpm add -D @vite-pwa/assets-generator
```

## Configuration Modes

There are two ways to configure PWA assets generation:

1. **Inline mode** — configure everything directly in the `pwaAssets` option of `VitePWA()`
2. **Config file mode** — use an external `pwa-assets.config.ts` file for advanced configuration

### Inline Mode

The simplest approach: specify your source image (and optionally a preset) directly in `vite.config.ts`:

```ts
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    VitePWA({
      manifest: {
        name: 'My App',
        short_name: 'MyApp',
        theme_color: '#ffffff',
      },
      pwaAssets: {
        image: 'public/favicon.svg',
      },
    }),
  ],
})
```

With this minimal configuration, the plugin uses the `minimal-2023` preset and the `2023` HTML link preset by default. These defaults generate:
- A favicon (`.ico`)
- Transparent icons at `64x64`, `192x192`, `512x512`
- Maskable icons at `512x512`
- An Apple touch icon at `180x180`

You can also specify a custom preset inline:

```ts
pwaAssets: {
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
  image: 'public/favicon.svg',
}
```

Or use a PNG source image instead of SVG:

```ts
pwaAssets: {
  image: 'public/logo.png',
}
```

### Config File Mode

For advanced configuration (e.g. Apple splash screens), use an external config file. Set `config: true` in the plugin options:

```ts
// vite.config.ts
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    VitePWA({
      manifest: {
        name: 'My App',
        short_name: 'MyApp',
        theme_color: '#ffffff',
      },
      pwaAssets: {
        config: true,
        overrideManifestIcons: true,
      },
    }),
  ],
})
```

Then create a `pwa-assets.config.ts` in your project root:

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

The plugin will automatically look for a config file with any of these names:
- `pwa-assets.config.js`
- `pwa-assets.config.mjs`
- `pwa-assets.config.cjs`
- `pwa-assets.config.ts`
- `pwa-assets.config.cts`
- `pwa-assets.config.mts`

You can also pass a custom path: `config: 'config/my-pwa-assets.config.ts'`.

::: warning
When using config file mode, the `preset`, `image`, and `htmlPreset` options in the inline `pwaAssets` configuration are **ignored** — the config file takes precedence.
:::

## Options Reference

All options available under `VitePWA({ pwaAssets: { ... } })`:

| Option | Type | Default | Description |
|---|---|---|---|
| `disabled` | `boolean` | `false` | Disable PWA assets generation entirely |
| `config` | `string \| boolean` | `false` | Enable config file mode (`true` = auto-detect, string = path) |
| `preset` | `false \| BuiltInPreset \| Preset` | `'minimal-2023'` | The icon preset. Ignored when `config` is enabled |
| `image` | `string` | `'public/favicon.svg'` | Source image path. Ignored when `config` is enabled |
| `htmlPreset` | `HtmlLinkPreset` | `'2023'` | Head link preset (`'2023'` or `'minimal'`). Ignored when `config` is enabled |
| `overrideManifestIcons` | `boolean` | `false` | Override `manifest.icons` with generated icons |
| `includeHtmlHeadLinks` | `boolean` | `true` | Inject favicon/apple-touch-icon links into HTML `<head>` |
| `injectThemeColor` | `boolean` | `true` | Inject `<meta name="theme-color">` into HTML `<head>` |

## Manifest Icon Override

By default, if your `manifest` option already includes an `icons` array, the generated icons will **not** replace it. You can change this with the `overrideManifestIcons` option.

The override logic works as follows:

| `manifest` value | `manifest.icons` present? | `overrideManifestIcons` | Result |
|---|---|---|---|
| `false` / not set | — | any | Icons **not** injected |
| object | No | any | Icons **always** injected (auto-detected) |
| object | Yes | `false` (default) | Icons **not** overridden |
| object | Yes | `true` | Icons **overridden** |

When icons are injected, they are generated from the same source image and preset used for the other assets. This means you can omit `icons` from your `manifest` option entirely and let the plugin handle it:

```ts
VitePWA({
  manifest: {
    name: 'My App',
    short_name: 'MyApp',
    theme_color: '#ffffff',
    // no `icons` needed — auto-generated from pwaAssets
  },
  pwaAssets: {
    image: 'public/favicon.svg',
    overrideManifestIcons: true,
  },
})
```

## Virtual Modules

The plugin exposes two virtual modules that give you programmatic access to the generated assets at runtime.

::: tip
To get TypeScript support for these virtual modules, add `vite-plugin-pwa/pwa-assets` to the `types` array in your `tsconfig.json`:
```json
{
  "compilerOptions": {
    "types": ["vite-plugin-pwa/pwa-assets"]
  }
}
```
:::

### `virtual:pwa-assets/head`

Exports the resolved HTML head data (favicon links and theme-color meta) so you can handle them programmatically instead of relying on automatic HTML injection:

```ts
import { pwaAssetsHead } from 'virtual:pwa-assets/head'

// pwaAssetsHead.links — array of link objects:
//   { href, rel, type?, sizes?, media?, id? }
//
// pwaAssetsHead.themeColor — optional theme color metadata:
//   { name: 'theme-color', content: '#ffffff' }

// Example: dynamically inject links into the DOM
for (const link of pwaAssetsHead.links) {
  const el = document.createElement('link')
  el.setAttribute('rel', link.rel)
  el.setAttribute('href', link.href)
  if (link.sizes) el.setAttribute('sizes', link.sizes)
  if (link.type) el.setAttribute('type', link.type)
  document.head.appendChild(el)
}
```

### `virtual:pwa-assets/icons`

Exports categorized icon metadata, useful for building custom install prompts or debugging:

```ts
import { pwaAssetsIcons } from 'virtual:pwa-assets/icons'

// pwaAssetsIcons contains:
//   favicon      — favicon icon records
//   transparent  — transparent PNG icons
//   maskable     — maskable PNG icons
//   apple        — apple touch icons
//   appleSplashScreen — apple splash screen images (if configured)

console.log('Transparent icons:', pwaAssetsIcons.transparent)
console.log('Maskable icons:', pwaAssetsIcons.maskable)
```

### Using Both Together

Here is a complete example combining both virtual modules with service worker registration:

```ts
import { pwaAssetsHead } from 'virtual:pwa-assets/head'
import { pwaAssetsIcons } from 'virtual:pwa-assets/icons'
import { pwaInfo } from 'virtual:pwa-info'
import { registerSW } from 'virtual:pwa-register'

console.log('PWA Info:', pwaInfo)
console.log('Head links:', pwaAssetsHead)
console.log('Icons:', pwaAssetsIcons)

registerSW({ immediate: true })
```

## Development Support

PWA asset generation works during development when `devOptions.enabled` is `true`. The plugin:

- **Serves generated icons on-the-fly** via dev server middleware (no disk writes during dev)
- **Supports HMR** — if you modify the `pwa-assets.config.ts` file, the virtual modules are invalidated and the browser receives updated assets
- **Injects HTML head links** into the dev server HTML response, just like in production

```ts
VitePWA({
  devOptions: {
    enabled: true,
  },
  pwaAssets: {
    image: 'public/favicon.svg',
  },
})
```

## Example

A full working example is available in the repository under [`examples/assets-generator`](https://github.com/antfu/vite-plugin-pwa/tree/main/examples/assets-generator). It demonstrates both inline and config-file modes with SVG and PNG sources.

To run it locally:

```shell
# Clone and set up
git clone https://github.com/antfu/vite-plugin-pwa.git
cd vite-plugin-pwa
pnpm install
pnpm run build

# Run with config file (SVG source)
pnpm -C examples/assets-generator dev

# Run with config file (PNG source)
pnpm -C examples/assets-generator dev:png

# Run inline mode (SVG source)
pnpm -C examples/assets-generator dev:inline:svg

# Run inline mode (PNG source)
pnpm -C examples/assets-generator dev:inline:png
```

The example also provides `build` and `preview` scripts for each mode (e.g. `build:inline:svg`, `preview:png`).
