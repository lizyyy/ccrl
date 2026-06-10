---
title: Automatic reload | Guide
---

# Automatic reload

With this behavior, once the browser detects a new version of your application, it will update the caches and reload any browser windows/tabs with the application opened automatically to take the control.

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

## Reload Lifecycle

When `registerType: 'autoUpdate'` is set, the plugin forces `workbox.skipWaiting` and `workbox.clientsClaim` to `true`. This means the new service worker activates immediately without waiting.

The reload happens on the **`activated`** event of `workbox-window`. The exact logic (from [`src/client/build/register.ts`](https://github.com/vite-pwa/vite-plugin-pwa/blob/main/src/client/build/register.ts)) is:

```ts
// auto-update mode: listen for the activated event
wb.addEventListener('activated', (event) => {
  if (event.isUpdate || event.isExternal) {
    if (onNeedReload)
      onNeedReload()        // you take control
    else
      window.location.reload()  // default: hard reload
  }
})
```

### When the default reload fires

If you **do not** provide `onNeedReload`, the page does a hard `window.location.reload()` as soon as the new service worker activates. No user action is required — the reload is automatic and immediate.

### When you can take over the reload

If you **do** provide `onNeedReload`, the plugin calls your callback **instead of** reloading. You are now fully responsible for reloading the page. Common use cases:

- Defer the reload until the next SPA route navigation.
- Show a toast or banner before reloading.
- Persist unsaved form data before the page unloads.

## Importing Virtual Modules

With this behavior, you **must** import one of the virtual modules exposed by `vite-plugin-pwa` plugin **only** if you need to prompt a dialog to the user when the application is ready to work offline or if you want to intercept the reload, otherwise you can just omit it.

If you don't import one of the virtual modules, the automatic reload will still work.

### Ready To Work Offline

You must include the following code on your `main.ts` or `main.js` file:

```ts
import { registerSW } from 'virtual:pwa-register'

const updateSW = registerSW({
  onOfflineReady() {
    // Show a dialog/toast informing the user the app is ready to work offline.
  },
})
```

You will need to show a ready to work offline dialog to the user with an `OK` button inside `onOfflineReady` callback.

When the user clicks the `OK` button, just hide the prompt shown on `onOfflineReady` method.

### Intercepting the Reload

If you need to control *when* the page reloads after the new service worker activates, provide `onNeedReload`:

```ts
import { registerSW } from 'virtual:pwa-register'

const updateSW = registerSW({
  onOfflineReady() {},
  onNeedReload() {
    // The new service worker has activated and taken control.
    // The default window.location.reload() has been suppressed.
    // You decide when to reload — for example, on the next route change:
    window.location.reload()
  },
})
```

::: tip
`onNeedReload` is called **instead of** the automatic `window.location.reload()`, not before it. If you provide this callback, the page will never reload automatically — you must call `window.location.reload()` (or equivalent) yourself.
:::

### Full TypeScript Example

```ts
import { registerSW } from 'virtual:pwa-register'

const updateSW = registerSW({
  immediate: true,

  onOfflineReady() {
    // e.g. show a toast: "App is ready to work offline"
    console.log('App ready to work offline')
  },

  onNeedReload() {
    // The new SW has activated and taken control.
    // Suppress the default hard reload and coordinate with your router.
    // Example: reload on next navigation
    const shouldReload = confirm('A new version is available. Reload now?')
    if (shouldReload) {
      window.location.reload()
    }
  },

  onRegisteredSW(swUrl, registration) {
    // Called once the SW is registered.
    // `swUrl` is the resolved service worker URL (e.g. '/sw.js').
    console.log(`Service worker registered: ${swUrl}`, registration)
  },

  onRegisterError(error) {
    console.error('Service worker registration failed:', error)
  },
})
```

> `updateSW` (the return value of `registerSW`) is effectively a no-op in `autoUpdate` mode — the reload is driven by the `activated` event, not by a manual skip-waiting message. You can safely ignore it.

### SSR/SSG

<SsrSsg />
