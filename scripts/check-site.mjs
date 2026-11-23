import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';

const root = path.resolve(import.meta.dirname, '..', 'web');
const demos = ['tidechart', 'skydome', 'celnav'];

const requiredFiles = [
  'index.html',
  'site.css',
  'site.js',
  'wasm_exec.js',
  'LICENSE',
  'booba/booba.js',
  'ntwebterm/ntwebterm.js',
  'ntwebterm/ghostty-vt.wasm',
  'ghostty-web/ghostty-web.js',
  'ghostty-web/ghostty-vt.wasm',
  ...demos.map((d) => `demos/${d}.wasm`),
];

for (const rel of requiredFiles) {
  const full = path.join(root, rel);
  const st = await fs.stat(full);
  assert.ok(st.isFile() && st.size > 0, `expected non-empty file: web/${rel}`);
}

for (const d of demos) {
  const bytes = await fs.readFile(path.join(root, 'demos', `${d}.wasm`));
  assert.deepEqual([...bytes.subarray(0, 4)], [0x00, 0x61, 0x73, 0x6d], `${d}.wasm missing WASM magic`);
  assert.equal(WebAssembly.validate(bytes), true, `${d}.wasm failed WebAssembly.validate`);
}

const html = await fs.readFile(path.join(root, 'index.html'), 'utf8');
for (const d of demos) {
  assert.match(html, new RegExp(`data-demo="${d}"`), `index.html missing nav link for ${d}`);
}

const hrefRe = /\b(?:href|src)="([^"]+)"/g;
for (const match of html.matchAll(hrefRe)) {
  const ref = match[1];
  if (ref.startsWith('http://') || ref.startsWith('https://') || ref.startsWith('?') || ref.startsWith('#')) {
    continue;
  }
  const st = await fs.stat(path.join(root, ref));
  assert.ok(st.isFile(), `broken relative reference in index.html: ${ref}`);
}

console.log(`check-site ok: verified ${requiredFiles.length} assets and ${demos.length} WASM demos`);
