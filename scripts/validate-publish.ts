/**
 * Pre-publish consistency validator for vite-plugin-pwa.
 *
 * Checks that tsup build commands, package.json exports/files,
 * top-level .d.ts declarations, and dist artefacts are all in sync
 * so that no virtual:pwa-register/* client entry is accidentally
 * dropped from a release.
 *
 * Usage:  esno scripts/validate-publish.ts [--skip-dist]
 *   --skip-dist  skip dist/ artefact checks (useful before first build)
 */

import { readdirSync, readFileSync, statSync } from 'node:fs'
import { basename, resolve } from 'node:path'

const root = resolve(import.meta.dirname, '..')
const errors: string[] = []
const warnings: string[] = []

function fail(msg: string) { errors.push(`  ✖ ${msg}`) }
function warn(msg: string) { warnings.push(`  ⚠ ${msg}`) }
function ok(msg: string) { console.log(`  ✔ ${msg}`) }

function fileExists(p: string): boolean {
  try { return statSync(p).isFile() } catch { return false }
}

// ---------------------------------------------------------------------------
// 0. Load package.json
// ---------------------------------------------------------------------------
const pkg = JSON.parse(readFileSync(resolve(root, 'package.json'), 'utf-8'))
const exports = pkg.exports as Record<string, any>
const filesPatterns = pkg.files as string[]

// ---------------------------------------------------------------------------
// 1. tsup command coverage — every client source file must have a command
// ---------------------------------------------------------------------------
console.log('\n[1/6] tsup command coverage')

const commandsRaw = readFileSync(resolve(root, 'scripts/commands.ts'), 'utf-8')
// Extract every tsup source entry (the .ts file path after "tsup ")
const tsupEntries = [...commandsRaw.matchAll(/tsup\s+(src\/[^\s]+\.ts)/g)].map(m => m[1])

for (const mode of ['build', 'dev'] as const) {
  const dir = resolve(root, `src/client/${mode}`)
  const sources = readdirSync(dir).filter(f => f.endsWith('.ts'))
  for (const src of sources) {
    const rel = `src/client/${mode}/${src}`
    if (tsupEntries.includes(rel)) {
      ok(`${rel} has tsup command`)
    } else {
      fail(`${rel} is missing a tsup build command in scripts/commands.ts`)
    }
  }
}

// Also check main entry
if (tsupEntries.includes('src/index.ts')) {
  ok('src/index.ts has tsup command')
} else {
  fail('src/index.ts is missing a tsup build command in scripts/commands.ts')
}

// ---------------------------------------------------------------------------
// 2. Virtual module map ↔ dist file expectations
// ---------------------------------------------------------------------------
console.log('\n[2/6] virtual module map ↔ build outputs')

