import fg from 'fast-glob'
import fs from 'fs-extra'

const distDir = '.vitepress/dist'

interface CheckResult {
  name: string
  passed: boolean
  message: string
}

const results: CheckResult[] = []

function check(name: string, condition: boolean, message: string) {
  results.push({ name, passed: condition, message })
}

async function verifyBuild() {
  // 1. Entry page exists
  const entryExists = await fs.pathExists(`${distDir}/index.html`)
  check('entry-page', entryExists, 'index.html must exist in dist')

  // 2. manifest.webmanifest exists
  const manifestPath = `${distDir}/manifest.webmanifest`
  const manifestExists = await fs.pathExists(manifestPath)
  check('manifest-file', manifestExists, 'manifest.webmanifest must exist in dist')

  // 3. manifest.webmanifest is valid JSON with required fields
  if (manifestExists) {
    const manifestContent = await fs.readFile(manifestPath, 'utf-8')
    try {
      const manifest = JSON.parse(manifestContent)
      check('manifest-valid', true, 'manifest.webmanifest is valid JSON')
      check('manifest-id', manifest.id === '/', 'manifest must have id: "/"')
      check('manifest-name', !!manifest.name, 'manifest must have a name')
      check('manifest-icons', Array.isArray(manifest.icons) && manifest.icons.length > 0, 'manifest must have icons')
    }
    catch {
      check('manifest-valid', false, 'manifest.webmanifest is not valid JSON')
    }
  }

  // 4. Service worker exists
  const swPath = `${distDir}/sw.js`
  const swExists = await fs.pathExists(swPath)
  check('service-worker', swExists, 'sw.js must exist in dist')

  // 5. Service worker integrity check
  if (swExists) {
    const swContent = await fs.readFile(swPath, 'utf-8')
    const isSelfDestroying = swContent.includes('self.registration.unregister')
    if (isSelfDestroying) {
      check(
        'sw-self-destroying',
        swContent.includes('self.skipWaiting') && swContent.includes('self.caches.delete'),
        'sw.js is a valid self-destroying service worker',
      )
    }
    else {
      check(
        'sw-precaches-manifest',
        swContent.includes('manifest.webmanifest'),
        'sw.js must precache manifest.webmanifest',
      )
    }
  }

  // 6. HTML optimization checks across all pages
  const htmlFiles = await fg(`${distDir}/**/*.html`, { onlyFiles: true })
  check('html-pages-found', htmlFiles.length > 0, `found ${htmlFiles.length} HTML pages in dist`)

  let manifestLinkCount = 0
  let manifestPrefetchCount = 0
  let preconnectCount = 0
  let dnsPrefetchCount = 0

  for (const file of htmlFiles) {
    const html = await fs.readFile(file, 'utf-8')

    if (html.includes('<link rel="manifest" href="/manifest.webmanifest">'))
      manifestLinkCount++
    if (html.includes('<link rel="prefetch" href="/manifest.webmanifest">'))
      manifestPrefetchCount++
    if (html.includes('rel="preconnect"') && html.includes('fonts.googleapis.com'))
      preconnectCount++
    if (html.includes('rel="dns-prefetch"') && html.includes('fonts.googleapis.com'))
      dnsPrefetchCount++
  }

  const total = htmlFiles.length
  check(
    'html-manifest-link',
    manifestLinkCount === total,
    `manifest link: ${manifestLinkCount}/${total} pages`,
  )
  check(
    'html-manifest-prefetch',
    manifestPrefetchCount === total,
    `manifest prefetch: ${manifestPrefetchCount}/${total} pages`,
  )
  check(
    'html-preconnect',
    preconnectCount === total,
    `preconnect (fonts.googleapis.com): ${preconnectCount}/${total} pages`,
  )
  check(
    'html-dns-prefetch',
    dnsPrefetchCount === total,
    `dns-prefetch (fonts.googleapis.com): ${dnsPrefetchCount}/${total} pages`,
  )

  // 7. Home page prefetches banners
  if (entryExists) {
    const homeHtml = await fs.readFile(`${distDir}/index.html`, 'utf-8')
    check(
      'home-banner-prefetch',
      homeHtml.includes('rel="prefetch" href="/banner_light.svg"')
        && homeHtml.includes('rel="prefetch" href="/banner_dark.svg"'),
      'index.html must prefetch banner_light.svg and banner_dark.svg',
    )
  }

  // Report
  const failed = results.filter(r => !r.passed)
  const passed = results.filter(r => r.passed)

  console.log(`\n${'='.repeat(50)}`)
  console.log(`  Docs Build Verification: ${passed.length} passed, ${failed.length} failed`)
  console.log(`${'='.repeat(50)}\n`)

  for (const r of passed)
    console.log(`  \u2713 ${r.name}: ${r.message}`)

  if (failed.length > 0) {
    console.log('')
    for (const r of failed)
      console.log(`  \u2717 ${r.name}: ${r.message}`)

    console.log('')
    throw new Error(`Docs build verification failed: ${failed.length} check(s) did not pass`)
  }

  console.log('\nAll checks passed.\n')
}

verifyBuild().catch((err) => {
  console.error(err.message)
  process.exit(1)
})
