---
title: Development | Guide
---

# Development

From version `v0.11.13` you can use the service worker on development.

The PWA will not be registered, only the service worker logic, check the details for each strategy below.

::: warning
There will be only one single registration on the service worker precache manifest (`self.__WB_MANIFEST`) when necessary: `navigateFallback`.
:::

The service worker on development will be only available if `disabled` plugin option is not `true` and the `enabled` development option is `true`.

::: tip
In dev mode the service worker is registered at `<base>dev-sw.js?dev-sw` (e.g. `/dev-sw.js?dev-sw` when `base` is `/`), regardless of which strategy you use. The `--force` flag on `vite` is recommended so the dependency optimizer picks up workbox modules on the first run.
:::

## Plugin configuration

To enable the service worker on development, you only need to add the following options to the plugin configuration:

```ts
import { VitePWA } from 'vite-plugin-pwa'

export default defineConfig({
  plugins: [
    VitePWA({
      /* other options */
      /* enable sw on development */
      devOptions: {
        enabled: true
        /* other options */
      }
    })
  ]
})
```

## Type declarations

::: warning
Since version `0.12.4+`, the `webManifestUrl` has been deprecated, the plugin will use `navigateFallbackAllowlist` instead.
:::

```ts
/**
 * Development options.
 */
export interface DevOptions {
  /**
   * Should the service worker be available on development?.
   *
   * @default false
   */
  enabled?: boolean
  /**
   * The service worker type.
   *
   * @default 'classic'
   */
  type?: WorkerType
  /**
   * This option will enable you to not use the `runtimeConfig` configured on `workbox.runtimeConfig` plugin option.
   *
   * **WARNING**: this option will only be used when using `generateSW` strategy.
   *
   * @default false
   */
  disableRuntimeConfig?: boolean
  /**
   * This option will allow you to configure the `navigateFallback` when using `registerRoute` for `offline` support:
   * configure here the corresponding `url`, for example `navigateFallback: 'index.html'`.
   *
   * **WARNING**: this option will only be used when using `injectManifest` strategy.
   */
  navigateFallback?: string

  /**
   * This option will allow you to configure the `navigateFallbackAllowlist`: new option from version `v0.12.4`.
   *
   * Since we need at least the entry point in the service worker's precache manifest, we don't want the rest of the assets to be intercepted by the service worker.
   *
   * If you configure this option, the plugin will use it instead the default.
   *
   * **WARNING**: this option will only be used when using `generateSW` strategy.
   *
   * @default [/^\/$/]
   */
  navigateFallbackAllowlist?: RegExp[]

  /**
   * On dev mode the `manifest.webmanifest` file can be on other path.
   *
   * For example, **SvelteKit** will request `/_app/manifest.webmanifest`, when `webmanifest` added to the output bundle, **SvelteKit** will copy it to the `/_app/` folder.
   *
   * **WARNING**: this option will only be used when using `generateSW` strategy.
   *
   * @default `${vite.base}${pwaOptions.manifestFilename}`
   * @deprecated This option has been deprecated from version `v0.12.4`, the plugin will use navigateFallbackAllowlist instead.
   * @see navigateFallbackAllowlist
   */
  webManifestUrl?: string
}
```

## manifest.webmanifest

Since version `0.12.1` the `manifest.webmanifest` is also served on development mode: you can now check it on `dev tools`.

## generateSW strategy

When using `generateSW`, the plugin calls `workbox-build`'s `generateSW()` at dev-server startup to produce a service worker in a temporary `dev-dist/` folder (configurable via `devOptions.resolveTempFolder`). The generated SW is then served by the Vite dev middleware at `dev-sw.js?dev-sw`.

### Worker type

The plugin **always forces `type: 'classic'`** for this strategy, even if you set `type: 'module'` in `devOptions`. This is because workbox-build output uses `importScripts()`, which is incompatible with ES module workers:

```shell
Uncaught (in promise) TypeError: Failed to execute 'importScripts' on 'WorkerGlobalScope': Module scripts don't support importScripts().
```

So you can safely leave `type: 'module'` in your shared config — the plugin overrides it to `'classic'` at dev time when `generateSW` is active.

### navigateFallback and allowlist

- `navigateFallback` is read from `workbox.navigateFallback` (default `'index.html'`), **not** from `devOptions.navigateFallback`. The `devOptions.navigateFallback` option is ignored for this strategy.
- The plugin adds only `navigateFallback` to `additionalManifestEntries` (with a random revision so workbox-build does not warn).
- `navigateFallbackAllowlist` defaults to `[/^\/$/]` — only the root URL `/` is handled by the fallback. This prevents the SW from intercepting every route and returning `index.html` for it.
- If `devOptions.disableRuntimeConfig` is `true`, `runtimeCaching` is set to `undefined` so no runtime routes are added in dev.

::: warning
If your pages/routes other than the entry point are being intercepted by the service worker, use `navigateFallbackAllowlist` to include only the entry point:

```ts
export default defineConfig({
  plugins: [
    VitePWA({
      /* other options */
      devOptions: {
        enabled: true,
        navigateFallbackAllowlist: [/^index.html$/]
      }
    })
  ]
})
```

You **only** need to set `navigateFallbackAllowlist` when the default `[/^\/$/]` does not match your app's entry point.
:::

## injectManifest strategy