const constantsRaw = readFileSync(resolve(root, 'src/constants.ts'), 'utf-8')
// Parse VIRTUAL_MODULES_MAP values — e.g. 'register', 'vue', 'svelte', …
const vmValues = [...constantsRaw.matchAll(/'virtual:pwa-register[^']*':\s*'(\w+)'/g)].map(m => m[1])

for (const name of vmValues) {
  for (const mode of ['build', 'dev'] as const) {
    const expected = `src/client/${mode}/${name}.ts`
    if (tsupEntries.some(e => e === expected)) {
      ok(`virtual module "${name}" → ${expected} is built`)
    } else {
      fail(`virtual module "${name}" has no tsup command for ${expected}`)
    }
  }
}

// ---------------------------------------------------------------------------
// 3. package.json exports → referenced files exist
// ---------------------------------------------------------------------------
console.log('\n[3/6] package.json exports → file existence')

const skipDist = process.argv.includes('--skip-dist')
const distExists = (() => { try { return statSync(resolve(root, 'dist')).isDirectory() } catch { return false } })()

function checkExportFile(subpath: string, filePath: string) {
  if (filePath.startsWith('./dist/') || filePath.startsWith('dist/')) {
    if (skipDist) {
      warn(`skipping dist check (dist/ not built): ${subpath} → ${filePath}`)
    } else if (!distExists) {
      warn(`dist/ directory not found — run \`pnpm build\` first. Skipping: ${filePath}`)
    } else if (fileExists(resolve(root, filePath))) {
      ok(`${subpath} → ${filePath}`)
    } else {
      fail(`${subpath} references ${filePath} but it does not exist in dist/`)
    }
  } else {
    if (fileExists(resolve(root, filePath))) {
      ok(`${subpath} → ${filePath}`)
    } else {
      fail(`${subpath} references ${filePath} but file does not exist`)
    }
  }
}

function walkExportConditions(subpath: string, cond: any) {
  if (typeof cond === 'string') {
    checkExportFile(subpath, cond)
    return
  }
  if (cond && typeof cond === 'object') {
    for (const value of Object.values(cond)) {
      walkExportConditions(subpath, value)
    }
  }
}

for (const [subpath, cond] of Object.entries(exports)) {
  if (subpath === './*' || subpath === './package.json') continue
  walkExportConditions(subpath, cond)
}

// ---------------------------------------------------------------------------
// 4. Top-level .d.ts ↔ exports alignment
// ---------------------------------------------------------------------------
console.log('\n[4/6] top-level .d.ts ↔ exports alignment')

// Collect all .d.ts files referenced in exports
const exportedDtsFiles = new Set<string>()
function collectDts(cond: any) {
  if (typeof cond === 'string' && cond.endsWith('.d.ts')) {
    exportedDtsFiles.add(cond)
  } else if (cond && typeof cond === 'object') {
    for (const v of Object.values(cond)) collectDts(v)
  }
}
for (const [, cond] of Object.entries(exports)) collectDts(cond)

// Every top-level .d.ts (excluding index.d.ts re-export shim) should be in exports
const topLevelDts = readdirSync(root)
  .filter(f => f.endsWith('.d.ts') && !f.startsWith('.'))

for (const dts of topLevelDts) {
  const rel = `./${dts}`
  if (dts === 'index.d.ts') {
    // index.d.ts is covered by main/types fields, not a subpath export
    ok(`${dts} (main re-export shim)`)
    continue
  }
  if (exportedDtsFiles.has(rel)) {
    ok(`${dts} is referenced in exports`)
  } else {
    fail(`${dts} exists but is not referenced in any package.json export`)
  }
}

// Every .d.ts referenced in exports should exist on disk
for (const dts of exportedDtsFiles) {
  if (dts.startsWith('./dist/')) continue // checked in step 3
  const abs = resolve(root, dts)
  if (fileExists(abs)) {
    ok(`${dts} exists on disk`)
  } else {
    fail(`${dts} is referenced in exports but does not exist`)
  }
}

// ---------------------------------------------------------------------------
// 5. client.d.ts imports → all imported .d.ts exist
// ---------------------------------------------------------------------------
console.log('\n[5/6] client.d.ts import coverage')

const clientDts = readFileSync(resolve(root, 'client.d.ts'), 'utf-8')
const clientImports = [...clientDts.matchAll(/import\s+'\.\/([^']+)'/g)].map(m => m[1])

for (const imp of clientImports) {
  if (fileExists(resolve(root, imp))) {
    ok(`client.d.ts imports ${imp} — exists`)
  } else {
    fail(`client.d.ts imports ${imp} but file does not exist`)
  }
}

// Also verify: every framework virtual module has a .d.ts imported by client.d.ts
const frameworkDtsMap: Record<string, string> = {
  register: 'vanillajs.d.ts',
  vue: 'vue.d.ts',
  react: 'react.d.ts',
  preact: 'preact.d.ts',
  svelte: 'svelte.d.ts',
  solid: 'solid.d.ts',
}

for (const [name, dts] of Object.entries(frameworkDtsMap)) {
  if (clientImports.includes(dts)) {
    ok(`virtual module "${name}" → ${dts} imported by client.d.ts`)
  } else {
    fail(`virtual module "${name}" → ${dts} is NOT imported by client.d.ts`)
  }
}

// ---------------------------------------------------------------------------
// 6. dist/ artefact check (post-build)
// ---------------------------------------------------------------------------
console.log('\n[6/6] dist/ artefact verification')

if (skipDist) {
  warn('skipped (--skip-dist)')
} else if (!distExists) {
  warn('dist/ not found — run `pnpm build` before publishing')
} else {
  // Main entry artefacts
  const mainArtefacts = ['dist/index.js', 'dist/index.cjs', 'dist/index.d.ts', 'dist/index.d.cts']
  for (const art of mainArtefacts) {
    if (fileExists(resolve(root, art))) ok(art)
    else fail(`${art} is missing from dist/`)
  }

  // Client build/dev artefacts
  for (const name of vmValues) {
    for (const mode of ['build', 'dev'] as const) {
      const art = `dist/client/${mode}/${name}.js`
      if (fileExists(resolve(root, art))) ok(art)
      else fail(`${art} is missing from dist/`)
    }
  }
}

// ---------------------------------------------------------------------------
// 7. files field coverage
// ---------------------------------------------------------------------------
// Quick sanity check: the patterns should cover all non-dist exports
console.log('\n[bonus] files field coverage')

for (const [subpath, cond] of Object.entries(exports)) {
  if (subpath === './*' || subpath === './package.json') continue
  const paths: string[] = []
  function collectPaths(c: any) {
    if (typeof c === 'string') paths.push(c)
    else if (c && typeof c === 'object') Object.values(c).forEach(collectPaths)
  }
  collectPaths(cond)

  for (const p of paths) {
    if (p.startsWith('./dist/') || p.startsWith('dist/')) {
      if (filesPatterns.includes('dist')) { ok(`${p} covered by "dist" in files`) }
      else { fail(`${p} is NOT covered by files field`) }
    } else if (p.startsWith('./types/') || p.startsWith('types/')) {
      if (filesPatterns.includes('types')) { ok(`${p} covered by "types" in files`) }
      else { fail(`${p} is NOT covered by files field`) }
    } else if (p.endsWith('.d.ts')) {
      if (filesPatterns.includes('*.d.ts')) { ok(`${p} covered by "*.d.ts" in files`) }
      else { fail(`${p} is NOT covered by files field`) }
    }
  }
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------
console.log('\n' + '─'.repeat(60))

if (warnings.length) {
  console.log(`\nWarnings (${warnings.length}):`)
  warnings.forEach(w => console.log(w))
}

if (errors.length) {
  console.log(`\nFailed (${errors.length}):`)
  errors.forEach(e => console.log(e))
  console.log('\nValidation FAILED — fix the issues above before publishing.\n')
  process.exit(1)
} else {
  console.log('\nAll checks passed. Package is consistent and ready to publish.\n')
}
