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

## TypeScript support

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

You need to configure `strategies: 'injectManifest'`, `srcDir: 'src'` and `filename: 'sw.ts'` plugin options in your `vite.config.ts` file:

```ts
VitePWA({
  strategies: 'injectManifest',
  srcDir: 'src',
  filename: 'sw.ts'
})
```

The plugin will compile your TypeScript service worker and output a `.js` file. The `filename` option will be automatically converted from `.ts` to `.js` for the final build output and service worker registration. For example, `filename: 'sw.ts'` will produce `sw.js` in the output directory, and the browser will register `sw.js`.

### Service Worker Code

You need to define `self` scope with `ServiceWorkerGlobalScope`:

```ts
import { precacheAndRoute } from 'workbox-precaching'

declare let self: ServiceWorkerGlobalScope

precacheAndRoute(self.__WB_MANIFEST)
```

## Service Worker Build Options

Since `v0.18.0`, the plugin uses a separate Vite build for the custom service worker. You can configure the following options under `injectManifest` to control the service worker build independently from your application build:

### `injectManifest.minify`

Controls whether the service worker build is minified. Defaults to Vite's `build.minify` option.

If you don't want to minify your service worker while keeping the application minified:

```ts
VitePWA({
  strategies: 'injectManifest',
  injectManifest: {
    minify: false
  }
})
```

### `injectManifest.sourcemap`

Controls whether a source map is generated for the service worker. Defaults to Vite's `build.sourcemap` option.

If you want to generate the source map only for your service worker (not the entire application):

```ts
VitePWA({
  strategies: 'injectManifest',
  injectManifest: {
    sourcemap: true
  }
})
```

### `injectManifest.enableWorkboxModulesLogs`

Controls whether Workbox modules' logs are kept in the service worker build. By default, the plugin uses `process.env.NODE_ENV` to determine whether to strip dead code (logs) from Workbox modules. Set to `true` to keep Workbox logs even in production builds:

```ts
VitePWA({
  strategies: 'injectManifest',
  injectManifest: {
    enableWorkboxModulesLogs: true
  }
})
```

### `injectManifest.envOptions`

Since `v0.19.6`, you can configure Vite's `envDir` and `envPrefix` options for the service worker build. This allows you to use environment variables (via `import.meta.env`) in your custom service worker:

```ts
VitePWA({
  strategies: 'injectManifest',
  injectManifest: {
    envOptions: {
      envDir: 'env',
      envPrefix: 'SW_'
    }
  }
})
```

## Service Worker Build Plugins

Since `v0.18.0`, you can add custom Rollup and/or Vite plugins to the service worker build via `injectManifest.buildPlugins`:

```ts
import myVitePlugin from 'my-vite-plugin'
import myRollupPlugin from 'my-rollup-plugin'

VitePWA({
  strategies: 'injectManifest',
  injectManifest: {
    buildPlugins: {
      vite: [myVitePlugin()],
      rollup: [myRollupPlugin()]
    }
  }
})
```

::: warning
Don't share plugins between the application and the service worker build. You need to include new plugin instances for each configuration.
:::

::: tip
The `injectManifest.vitePlugins` and `injectManifest.plugins` options are deprecated. Use `injectManifest.buildPlugins` instead. The `buildPlugins.vite` option replaces `vitePlugins`, and `buildPlugins.rollup` replaces `plugins`.
:::
