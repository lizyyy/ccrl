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

## Reload Lifecycle

In prompt mode (the default), the service worker update is a **three-step process** driven by `workbox-window` events. The exact logic (from [`src/client/build/register.ts`](https://github.com/vite-pwa/vite-plugin-pwa/blob/main/src/client/build/register.ts)) is:

```
┌─────────────────────────────────────────────────────────────┐
│ 1. New SW installs → `waiting` event fires                  │
│    → onNeedRefresh() is called → show "Update available?"   │
│                                                             │
│ 2. User accepts → you call updateSW()                       │
│    → sends SKIP_WAITING message to the waiting SW           │
│    → new SW activates and takes control                     │
│    → `controlling` event fires                              │
│                                                             │
│ 3. On `controlling` (event.isUpdate === true):              │
│    → if onNeedReload is provided: call onNeedReload()       │
│    → otherwise: window.location.reload()                    │
└─────────────────────────────────────────────────────────────┘
```

### Step 1 — `onNeedRefresh`

When a new service worker installs and enters the `waiting` state, the plugin calls `onNeedRefresh()`. This is your signal to show an "Update available" prompt to the user.

### Step 2 — `updateSW()`

When the user accepts the update, call the `updateSW` function returned by `registerSW`. This sends a `SKIP_WAITING` message to the waiting service worker, telling it to activate immediately.

```ts
const updateSW = registerSW({ onNeedRefresh() { /* ... */ } })

// later, when the user clicks "Update":
await updateSW()
```

> The `_reloadPage` parameter on `updateSW` is unused since v0.13.2+ — it is kept only for backward compatibility.

### Step 3 — `onNeedReload` or default reload

After the new service worker activates and takes control, the `controlling` event fires. At this point:

- **If `onNeedReload` is omitted**: the page does a hard `window.location.reload()` automatically. This is the default behavior.
- **If `onNeedReload` is provided**: your callback is called **instead of** the automatic reload. You are now fully responsible for reloading the page.

::: tip
`onNeedReload` is called **instead of** `window.location.reload()`, not before it. If you provide this callback, the page will never reload automatically — you must call `window.location.reload()` yourself.
:::

### When to use `onNeedReload`

- Defer the reload until the next SPA route navigation.
- Show a "Reloading..." spinner before the hard reload.
- Persist unsaved form data before the page unloads.
- Coordinate with your router to avoid interrupting in-flight requests.

## Importing Virtual Modules

You must include the following code on your `main.ts` or `main.js` file:

```ts
import { registerSW } from 'virtual:pwa-register'

const updateSW = registerSW({
  onNeedRefresh() {
    // Show a prompt to the user with "Update" and "Cancel" buttons.
  },
  onOfflineReady() {
    // Show a "ready to work offline" message with an OK button.
  },
})
```

When the user clicks the "Update" button, call `updateSW()`:

```ts
async function onUserAcceptsUpdate() {
  await updateSW()
  // The new SW will activate, take control, and the page will reload
  // (or onNeedReload will be called if you provided one).
}
```

In any case, when the user clicks the `Cancel` or `OK` buttons for `onNeedRefresh` or `onOfflineReady` respectively, just hide the corresponding prompt.

### Full TypeScript Example

```ts
import { registerSW } from 'virtual:pwa-register'

let showUpdateToast: (() => void) | undefined

const updateSW = registerSW({
  immediate: true,

  onNeedRefresh() {
    // A new service worker is waiting. Show an update prompt.
    showUpdateToast = () => {
      // Your UI logic to show a toast/modal
      console.log('New version available — click to update')
    }
    showUpdateToast()
  },

  onOfflineReady() {
    // The app is ready to work offline (first install, not an update).
    console.log('App ready to work offline')
  },

  onNeedReload() {
    // The new SW has taken control. The default reload was suppressed.
    // Coordinate the reload with your app — e.g., after saving state:
    saveUnsavedData().then(() => {
      window.location.reload()
    })
  },

  onRegisteredSW(swUrl, registration) {
    console.log(`Service worker registered: ${swUrl}`, registration)
  },

  onRegisterError(error) {
    console.error('Service worker registration failed:', error)
  },
})

// Wire this to your "Update" button's click handler:
async function onUserAcceptsUpdate() {
  await updateSW()
}
```

### SSR/SSG

<SsrSsg />
