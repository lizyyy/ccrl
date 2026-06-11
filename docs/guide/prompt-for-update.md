---
title: Prompt for new content refreshing | Guide
---

# Prompt for new content refreshing

<prompt-for-update-img />

## Plugin Configuration

Since this is the default behavior for the `registerType` plugin option, you don't need to configure it.

### Cleanup Outdated Caches

<CleanupOutdatedCaches />

<GenerateSWCleanupOutdatedCaches />

### Generate SW Source Map

<GenerateSWSourceMap />

## Importing Virtual Modules

You must include the following code on your `main.ts` or `main.js` file:
```ts
import { registerSW } from 'virtual:pwa-register'

const updateSW = registerSW({
  onNeedRefresh() {
    // A new service worker has installed and is waiting to activate.
    // Show a prompt asking the user whether to update now.
  },
  onOfflineReady() {
    // The app has been cached for offline use (first install, not an update).
  },
})
```

You will need to:
- show a prompt to the user with refresh and cancel buttons inside `onNeedRefresh` method.
- show a ready to work offline message to the user with an OK button inside `onOfflineReady` method.

When the user clicks the "refresh" button when `onNeedRefresh` called, then call `updateSW()` function; the page will reload and the up-to-date content will be served.

In any case, when the user clicks the `Cancel` or `OK` buttons in case `onNeedRefresh` or `onOfflineReady` respectively, close the corresponding showed prompt.

### Controlling the reload with `onNeedReload`

After the user accepts the update and `updateSW()` is called, the new service worker sends a `skipWaiting` message and eventually takes control of the page. At that point the plugin needs to reload the page so the browser serves the up-to-date assets.

| `onNeedReload` provided? | What happens |
|---|---|
| **No** (default) | The plugin calls `window.location.reload()` automatically. |
| **Yes** | The plugin calls your `onNeedReload` callback **instead of** reloading. You take full responsibility for navigating or reloading when ready. |

This is useful when you want to defer the hard reload — for example, to wait for the current SPA navigation to finish, to save unsaved form data, or to coordinate with your router.

::: warning
If you provide `onNeedReload` but never trigger a reload or navigation, the user will stay on stale assets until they manually refresh the page.
:::

#### TypeScript Example

```ts
import { registerSW } from 'virtual:pwa-register'

let pendingReload = false

const updateSW = registerSW({
  onNeedRefresh() {
    // Show an "update available" prompt.
    // When the user clicks "Update", call updateSW().
    showUpdatePrompt({
      onAccept: () => updateSW(),
      onDismiss: () => { /* hide prompt */ },
    })
  },
  onNeedReload() {
    // Called after updateSW() once the new SW takes control.
    // Instead of an immediate reload, defer until the next navigation.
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
