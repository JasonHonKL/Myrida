import { readFileSync, readdirSync, statSync } from 'node:fs'
import { gzipSync } from 'node:zlib'
import { join } from 'node:path'
import { fileURLToPath } from 'node:url'

const assetsDir = fileURLToPath(new URL('../dist/assets/', import.meta.url))
const files = readdirSync(assetsDir).filter((name) => statSync(join(assetsDir, name)).isFile())

const gzipSize = (name) => gzipSync(readFileSync(join(assetsDir, name)), { level: 9 }).byteLength
const kb = (bytes) => `${(bytes / 1024).toFixed(1)} KB`

const initialJs = files.filter((name) => /^index-.*\.js$/.test(name))
const initialCss = files.filter((name) => /^index-.*\.css$/.test(name))
const routeJs = files.filter((name) => name.endsWith('.js') && !initialJs.includes(name))

const initialJsBytes = initialJs.reduce((sum, name) => sum + gzipSize(name), 0)
const initialCssBytes = initialCss.reduce((sum, name) => sum + gzipSize(name), 0)
const initialTotal = initialJsBytes + initialCssBytes
const routeBytes = routeJs.reduce((sum, name) => sum + gzipSize(name), 0)
const largestRoute = routeJs
  .map((name) => ({ name, bytes: gzipSize(name) }))
  .sort((a, b) => b.bytes - a.bytes)[0]

const budgets = [
  { label: 'initial JS (gzip)', value: initialJsBytes, max: 100 * 1024 },
  { label: 'initial CSS (gzip)', value: initialCssBytes, max: 20 * 1024 },
  { label: 'initial total (gzip)', value: initialTotal, max: 125 * 1024 },
  { label: 'lazy routes total (gzip)', value: routeBytes, max: 80 * 1024 },
  { label: `largest route · ${largestRoute?.name ?? 'none'}`, value: largestRoute?.bytes ?? 0, max: 15 * 1024 },
]

let failed = false
for (const budget of budgets) {
  const ok = budget.value <= budget.max
  if (!ok) failed = true
  console.log(`${ok ? 'PASS' : 'FAIL'}  ${budget.label.padEnd(34)} ${kb(budget.value).padStart(9)} / ${kb(budget.max)}`)
}

console.log(`\ninitial assets: ${initialJs.join(', ') || 'none'} + ${initialCss.join(', ') || 'none'}`)
console.log(`lazy routes: ${routeJs.length} chunks, ${kb(routeBytes)} total`)

if (failed) {
  console.error('\nPerformance budget exceeded.')
  process.exit(1)
}
