import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const enPath = path.resolve(__dirname, '../src/i18n/locales/en.json');
const idPath = path.resolve(__dirname, '../src/i18n/locales/id.json');

const en = JSON.parse(fs.readFileSync(enPath, 'utf8'));
const id = JSON.parse(fs.readFileSync(idPath, 'utf8'));

function flattenKeys(obj, prefix = '') {
  const keys = [];
  for (const [k, v] of Object.entries(obj)) {
    const full = prefix ? `${prefix}.${k}` : k;
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      keys.push(...flattenKeys(v, full));
    } else {
      keys.push(full);
    }
  }
  return keys.sort();
}

const enKeys = flattenKeys(en);
const idKeys = flattenKeys(id);
const enSet = new Set(enKeys);
const idSet = new Set(idKeys);

const missingInId = enKeys.filter((k) => !idSet.has(k));
const missingInEn = idKeys.filter((k) => !enSet.has(k));

if (missingInId.length > 0 || missingInEn.length > 0) {
  if (missingInId.length > 0) {
    console.error('Missing keys in id.json:', missingInId);
  }
  if (missingInEn.length > 0) {
    console.error('Missing keys in en.json:', missingInEn);
  }
  process.exit(1);
}

console.log(`i18n:check OK (${enKeys.length} keys matched between en.json and id.json)`);
