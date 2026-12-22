// Windows MSI sürümü: ön-sürüm etiketleri sayısal 4. alana çevrilir, kararlı sürüm dokunulmaz. Run: node --test tests/js
// Gerçek olay: v0.10.19-beta.1 etiketinde "Desktop Packages" Windows işi `optional pre-release identifier ... numeric-only` ile düştü.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { msiVersionFor } from '../../desktop/scripts/msi-version.mjs';

test('pre-release tags get a numeric MSI build field; the app version itself is not touched', () => {
  assert.equal(msiVersionFor('0.10.19-beta.1'), '0.10.19.1');
  assert.equal(msiVersionFor('0.10.19-beta.12'), '0.10.19.12');
  assert.equal(msiVersionFor('1.2.3-rc.2'), '1.2.3.2');
  assert.equal(msiVersionFor('1.2.3-staging.4'), '1.2.3.4');
  assert.equal(msiVersionFor('1.2.3-alpha.3.2'), '1.2.3.2', 'the last number wins');
});

test('a pre-release label without a number maps to build 0; huge numbers are capped at the MSI maximum', () => {
  assert.equal(msiVersionFor('1.2.3-beta'), '1.2.3.0');
  assert.equal(msiVersionFor('1.2.3-beta.999999'), '1.2.3.65535');
});

test('stable versions and non-semver strings yield null (Tauri derives the version itself)', () => {
  assert.equal(msiVersionFor('0.10.19'), null);
  assert.equal(msiVersionFor(''), null);
  assert.equal(msiVersionFor(undefined), null);
  assert.equal(msiVersionFor('main'), null);
  assert.equal(msiVersionFor('v1.2.3-beta.1'), null, 'the wrapper strips the leading v before calling');
});

test('the build wrapper wires the MSI version into the Tauri config override without clobbering the updater setting', () => {
  const src = readFileSync(new URL('../../desktop/scripts/run-tauri-build.mjs', import.meta.url), 'utf8');
  assert.match(src, /msiVersionFor\(relVer\)/);
  assert.match(src, /windows: \{ wix: \{ version: msiVer \} \}/);
  assert.match(src, /\.\.\.\(configOverride\.bundle \|\| \{\}\), createUpdaterArtifacts: false/, 'createUpdaterArtifacts must merge into bundle, not replace it');
});
