/**
 * Smoke test for vite-plugin-pwa built output.
 *
 * Verifies that the plugin entry can be loaded under a given Vite version
 * and that all version-compatibility shims are structurally present.
 *
 * Usage:  node scripts/smoke-test.mjs
 *
 * Expects:
 *   - dist/index.js and dist/index.cjs to exist (built via `pnpm build`)
 *   - A `vite` package resolvable from cwd (either the project root or a
 *     temp dir created by test-compat.ts)
 */

import { createRequire } from 'node:module'
import { existsSync } from 'node:fs'
import { resolve, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

const __dirname = dirname(fileURLToPath(import.meta.url))
const root = resolve(__dirname, '..')
const require = createRequire(import.meta.url)

let failures = 0

function assert(condition, message) {
  if (!condition) {
    console.error(`  FAIL: ${message}`)
    failures++
  } else {
    console.log(`  ok:   ${message}`)
  }
}

function section(name) {
  console.log(`\n--- ${name} ---`)
}

// ---------------------------------------------------------------------------
// 1. Load ESM entry
// ---------------------------------------------------------------------------
section('ESM entry')

const esmPath = resolve(root, 'dist/index.js')
assert(existsSync(esmPath), 'dist/index.js exists')

const esm = await import(esmPath)
assert(typeof esm.VitePWA === 'function', 'VitePWA is exported as a function (ESM)')

// ---------------------------------------------------------------------------
// 2. Load CJS entry
// ---------------------------------------------------------------------------
section('CJS entry')

const cjsPath = resolve(root, 'dist/index.cjs')
assert(existsSync(cjsPath), 'dist/index.cjs exists')

const cjs = require(cjsPath)
assert(typeof cjs.VitePWA === 'function', 'VitePWA is exported as a function (CJS)')

// ---------------------------------------------------------------------------
// 3. Resolve the Vite version under test
// ---------------------------------------------------------------------------
section('Vite version')

let viteVersion = 'unknown'
try {
  const vitePkg = require('vite/package.json')
  viteVersion = vitePkg.version
} catch {
  // If vite is not installed (shouldn't happen in compat runner), just note it
  console.log('  NOTE: vite package not resolvable, skipping version-specific checks')
}
console.log(`  Vite version: ${viteVersion}`)

const viteMajor = parseInt(viteVersion.split('.')[0], 10) || 0

// ---------------------------------------------------------------------------
// 4. Call VitePWA() and verify plugin array structure
// ---------------------------------------------------------------------------
section('Plugin array')

const plugins = esm.VitePWA({ selfDestroying: true })
assert(Array.isArray(plugins), 'VitePWA() returns an array')
assert(plugins.length === 5, `Expected 5 plugins, got ${plugins.length}`)

const names = plugins.map(p => p.name)
const expectedNames = [
  'vite-plugin-pwa',
  'vite-plugin-pwa:info',
  'vite-plugin-pwa:build',
  'vite-plugin-pwa:dev-sw',
  'vite-plugin-pwa:assets',
]
for (const name of expectedNames) {
  assert(names.includes(name), `Plugin "${name}" is present`)
}

// ---------------------------------------------------------------------------
// 5. Check transformIndexHtml compatibility (Vite 3 + Vite 4+ dual API)
// ---------------------------------------------------------------------------
section('transformIndexHtml compat (Vite 3 + 4+)')

// Both build and dev plugins should have the dual API
const buildPlugin = plugins.find(p => p.name === 'vite-plugin-pwa:build')
const devPlugin = plugins.find(p => p.name === 'vite-plugin-pwa:dev-sw')

for (const [label, plugin] of [['build', buildPlugin], ['dev', devPlugin]]) {
  const tih = plugin?.transformIndexHtml
  if (!tih) {
    assert(false, `${label}: transformIndexHtml exists`)
    continue
  }
  // Vite 4+ API
  assert(typeof tih.handler === 'function', `${label}: handler (Vite 4+) is a function`)
  assert(tih.order === 'post', `${label}: order === 'post' (Vite 4+)`)
  // Vite 3 deprecated API (kept for backward compat)
  assert(typeof tih.transform === 'function', `${label}: transform (Vite 3 compat) is a function`)
  assert(tih.enforce === 'post', `${label}: enforce === 'post' (Vite 3 compat)`)
}

// ---------------------------------------------------------------------------
// 6. Check resolveId / load hook structure (Vite 6.3+ filter + fallback)
// ---------------------------------------------------------------------------
section('resolveId/load hook structure (Vite 6.3+ filter + fallback)')

const mainPlugin = plugins.find(p => p.name === 'vite-plugin-pwa')
const infoPlugin = plugins.find(p => p.name === 'vite-plugin-pwa:info')

for (const [label, plugin] of [['main', mainPlugin], ['info', infoPlugin]]) {
  // resolveId should be an object with handler (and optionally filter)
  const rid = plugin?.resolveId
  assert(rid != null, `${label}: resolveId is defined`)
  assert(typeof rid.handler === 'function', `${label}: resolveId.handler is a function`)
  // filter is optional but should be present when @rolldown/pluginutils is available
  if (rid.filter) {
    assert(rid.filter.id instanceof RegExp, `${label}: resolveId.filter.id is a RegExp`)
  }

  // load should be an object with handler
  const ld = plugin?.load
  assert(ld != null, `${label}: load is defined`)
  assert(typeof ld.handler === 'function', `${label}: load.handler is a function`)
  if (ld.filter) {
    assert(ld.filter.id instanceof RegExp, `${label}: load.filter.id is a RegExp`)
  }
}

// Dev plugin: filter may be deleted at runtime, but should exist on the object initially
const devRid = devPlugin?.resolveId
assert(devRid != null, 'dev: resolveId is defined')
assert(typeof devRid.handler === 'function', 'dev: resolveId.handler is a function')

// ---------------------------------------------------------------------------
// 7. Check other exported symbols
// ---------------------------------------------------------------------------
section('Other exports')

assert(typeof esm.cachePreset === 'object' || Array.isArray(esm.cachePreset), 'cachePreset is exported')
assert(Array.isArray(esm.defaultInjectManifestVitePlugins), 'defaultInjectManifestVitePlugins is exported')

// ---------------------------------------------------------------------------
// 8. Vite version-specific import check
//    Verify that importing `vite` alongside the plugin doesn't throw.
// ---------------------------------------------------------------------------
section(`Vite ${viteVersion} co-load check`)

try {
  const vite = await import('vite')
  assert(typeof vite.build === 'function', 'vite.build is a function')
  assert(typeof vite.defineConfig === 'function' || typeof vite.mergeConfig === 'function',
    'vite exports defineConfig or mergeConfig')
  // The plugin's closeBundle uses `sequential: true` (Vite 6+), verify it doesn't break older Vite
  if (buildPlugin?.closeBundle) {
    assert(typeof buildPlugin.closeBundle === 'object' || typeof buildPlugin.closeBundle === 'function',
      'build plugin closeBundle is defined')
    if (typeof buildPlugin.closeBundle === 'object') {
      assert(typeof buildPlugin.closeBundle.handler === 'function',
        'build plugin closeBundle.handler is a function')
    }
  }
} catch (e) {
  assert(false, `Importing vite threw: ${e.message}`)
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------
console.log('')
if (failures > 0) {
  console.error(`SMOKE TEST FAILED: ${failures} assertion(s) failed under Vite ${viteVersion}`)
  process.exit(1)
} else {
  console.log(`All checks passed under Vite ${viteVersion}`)
}
