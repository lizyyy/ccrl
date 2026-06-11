---
title: Automatic reload | Guide
---

# Automatic reload

With this behavior, once the browser detects a new version of your application, the new service worker installs, activates, and takes control automatically — no user interaction is required.

By default the plugin calls `window.location.reload()` as soon as the updated service worker activates. If you need full control over *when* the page reloads (for example, to defer reload until the next SPA navigation or to save form data first), provide an `onNeedReload` callback — the plugin will call it **instead of** reloading, and you decide when to navigate or reload.

The disadvantage of using this behavior is that the user can lose data in any browser windows/tabs in which the application is open and is filling in a form.

If your application has forms, we recommend you to change the behavior to use default `prompt` option to allow the user decide when to update the content of the application.

::: danger
Before you put your application into production, you need to be sure of the behavior you want for the service worker. Changing the behavior of the service worker from `autoUpdate` to `prompt` can be a pain.
:::

## Plugin Configuration

With this option, the plugin will force `workbox.clientsClaim` and `workbox.skipWaiting` to `true` on the plugin options.

You must add `registerType: 'autoUpdate'` to `vite-plugin-pwa` plugin options in your `vite.config.ts` file:

```ts
VitePWA({
  registerType: 'autoUpdate'
})
```

### Cleanup Outdated Caches

<CleanupOutdatedCaches />

<GenerateSWCleanupOutdatedCaches />

### Generate SW Source Map

<GenerateSWSourceMap />

## Importing Virtual Modules

With this behavior, you **must** import one of the virtual modules exposed by `vite-plugin-pwa` plugin **only** if you need to prompt a dialog to the user when the application is ready to work offline, otherwise you can import or just omit it.

If you don't import one of the virtual modules, the automatic reload will still work.

### Ready To Work Offline

You must include the following code on your `main.ts` or `main.js` file:

```ts
import { registerSW } from 'virtual:pwa-register'

const updateSW = registerSW({
  onOfflineReady() {
    // Called on first install (not an update).
    // Show a "ready to work offline" message if desired.
  },
})
```

You will need to show a ready to work offline dialog to the user with an `OK` button inside `onOfflineReady` callback.

When the user clicks the `OK` button, just hide the prompt shown on `onOfflineReady` method.

### Controlling the reload with `onNeedReload`

When a new service worker activates in `autoUpdate` mode, the plugin calls `window.location.reload()` by default. If you need to defer or customize the reload, provide `onNeedReload` — the plugin will call it **instead of** reloading automatically:

| `onNeedReload` provided? | What happens |
|---|---|
| **No** (default) | `window.location.reload()` is called as soon as the updated SW activates. |
| **Yes** | Your `onNeedReload` callback is called. You decide when to reload. |

::: warning
If you provide `onNeedReload` but never trigger a reload or navigation, the user will stay on stale assets until they manually refresh the page.
:::

#### TypeScript Example

```ts
import { registerSW } from 'virtual:pwa-register'

let pendingReload = false

const updateSW = registerSW({
  onNeedReload() {
    // The updated SW has activated. Instead of reloading immediately,
    // defer until the next route change to avoid interrupting the user.
    pendingReload = true
  },
  onOfflineReady() {
    console.log('App ready to work offline')
  },
})

// Example: reload on SPA route change
router.afterEach(() => {
  if (pendingReload) {
    window.location.reload()
  }
})
```

### SSR/SSG

<SsrSsg />
