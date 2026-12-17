import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const desktopDir = path.resolve(__dirname, '..');
const tauriBin = path.join(desktopDir, 'node_modules', '.bin', process.platform === 'win32' ? 'tauri.cmd' : 'tauri');

const env = { ...process.env };
const defaultKeyPath = path.join(os.homedir(), '.config', 'gitarc', 'tauri_updater.key');
if (!env.TAURI_SIGNING_PRIVATE_KEY) {
  try {
    if (fs.existsSync(defaultKeyPath)) {
      env.TAURI_SIGNING_PRIVATE_KEY = fs.readFileSync(defaultKeyPath, 'utf8').trim();
      if (env.TAURI_SIGNING_PRIVATE_KEY_PASSWORD === undefined) {
        env.TAURI_SIGNING_PRIVATE_KEY_PASSWORD = '';
      }
    }
  } catch {
    // Key file exists on host but is not readable in this environment; fall back to unsigned build.
  }
}

const args = ['build', ...process.argv.slice(2)];
const configOverride = {};
const relVer = (process.env.GITARC_RELEASE_VERSION || '').trim().replace(/^v/, '');
if (relVer) {
  configOverride.version = relVer;
}
if (!env.TAURI_SIGNING_PRIVATE_KEY) {
  console.log('[run-tauri-build] No TAURI_SIGNING_PRIVATE_KEY found; building without signed updater artifacts.');
  configOverride.bundle = { createUpdaterArtifacts: false };
}
let tmpConfigPath = '';
if (Object.keys(configOverride).length > 0) {
  // Pass a file path instead of inline JSON so Windows cmd.exe never strips quotes.
  tmpConfigPath = path.join(os.tmpdir(), `gitarc-tauri-override-${process.pid}.json`);
  fs.writeFileSync(tmpConfigPath, JSON.stringify(configOverride));
  args.push('--config', tmpConfigPath);
}

try {
  execFileSync(tauriBin, args, {
    cwd: desktopDir,
    env,
    stdio: 'inherit',
    shell: process.platform === 'win32',
  });
} finally {
  if (tmpConfigPath) {
    try { fs.unlinkSync(tmpConfigPath); } catch {}
  }
}
