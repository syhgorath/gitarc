import fs from 'node:fs';
import path from 'node:path';

// Usage: node desktop/scripts/gen-latest-json.mjs <tag> <repo> <artifacts-dir> <out-file>
const [, , tag, repo, artifactsDir, outFile] = process.argv;
if (!tag || !repo || !artifactsDir || !outFile) {
  console.error('Usage: gen-latest-json.mjs <tag> <owner/repo> <artifacts-dir> <out-file>');
  process.exit(1);
}

const version = tag.replace(/^v/, '');
const baseUrl = `https://github.com/${repo}/releases/download/${tag}`;

function walk(dir) {
  const out = [];
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) out.push(...walk(p));
    else out.push(p);
  }
  return out;
}

const files = walk(artifactsDir);
// Deterministik sıralama: Windows'ta NSIS (-setup.exe / .nsis.zip) her zaman .msi'dan önce gelir;
// böylece otomatik güncelleme MSI ve NSIS arasında gidip gelip "Programlar ve Özellikler"de çift kayıt oluşturmaz.
const sigFiles = files.filter((f) => f.endsWith('.sig')).sort((a, b) => {
  const rank = (p) => {
    const n = path.basename(p.slice(0, -4));
    if (n.endsWith('.nsis.zip') || n.endsWith('-setup.exe')) return 0;
    if (n.endsWith('.msi.zip') || n.endsWith('.msi')) return 1;
    return 0;
  };
  const ra = rank(a), rb = rank(b);
  return ra !== rb ? ra - rb : a.localeCompare(b);
});

const platforms = {};
for (const sigPath of sigFiles) {
  const archivePath = sigPath.slice(0, -4);
  if (!fs.existsSync(archivePath)) continue;
  const name = path.basename(archivePath);
  const sig = fs.readFileSync(sigPath, 'utf8').trim();
  const url = `${baseUrl}/${encodeURIComponent(name)}`;

  if (name.endsWith('.app.tar.gz')) {
    const key = name.includes('x64') || name.includes('x86_64') ? 'darwin-x86_64' : 'darwin-aarch64';
    platforms[key] = { signature: sig, url };
  } else if (name.endsWith('.nsis.zip') || name.endsWith('-setup.exe') || name.endsWith('.msi.zip') || name.endsWith('.msi')) {
    if (!platforms['windows-x86_64']) {
      platforms['windows-x86_64'] = { signature: sig, url };
    }
  } else if (name.endsWith('.AppImage.tar.gz') || name.endsWith('.AppImage')) {
    platforms['linux-x86_64'] = { signature: sig, url };
  }
}

if (Object.keys(platforms).length === 0) {
  console.log('[gen-latest-json] No signed updater artifacts found; skipping latest.json');
  process.exit(0);
}

const manifest = {
  version,
  notes: `GitArc ${tag}`,
  pub_date: new Date().toISOString(),
  platforms,
};

fs.writeFileSync(outFile, JSON.stringify(manifest, null, 2) + '\n');
console.log(`[gen-latest-json] Wrote ${outFile} for platforms:`, Object.keys(platforms).join(', '));
