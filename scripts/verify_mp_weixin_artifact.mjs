#!/usr/bin/env node

import { readFile, stat, writeFile } from 'node:fs/promises'
import path from 'node:path'

const artifactRoot = process.argv[2]
const manifestPath = process.argv[3]
if (!artifactRoot) {
  console.error('Usage: verify_mp_weixin_artifact.mjs <mp-weixin-directory> [manifest-file]')
  process.exit(2)
}

const absoluteRoot = path.resolve(artifactRoot)
let appConfig
try {
  appConfig = JSON.parse(await readFile(path.join(absoluteRoot, 'app.json'), 'utf8'))
} catch (error) {
  console.error(`ERROR: cannot read mp-weixin app.json: ${error.message}`)
  process.exit(1)
}

const declaredPages = []

function addPage(pageEntry, packageRoot = '') {
  const pagePath = typeof pageEntry === 'string' ? pageEntry : pageEntry?.path
  if (typeof pagePath !== 'string' || !pagePath.trim()) {
    throw new Error('app.json contains an invalid page entry')
  }
  const combined = packageRoot ? `${packageRoot}/${pagePath}` : pagePath
  if (
    path.posix.isAbsolute(combined) ||
    combined.split('/').includes('..') ||
    combined.includes('\\') ||
    /[\r\n]/.test(combined)
  ) {
    throw new Error(`app.json contains an unsafe page path: ${combined}`)
  }
  declaredPages.push(path.posix.normalize(combined))
}

try {
  for (const page of appConfig.pages ?? []) {
    addPage(page)
  }
  for (const subPackage of appConfig.subPackages ?? appConfig.subpackages ?? []) {
    const packageRoot = subPackage?.root
    if (typeof packageRoot !== 'string' || !packageRoot.trim()) {
      throw new Error('app.json contains a subpackage without a root')
    }
    for (const page of subPackage.pages ?? []) {
      addPage(page, packageRoot)
    }
  }
} catch (error) {
  console.error(`ERROR: cannot enumerate mp-weixin pages: ${error.message}`)
  process.exit(1)
}

if (declaredPages.length === 0) {
  console.error('ERROR: mp-weixin app.json does not declare any pages')
  process.exit(1)
}

const requiredFiles = []
const missing = []
const pagesWithoutShareHooks = []
for (const page of declaredPages) {
  for (const extension of ['.js', '.json', '.wxml', '.wxss']) {
    const relativeFile = `${page}${extension}`
    requiredFiles.push(relativeFile)
    try {
      const fileInfo = await stat(path.join(absoluteRoot, ...relativeFile.split('/')))
      if (!fileInfo.isFile()) {
        missing.push(relativeFile)
      }
    } catch {
      missing.push(relativeFile)
    }
  }

  try {
    const pageScript = await readFile(path.join(absoluteRoot, ...`${page}.js`.split('/')), 'utf8')
    if (!pageScript.includes('onShareAppMessage') || !pageScript.includes('onShareTimeline')) {
      pagesWithoutShareHooks.push(`${page}.js`)
    }
  } catch {
    // Missing page scripts are reported together with the other required files below.
  }
}

if (missing.length > 0) {
  for (const relativeFile of missing) {
    console.error(`ERROR: mp-weixin artifact is missing declared page file: ${relativeFile}`)
  }
  process.exit(1)
}

if (pagesWithoutShareHooks.length > 0) {
  for (const relativeFile of pagesWithoutShareHooks) {
    console.error(`ERROR: mp-weixin page does not register share hooks: ${relativeFile}`)
  }
  process.exit(1)
}

// The mp-weixin compiler can emit a nonempty WXSS with only the last style block.
if (declaredPages.includes('green/list')) {
  const expectedClasses = {
    'green/list': ['green-page', 'toolbar', 'section', 'row', 'primary', 'swipe-card', 'swipe-actions', 'batch-search', 'quick-item', 'query-sheet', 'query-chip', 'stats-button', 'sum-result', 'sum-total'],
    'green/LedgerFilter': ['ledger-sheet', 'ledger-choices', 'ledger-selected', 'ledger-stages', 'ledger-date-mode'],
    'green/settings': ['green-page', 'toolbar', 'quick-entry', 'display-scope', 'display-save', 'display-reset'],
    'green/QuickFilterSettings': ['quick-slot', 'quick-preview', 'quick-sheet'],
    'green/MilestoneTrack': ['milestone-track', 'milestone-node', 'milestone-line', 'milestone-current'],
    'green/DimensionSettings': ['dimension-group', 'drop-target', 'drag-preview', 'group-controls'],
    'green/batch': ['green-page', 'section', 'dimension-card', 'batch-note-input', 'batch-note-text', 'renumber-open', 'batch-header', 'batch-action'],
    'green/RenumberBatch': ['renumber-sheet', 'rn-switch', 'rn-input', 'rn-save'],
    'green/BatchValue': ['thumbnail', 'batch-link', 'photo-gallery', 'photo-item'],
    'green/TagPicker': ['row', 'action', 'choices'],
    'green/NumberRule': ['section', 'label', 'rule-part'],
  }
  const missingStyles = []
  for (const [component, classes] of Object.entries(expectedClasses)) {
    const css = await readFile(path.join(absoluteRoot, component + '.wxss'), 'utf8')
    const selectors = css.replace(/\{[^{}]*\}/g, '\n')
    for (const name of classes) {
      if (!new RegExp('\\.' + name + '(?![\\w-])').test(selectors)) {
        missingStyles.push(component + '.wxss .' + name)
      }
    }
  }
  if (missingStyles.length) {
    console.error('ERROR: missing compiled green batch styles:\n' + missingStyles.join('\n'))
    process.exit(1)
  }
}

if (manifestPath) {
  await writeFile(path.resolve(manifestPath), `${requiredFiles.join('\n')}\n`, 'utf8')
}

console.log(`Verified ${declaredPages.length} declared mp-weixin pages.`)
