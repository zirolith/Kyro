import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { join, relative } from 'node:path';
import { fileURLToPath } from 'node:url';

const webRoot = fileURLToPath(new URL('..', import.meta.url));
const distDir = join(webRoot, 'dist');
const manifestPath = join(distDir, '.vite', 'manifest.json');

function fail(message) {
  console.error(`Production bundle audit failed: ${message}`);
  process.exit(1);
}

if (!existsSync(distDir)) fail('dist/ does not exist; run npm run build first');
if (!existsSync(manifestPath)) fail('Vite manifest is missing');

function walk(dir) {
  const results = [];
  for (const entry of readdirSync(dir)) {
    const full = join(dir, entry);
    if (statSync(full).isDirectory()) results.push(...walk(full));
    else results.push(full);
  }
  return results;
}

const manifest = JSON.parse(readFileSync(manifestPath, 'utf8'));
const manifestKeys = Object.keys(manifest);
const tokens = [
  'vitest',
  '@playwright',
  'playwright',
  'jsdom',
  '@testing-library',
  '@axe-core',
  '__kyroTest',
  'tests/browser',
  'harness.html',
  'apiFixture',
  'storageSnapshot',
];

for (const key of manifestKeys) {
  if (key !== 'index.html' && !key.startsWith('src/')) {
    fail(`unexpected production input in manifest: ${key}`);
  }
  for (const token of ['tests/', 'harness', 'fixture', 'playwright', '__test']) {
    if (key.toLowerCase().includes(token)) fail(`test-only module in production manifest: ${key}`);
  }
}

const files = walk(distDir);
if (files.length === 0) fail('no production files were emitted');
for (const file of files) {
  const rel = relative(distDir, file).replaceAll('\\', '/');
  const lower = rel.toLowerCase();
  if (lower.endsWith('.map')) fail(`unexpected source map in production bundle: ${rel}`);
  for (const token of ['tests/', 'harness', 'fixture', 'playwright', '__test']) {
    if (lower.includes(token)) fail(`test-only file name in production bundle: ${rel}`);
  }
  const content = readFileSync(file, 'utf8');
  const lowerContent = content.toLowerCase();
  for (const token of tokens) {
    if (lowerContent.includes(token.toLowerCase())) {
      fail(`forbidden test/dev reference "${token}" found in ${rel}`);
    }
  }
}

const entry = manifest['index.html'];
if (!entry || typeof entry.file !== 'string' || !existsSync(join(distDir, entry.file))) {
  fail('production manifest has no valid index.html entry');
}
const indexHtml = readFileSync(join(distDir, 'index.html'), 'utf8');
if (!indexHtml.includes(entry.file)) {
  fail('dist/index.html does not reference the manifest entry script');
}
if (indexHtml.includes('tests/') || indexHtml.includes('harness')) {
  fail('test-only reference found in index.html');
}

console.log(
  `Production bundle audit passed: ${files.length} files, entry ${entry.file}, no test harnesses or dev-only references.`,
);
