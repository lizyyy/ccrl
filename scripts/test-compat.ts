/**
 * Multi-version Vite compatibility runner for vite-plugin-pwa.
 *
 * For each target Vite version:
 *   1. Creates an isolated temp directory
 *   2. Installs that Vite version + the plugin's built dist
 *   3. Runs the smoke test (scripts/smoke-test.mjs)
 *
 * Usage:
 *   esno scripts/test-compat.ts              # test default versions
 *   esno scripts/test-compat.ts 3.2.11 6.4.3 # test specific versions
 *
 * Prerequisites: `pnpm build` must have been run (dist/ must exist).
 */

import { execSync } from 'node:child_process'
import { existsSync, mkdirSync, cpSync, writeFileSync, mkdtempSync, rmSync } from 'node:fs'
import { resolve, dirname } from 'node:path'
import { tmpdir } from 'node:os'

const root = resolve(dirname(new URL(import.meta.url).pathname), '..')

// ---------------------------------------------------------------------------
// Target versions: the boundaries of the peer range + current dev version
// ---------------------------------------------------------------------------
// Vite 3: oldest supported (^3.1.0), uses deprecated transformIndexHtml API
// Vite 5: current devDependency, stable baseline
// Vite 6: introduces filter on hooks, names field on OutputAsset
// Vite 8: upper boundary of peer range
const DEFAULT_TARGETS = ['3.2.11', '5.4.17', '6.4.3', '8.0.16']

const targets = process.argv.slice(2).length > 0
  ? process.argv.slice(2)
  : DEFAULT_TARGETS

// ---------------------------------------------------------------------------
// Pre-flight checks
// ---------------------------------------------------------------------------
if (!existsSync(resolve(root, 'dist/index.js'))) {
  console.error('ERROR: dist/index.js not found. Run `pnpm build` first.')
  process.exit(1)
}

console.log(`\nCompat check targets: ${targets.join(', ')}\n`)

// ---------------------------------------------------------------------------
// Run smoke test for each Vite version
// ---------------------------------------------------------------------------
const results: { version: string; ok: boolean; error?: string }[] = []

for (const version of targets) {
  const label = `vite@${version}`
  console.log(`\n${'='.repeat(60)}`)
  console.log(`Testing ${label}`)
  console.log('='.repeat(60))

  let tempDir: string | undefined
  try {
    // 1. Create temp directory
    tempDir = mkdtempSync(resolve(tmpdir(), `pwa-compat-${version.replace(/\./g, '_')}-`))

    // 2. Create a minimal package.json
    writeFileSync(
      resolve(tempDir, 'package.json'),
      JSON.stringify({
        name: 'pwa-compat-test',
        private: true,
        type: 'module',
      }, null, 2),
    )

    // 3. Install target Vite version
    console.log(`  Installing vite@${version}...`)
    execSync(`npm install --no-save vite@${version} 2>&1`, {
      cwd: tempDir,
      stdio: 'pipe',
      timeout: 120_000,
    })

    // 4. Copy built dist into the temp directory
    const distDest = resolve(tempDir, 'dist')
    mkdirSync(distDest, { recursive: true })
    cpSync(resolve(root, 'dist'), distDest, { recursive: true })

    // 5. Copy the smoke test script
    const scriptsDest = resolve(tempDir, 'scripts')
    mkdirSync(scriptsDest, { recursive: true })
    cpSync(
      resolve(root, 'scripts/smoke-test.mjs'),
      resolve(scriptsDest, 'smoke-test.mjs'),
    )

    // 6. Run the smoke test
    console.log(`  Running smoke test...`)
    execSync('node scripts/smoke-test.mjs', {
      cwd: tempDir,
      stdio: 'inherit',
      timeout: 30_000,
    })

    results.push({ version, ok: true })
    console.log(`\n  PASS: ${label}`)
  } catch (e: any) {
    results.push({ version, ok: false, error: e.message?.slice(0, 200) })
    console.error(`\n  FAIL: ${label}`)
  } finally {
    // Cleanup temp dir
    if (tempDir) {
      try { rmSync(tempDir, { recursive: true, force: true }) } catch { /* ignore */ }
    }
  }
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------
console.log(`\n${'='.repeat(60)}`)
console.log('SUMMARY')
console.log('='.repeat(60))

let allOk = true
for (const r of results) {
  const status = r.ok ? 'PASS' : 'FAIL'
  console.log(`  ${status}  vite@${r.version}`)
  if (!r.ok) allOk = false
}

if (!allOk) {
  console.error('\nCompat check FAILED for one or more Vite versions.')
  process.exit(1)
} else {
  console.log(`\nAll ${results.length} version(s) passed.`)
}
