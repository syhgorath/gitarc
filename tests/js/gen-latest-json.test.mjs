// Windows updater manifest sıralaması NSIS (.nsis.zip / -setup.exe) önceliklidir (tauri.conf.json + Winget ile uyumlu).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { buildLatestManifest } from '../../desktop/scripts/gen-latest-json.mjs';

test('buildLatestManifest prefers NSIS over MSI on Windows and keeps MSI as fallback', () => {
  const files = [
    '/out/GitArc_0.10.20_x64_en-US.msi.sig',
    '/out/GitArc_0.10.20_x64-setup.exe.sig',
    '/out/GitArc_0.10.20_aarch64.app.tar.gz.sig',
  ];
  const exists = () => true;
  const read = (p) => `sig:${p}`;

  const manifest = buildLatestManifest('v0.10.20', 'syhgorath/gitarc', files, read, exists);
  assert.ok(manifest);
  assert.equal(manifest.version, '0.10.20');
  assert.match(manifest.platforms['windows-x86_64'].url, /GitArc_0\.10\.20_x64-setup\.exe$/);
  assert.match(manifest.platforms['darwin-aarch64'].url, /GitArc_0\.10\.20_aarch64\.app\.tar\.gz$/);

  const msiOnly = buildLatestManifest(
    'v0.10.20',
    'syhgorath/gitarc',
    ['/out/GitArc_0.10.20_x64_en-US.msi.sig'],
    read,
    exists,
  );
  assert.match(msiOnly.platforms['windows-x86_64'].url, /GitArc_0\.10\.20_x64_en-US\.msi$/);
});

test('buildLatestManifest returns null when no signed updater artifacts exist', () => {
  const manifest = buildLatestManifest(
    'v0.10.20-beta.1',
    'syhgorath/gitarc',
    ['/out/GitArc_0.10.20-beta.1_amd64.deb'],
    () => '',
    () => true,
  );
  assert.equal(manifest, null);
});
