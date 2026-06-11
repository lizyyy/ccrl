/**
 * Pre-publish verification for PWA assets integration.
 *
 * Ensures:
 *  1. @vite-pwa/assets-generator is declared as an optional peer (not a hard dependency)
 *  2. The dynamic-import guard in src/plugins/main.ts is intact
 *  3. The built dist/ does NOT statically bundle @vite-pwa/assets-generator in the main entry
 *  4. When the optional peer IS installed, examples/assets-generator can build
 */

import { execSync } from 'node:child_process'
import { readFileSync, readdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { cyan, green, red, yellow } from 'kolorist'

const root = resolve(import.meta.dirname, '..')
let failed = false

function ok(msg: string) {
  console.log(`  ${green('✔')} ${msg}`)
}

function fail(msg: string) {
  failed = true
  console.error(`  ${red('✖')} ${msg}`)
}

function warn(msg: string) {
  console.warn(`  ${yellow('!')} ${msg}`)
}

function section(msg: string) {
  console.log(`\n${cyan(msg)}`)
}

// ---------------------------------------------------------------------------
// 1. Package.json peer-dependency metadata
// ---------------------------------------------------------------------------
section('1. peerDependencies metadata')

const pkg = JSON.parse(readFileSync(resolve(root, 'package.json'), 'utf-8'))

const peerDeps: Record<string, string> = pkg.peerDependencies ?? {}
const peerMeta: Record<string, { optional?: boolean }> = pkg.peerDependenciesMeta ?? {}
const deps: Record<string, string> = pkg.dependencies ?? {}

const PKG = '@vite-pwa/assets-generator'

if (peerDeps[PKG]) {
  ok(`${PKG} is listed in peerDependencies (${peerDeps[PKG]})`)
} else {
  fail(`${PKG} is missing from peerDependencies`)
}

if (peerMeta[PKG]?.optional === true) {
  ok(`${PKG} is marked optional in peerDependenciesMeta`)
} else {
  fail(`${PKG} must be marked optional in peerDependenciesMeta`)
}

if (!deps[PKG]) {
  ok(`${PKG} is NOT in dependencies (good – stays optional)`)
} else {
  fail(`${PKG} must NOT be in dependencies – it should only be in devDependencies + peerDependencies`)
}

// ---------------------------------------------------------------------------
// 2. Dynamic-import guard in source
// ---------------------------------------------------------------------------
section('2. Dynamic import guard in source')

const mainPluginSrc = readFileSync(resolve(root, 'src/plugins/main.ts'), 'utf-8')

// The import must be dynamic: import('../pwa-assets/generator')
const dynamicImportRe = /import\(\s*['"]\.\.\/pwa-assets\/generator['"]\s*\)/
if (dynamicImportRe.test(mainPluginSrc)) {
  ok('Dynamic import of ../pwa-assets/generator found in src/plugins/main.ts')
} else {
  fail('Expected dynamic import of ../pwa-assets/generator in src/plugins/main.ts')
}

// There must be a .catch() that gracefully resolves to undefined
if (/\.catch\(\s*\(/.test(mainPluginSrc) && /Promise\.resolve\(undefined\)/.test(mainPluginSrc)) {
  ok('Graceful .catch() fallback to undefined is present')
} else {
  fail('Dynamic import must have a .catch() that resolves to undefined when the package is absent')
}

// There should be no static top-level import of @vite-pwa/assets-generator in main.ts
const staticImportRe = /^import\s+.*from\s+['"]@vite-pwa\/assets-generator/m
if (!staticImportRe.test(mainPluginSrc)) {
  ok('No static import of @vite-pwa/assets-generator in src/plugins/main.ts')
} else {
  fail('src/plugins/main.ts must not statically import @vite-pwa/assets-generator')
}

// ---------------------------------------------------------------------------
// 3. Build output – main entry must not statically reference the optional peer
// ---------------------------------------------------------------------------
section('3. Build output verification')

const distDir = resolve(root, 'dist')
let distFiles: string[] = []
try {
  distFiles = readdirSync(distDir)
} catch {
  fail('dist/ directory not found – run `pnpm build` first')
}

if (distFiles.length > 0) {
  // Check the main ESM entry
  const esmPath = resolve(distDir, 'index.js')
  let esmContent: string
  try {
    esmContent = readFileSync(esmPath, 'utf-8')
  } catch {
    fail('dist/index.js not found')
    esmContent = ''
  }

  if (esmContent) {
    // ESM: must not have static import/require of the optional peer
    const staticRequireRe = /require\(\s*['"]@vite-pwa\/assets-generator/
    const staticImportFromRe = /from\s+['"]@vite-pwa\/assets-generator/

    const hasStaticRequire = staticRequireRe.test(esmContent)
    const hasStaticImport = staticImportFromRe.test(esmContent)

    if (!hasStaticRequire && !hasStaticImport) {
      ok('dist/index.js does not statically reference @vite-pwa/assets-generator')
    } else {
      fail(`dist/index.js must not statically reference ${PKG} (found: ${[hasStaticRequire && 'require()', hasStaticImport && 'import'].filter(Boolean).join(', ')})`)
    }
  }

  // Check the main CJS entry
  // esbuild converts dynamic import() to require() inside __esm() lazy wrappers.
  // Those are deferred (called only when the chunk is first accessed), so they are
  // acceptable. We only flag top-level require() calls (no leading whitespace).
  const cjsPath = resolve(distDir, 'index.cjs')
  let cjsContent: string
  try {
    cjsContent = readFileSync(cjsPath, 'utf-8')
  } catch {
    fail('dist/index.cjs not found')
    cjsContent = ''
  }

  if (cjsContent) {
    const topLevelRequireRe = /^var\s+\S+\s*=\s*require\(['"]@vite-pwa\/assets-generator/m
    const hasTopLevelRequire = topLevelRequireRe.test(cjsContent)

    if (!hasTopLevelRequire) {
      ok('dist/index.cjs has no top-level require of @vite-pwa/assets-generator (lazy requires in __esm wrappers are fine)')
    } else {
      fail('dist/index.cjs must not have top-level require() of @vite-pwa/assets-generator')
    }
  }

  // The code-split chunk(s) for pwa-assets should exist as separate files
  const pwaAssetsChunks = distFiles.filter(f => /pwa[-_]assets|generator/i.test(f) && f.endsWith('.js'))
  if (pwaAssetsChunks.length > 0) {
    ok(`PWA assets code-split chunk(s) found: ${pwaAssetsChunks.join(', ')}`)
  } else {
    warn('No pwa-assets code-split chunk found in dist/ – this may be expected if the bundler inlined the dynamic import')
  }
}

// ---------------------------------------------------------------------------
// 4. examples/assets-generator build (only when the optional peer is installed)
// ---------------------------------------------------------------------------
section('4. examples/assets-generator build check')

let assetsGeneratorInstalled = false
try {
  // Check if the package is resolvable from the root
  execSync(`node -e "require.resolve('${PKG}/package.json')"`, { cwd: root, stdio: 'pipe' })
  assetsGeneratorInstalled = true
} catch {
  // not installed
}

if (assetsGeneratorInstalled) {
  ok(`${PKG} is installed – verifying examples/assets-generator builds`)
  try {
    execSync('pnpm -C examples/assets-generator run build', {
      cwd: root,
      stdio: 'pipe',
      timeout: 120_000,
    })
    ok('examples/assets-generator built successfully')
  } catch (e: any) {
    fail('examples/assets-generator failed to build')
    if (e.stderr) {
      console.error(e.stderr.toString().split('\n').map((l: string) => `    ${l}`).join('\n'))
    }
  }
} else {
  warn(`${PKG} is not installed – skipping examples/assets-generator build check`)
  warn('This is expected in environments where optional peers are not installed')
}

// ---------------------------------------------------------------------------
// Summary
// ---------------------------------------------------------------------------
console.log('')
if (failed) {
  console.error(red('PWA assets pre-publish check FAILED'))
  process.exit(1)
} else {
  console.log(green('All PWA assets pre-publish checks passed'))
}
