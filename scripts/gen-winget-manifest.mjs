#!/usr/bin/env node
// Generates official Microsoft Winget manifests (v1.6.0 schema) for a GitArc Windows release.
// Usage: node scripts/gen-winget-manifest.mjs <tag> <repo> <installer-path> <out-dir>
// Example: node scripts/gen-winget-manifest.mjs v0.10.7 syhgorath/gitarc release-artifacts/GitArc_0.10.7_x64-setup.exe winget-out
import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import path from 'node:path';

const [tag, repo, installerPath, outDir] = process.argv.slice(2);
if (!tag || !repo || !installerPath || !outDir) {
  console.error('Usage: node scripts/gen-winget-manifest.mjs <tag> <repo> <installer-path> <out-dir>');
  process.exit(1);
}

const version = tag.replace(/^v/, '');
const filename = path.basename(installerPath);
const sha256 = createHash('sha256').update(readFileSync(installerPath)).digest('hex').toUpperCase();
const installerUrl = `https://github.com/${repo}/releases/download/${tag}/${filename}`;
const pkgId = 'syhgorath.GitArc';

mkdirSync(outDir, { recursive: true });

writeFileSync(
  path.join(outDir, `${pkgId}.yaml`),
  `# yaml-language-server: $schema=https://aka.ms/winget-manifest.version.1.6.0.schema.json
PackageIdentifier: ${pkgId}
PackageVersion: ${version}
DefaultLocale: en-US
ManifestType: version
ManifestVersion: 1.6.0
`,
);

writeFileSync(
  path.join(outDir, `${pkgId}.installer.yaml`),
  `# yaml-language-server: $schema=https://aka.ms/winget-manifest.installer.1.6.0.schema.json
PackageIdentifier: ${pkgId}
PackageVersion: ${version}
InstallerType: nullsoft
Scope: user
UpgradeBehavior: install
Installers:
  - Architecture: x64
    InstallerUrl: ${installerUrl}
    InstallerSha256: ${sha256}
ManifestType: installer
ManifestVersion: 1.6.0
`,
);

writeFileSync(
  path.join(outDir, `${pkgId}.locale.en-US.yaml`),
  `# yaml-language-server: $schema=https://aka.ms/winget-manifest.defaultLocale.1.6.0.schema.json
PackageIdentifier: ${pkgId}
PackageVersion: ${version}
PackageLocale: en-US
Publisher: syhgorath
PublisherUrl: https://github.com/syhgorath
PublisherSupportUrl: https://github.com/${repo}/issues
PackageName: GitArc
PackageUrl: https://github.com/${repo}
License: MIT
LicenseUrl: https://github.com/${repo}/blob/main/LICENSE
ShortDescription: Parabolic Git & PR Lifecycle Cockpit with working-tree-free conflict radar and CI log extractor
ReleaseNotesUrl: https://github.com/${repo}/releases/tag/${tag}
ManifestType: defaultLocale
ManifestVersion: 1.6.0
`,
);

console.log(`Generated Winget manifests for ${pkgId} ${version} (${sha256.slice(0, 12)}...)`);
