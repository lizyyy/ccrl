---
title: Advanced (injectManifest) | Guide
---

# Advanced (injectManifest)

With this service worker `strategy` you can build your own service worker.

The `vite-plugin-pwa` plugin will compile your custom service worker and inject its service worker's precache manifest.

By default, the plugin will assume the `service worker` source code is located at the `Vite's public` folder with the name `sw.js`, that's, it will search in the following file: `/public/sw.js`. 

If you want to change the location and/or the service worker name, you will need to change the following plugin options:
- `srcDir`: **must** be relative to the project root folder 
- `filename`: including the file extension and **must** be relative to the `srcDir` folder

For example, if your service worker is located at `/src/my-sw.js` you must configure it using:
```ts
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    VitePWA({
      strategies: 'injectManifest',
      srcDir: 'src',
      filename: 'my-sw.js'
    })
  ]
})
```

## Custom Service worker

We recommend you to use [Workbox](https://developers.google.com/web/tools/workbox) to build your service worker instead using `importScripts`, you will need to include `workbox-*` dependencies as `dev dependencies` to your project.

### Plugin Configuration

You **must** configure `strategies: 'injectManifest'` in `vite-plugin-pwa` plugin options in your `vite.config.ts` file:

```ts
VitePWA({
  strategies: 'injectManifest',
})
```

### Service Worker Code

Your custom service worker (`public/sw.js`) should have at least this code (you also need to install `workbox-precaching` as `dev dependency` to your project):
```js
import { precacheAndRoute } from 'workbox-precaching'

precacheAndRoute(self.__WB_MANIFEST)
```

### Cleanup Outdated Caches

<CleanupOutdatedCaches />

<InjectManifestCleanupOutdatedCaches />

### Generate SW Source Map

<InjectManifestSourceMap />

## Auto Update Behavior

If you need your custom service worker works with `Auto Update` behavior, you need to change the plugin configuration options and add some custom code to your service worker code.

### Plugin Configuration

You must configure `registerType: 'autoUpdate'` to `vite-plugin-pwa` plugin options in your `vite.config.ts` file:

```ts
VitePWA({
  registerType: 'autoUpdate'
})
```

### Service Worker Code

You **must** include in your service worker code at least this code (you also need to install `workbox-core` as `dev dependency` to your project):

```js
import { clientsClaim } from 'workbox-core'

self.skipWaiting()
clientsClaim()
```

## Prompt For Update Behavior

If you need your custom service worker works with `Prompt For Update` behavior, you need to change your service worker code.

### Service Worker Code

You need to include on your service worker at least this code:

```js
self.addEventListener('message', (event) => {
  if (event.data && event.data.type === 'SKIP_WAITING')
    self.skipWaiting()
})
```

## TypeScript Support

You can use TypeScript to write your custom service worker. To resolve service worker types, just add `WebWorker` to `lib` entry on your `tsconfig.json` file:

```json
{
  "compilerOptions": {
    "lib": ["ESNext", "DOM", "WebWorker"]
  }
}
```

### Plugin Configuration

We recommend you to put your custom service worker inside `src` directory.

You need to configure `strategies: 'injectManifest'`, `srcDir: 'src'` and `filename: 'sw.ts'` plugin options in your `vite.config.ts` file, configure both options with the directory and the name of your custom service worker properly:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts'
})
```

::: info Registration filename
When you use a `.ts` file as your service worker source (e.g. `sw.ts`), the plugin will compile it and output a `.js` file. The service worker will be **registered as `sw.js`** in the browser. You don't need to do anything special — the plugin handles the extension conversion automatically.
:::

### Service Worker Code

You need to define `self` scope with `ServiceWorkerGlobalScope`:

```ts
import { precacheAndRoute } from 'workbox-precaching'

declare let self: ServiceWorkerGlobalScope

precacheAndRoute(self.__WB_MANIFEST)
```

## Custom Service Worker Build Options <Badge type="tip" text="v0.18.0+" />

Since the plugin runs a separate Vite build for your custom service worker when using `injectManifest`, you can customize that build independently from your application build. All options below are configured inside `injectManifest`:

### Minify

By default the service worker build inherits Vite's `build.minify` option. You can override it:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    minify: false
  }
})
```

### Source Map

By default the service worker build inherits Vite's `build.sourcemap` option. You can generate source maps for your service worker only, without enabling them for the whole application:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    sourcemap: true
  }
})
```

### Build Target

By default the service worker build inherits Vite's `build.target` option. You can override it:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    target: 'es2017'
  }
})
```

### Workbox Module Logs

By default, Workbox module logs are stripped in production builds (via `process.env.NODE_ENV`). If you want to keep Workbox logs in your production service worker for debugging purposes:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    enableWorkboxModulesLogs: true
  }
})
```

### Environment Options <Badge type="tip" text="v0.19.6+" />

You can configure `envDir` and `envPrefix` for the service worker build independently. By default, both inherit from Vite's configuration. You can use `import.meta.env.MODE`, `import.meta.env.DEV`, and `import.meta.env.PROD` inside your service worker:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    envOptions: {
      envDir: './env',
      envPrefix: 'SW_'
    }
  }
})
```

### Rollup Format

By default the service worker is built as an ES module (`'es'`). If you need an IIFE bundle instead:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    rollupFormat: 'iife'
  }
})
```

## Build Plugins <Badge type="tip" text="v0.18.0+" />

Since `v0.18.0`, you can add custom Vite and/or Rollup plugins to the service worker build using `injectManifest.buildPlugins`:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts',
  injectManifest: {
    buildPlugins: {
      vite: [
        // Vite plugins for the SW build
      ],
      rollup: [
        // Rollup plugins for the SW build
      ]
    }
  }
})
```

::: warning
Don't share plugin instances between the application and the service worker build — you need to create new plugin instances for each.
:::

::: details Migrating from deprecated `plugins` / `vitePlugins`

**`vitePlugins`** (deprecated): used to filter which Vite plugin IDs are included in the Rollup build. Replace with `buildPlugins.vite` for Vite plugins or `buildPlugins.rollup` for Rollup plugins.

**`plugins`** (deprecated since v0.15.0): used to add Rollup plugins to the service worker build. Replace with `buildPlugins.rollup`. Note that if `buildPlugins.rollup` is configured, the `plugins` option is ignored.

```ts
// Before (deprecated)
VitePWA({
  injectManifest: {
    plugins: [myRollupPlugin()]
  }
})

// After
VitePWA({
  injectManifest: {
    buildPlugins: {
      rollup: [myRollupPlugin()]
    }
  }
})
```
:::
