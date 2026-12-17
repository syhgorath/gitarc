import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const desktopDir = path.resolve(__dirname, '..');
const repoRoot = path.resolve(desktopDir, '..');
const binDir = path.join(desktopDir, 'src-tauri', 'binaries');

function detectTargetTriple() {
  if (process.env.TAURI_TARGET_TRIPLE) {
    return process.env.TAURI_TARGET_TRIPLE.trim();
  }
  const out = execFileSync('rustc', ['-vV'], { encoding: 'utf8' });
  const m = out.match(/^host:\s*(.+)$/m);
  if (!m) {
    throw new Error('Could not determine Rust host target triple from `rustc -vV`');
  }
  return m[1].trim();
}

function goEnvForTriple(triple) {
  const env = { ...process.env };
  if (triple.includes('apple-darwin')) {
    env.GOOS = 'darwin';
  } else if (triple.includes('windows')) {
    env.GOOS = 'windows';
  } else if (triple.includes('linux')) {
    env.GOOS = 'linux';
  }
  if (triple.startsWith('aarch64-')) {
    env.GOARCH = 'arm64';
  } else if (triple.startsWith('x86_64-')) {
    env.GOARCH = 'amd64';
  }
  return env;
}

const triple = detectTargetTriple();
const isWin = triple.includes('windows');
const outName = `gitarc-${triple}${isWin ? '.exe' : ''}`;
const outPath = path.join(binDir, outName);

fs.mkdirSync(binDir, { recursive: true });
console.log(`[prepare-sidecar] Building Go sidecar for ${triple} -> ${path.relative(repoRoot, outPath)}`);

const ver = (process.env.GITARC_RELEASE_VERSION || '').trim().replace(/^v/, '');
const ldflags = ver
  ? `-s -w -X gitarc/internal/gitengine.AppVersion=${ver}`
  : '-s -w';

execFileSync('go', ['build', '-trimpath', `-ldflags=${ldflags}`, '-o', outPath, '.'], {
  cwd: repoRoot,
  env: goEnvForTriple(triple),
  stdio: 'inherit',
});

console.log(`[prepare-sidecar] Ready: ${outName}`);