When using `injectManifest`, the plugin does **not** call workbox-build. Instead, it delegates compilation of your custom SW source file to Vite itself. The plugin's dev middleware intercepts requests for `dev-sw.js?dev-sw`, reads your SW source (`injectManifest.swSrc`), replaces the injection point (`self.__WB_MANIFEST`) with the fallback entry (or `[]`), and lets Vite resolve imports and transform the code.

### Worker type

Unlike `generateSW`, this strategy **respects your `devOptions.type`** setting. You can use `type: 'module'` (supported on Chromium-based browsers: Chrome, Edge, Opera) to use `import` statements in your custom SW:

<!--eslint-skip-->
```ts
devOptions: {
  enabled: true,
  type: 'module',
}
```

::: warning
When building the application, `vite-plugin-pwa` will always register your service worker with `type: 'classic'` for compatibility with all browsers. The `type: 'module'` setting applies only to the dev server.
:::

### navigateFallback

- `navigateFallback` is read from **`devOptions.navigateFallback`** (not from `workbox.navigateFallback`).
- If set, the plugin injects `[{ url: '<navigateFallback>' }]` into `self.__WB_MANIFEST`.
- If not set, `self.__WB_MANIFEST` is replaced with `[]` (empty array).

::: tip
You should only intercept the entry point of your application in dev. Without the `allowlist` option on `NavigationRoute`, every route will be intercepted and served with the fallback HTML, breaking client-side routing:

```ts
let allowlist: undefined | RegExp[]
if (import.meta.env.DEV)
  allowlist = [/^\/$/]

// to allow work offline
registerRoute(new NavigationRoute(
  createHandlerBoundToURL('index.html'),
  { allowlist }
))
```
:::

### Caveats

- **No HMR** in your custom service worker — `import.meta.hot` is not available because dynamic imports are not supported in service workers.
- If you use `import` statements instead of `importScripts`, you **must** set `type: 'module'` in `devOptions`.

### Manual registration

If you set `injectRegister: false` or `injectRegister: null` and register the SW yourself, use the following code. Note the dev URL is always `dev-sw.js?dev-sw`; the production URL matches your configured `filename` (default `sw.js`):

```js
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register(
    import.meta.env.MODE === 'production' ? '/sw.js' : '/dev-sw.js?dev-sw'
  )
}
```

If you are also using `import` statements instead of `importScripts`, add the `type` option (remember to also add the `scope` option if necessary):
```ts
if ('serviceWorker' in navigator) {
  navigator.serviceWorker.register(
    import.meta.env.MODE === 'production' ? '/sw.js' : '/dev-sw.js?dev-sw',
    { type: import.meta.env.MODE === 'production' ? 'classic' : 'module' }
  )
}
```

## Side-by-side comparison

| | `generateSW` | `injectManifest` |
|---|---|---|
| **SW compilation** | `workbox-build` generates SW into `dev-dist/` | Vite compiles your SW source file |
| **Worker `type` in dev** | Always `'classic'` (forced by plugin) | Respects `devOptions.type` (`'module'` on Chromium) |
| **`navigateFallback` source** | `workbox.navigateFallback` (default `'index.html'`) | `devOptions.navigateFallback` |
| **`self.__WB_MANIFEST`** | Contains only `navigateFallback` with random revision | Replaced with `[{ url: '<navigateFallback>' }]` or `[]` |
| **Allowlist option** | `devOptions.navigateFallbackAllowlist` (default `[/^\/$/]`) | Handled in your SW code via `NavigationRoute({ allowlist })` |
| **Runtime caching in dev** | Controlled by `devOptions.disableRuntimeConfig` | You manage it in your SW source |
| **Dev registration URL** | `<base>dev-sw.js?dev-sw` | `<base>dev-sw.js?dev-sw` |

## Examples

You can find working examples in the repository:
- Vue: [`examples/vue-router`](https://github.com/vite-pwa/vite-plugin-pwa/tree/main/examples/vue-router)
- React: [`examples/react-router`](https://github.com/vite-pwa/vite-plugin-pwa/tree/main/examples/react-router)

To run an example, first build the PWA plugin from the repo root (`pnpm run build`), then `cd` into the example directory and run the corresponding script.

### Common dev scripts (Vue and React)

All examples follow the same naming convention:

| Script | Strategy | Description |
|---|---|---|
| `pnpm run dev` | `generateSW` | Basic dev SW with default workbox config |
| `pnpm run dev-claims` | `injectManifest` | Custom SW with `autoUpdate` (claims clients immediately) |
| `pnpm run dev-destroy` | `generateSW` | Self-destroying SW for cleanup testing |
| `pnpm run dev-claims-destroy` | `injectManifest` | Self-destroying custom SW |

The scripts set environment variables that the example `vite.config.ts` reads:

- `SW_DEV=true` — sets `devOptions.enabled` to `true`
- `SW=true` — switches from `generateSW` to `injectManifest`
- `CLAIMS=true` — sets `registerType: 'autoUpdate'`
- `SW_DESTROY=true` — enables `selfDestroying` for cleanup testing
- `DEBUG=vite-plugin-pwa` — enables plugin debug logging

::: tip
Always use `vite --force` in dev scripts to ensure the dependency optimizer re-scans workbox modules. The scripts also clean `dev-dist/` before starting to avoid stale SW artifacts.
:::

Example `package.json` script:
```json
{
  "scripts": {
    "dev": "rimraf dev-dist && DEBUG=vite-plugin-pwa SW_DEV=true vite --force",
    "dev-claims": "rimraf dev-dist && DEBUG=vite-plugin-pwa SW_DEV=true CLAIMS=true SW=true vite --force"
  }
}
```
