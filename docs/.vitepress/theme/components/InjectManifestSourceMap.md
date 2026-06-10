Since you are building your own service worker, the plugin will use Vite's `build.sourcemap` configuration option (default `false`) to generate the source map.

From `v0.18.0`, you can generate a source map for your service worker independently without enabling it for the entire application, using the `injectManifest.sourcemap` option:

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
