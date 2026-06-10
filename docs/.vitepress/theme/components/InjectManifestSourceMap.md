Since you are building your own service worker, the plugin uses a separate Vite build for it. By default, the service worker source map follows Vite's `build.sourcemap` configuration option (which defaults to `false`).

You can configure the source map independently for the service worker using the `injectManifest.sourcemap` option, without needing to enable source maps for the entire application:

```ts
VitePWA({
  strategies: 'injectManifest',
  injectManifest: {
    sourcemap: true
  }
})
```
