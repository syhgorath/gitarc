// Windows MSI (WiX) sürüm kuralı: "major.minor.patch[.build]"; build yalnızca SAYI (en çok 65535). Tauri, uygulama sürümünü
// (örn. 0.10.19-beta.1) MSI'ya olduğu gibi çeviremez ("optional pre-release identifier in app version must be numeric-only") ve
// Windows paketi çöker. Çözüm: UYGULAMA sürümü aynı kalır (güncelleyici karşılaştırması bozulmasın), yalnızca MSI için
// `bundle.windows.wix.version` verilir: 0.10.19-beta.1 → 0.10.19.1.
// Kararlı sürümde (ön-sürüm yok) null döner: Tauri sürümü kendisi türetir.

const SEMVER = /^(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$/;

/** @param {string} relVer "v" olmadan sürüm (örn. "0.10.19-beta.1"). @returns {string|null} MSI sürümü ya da null. */
export function msiVersionFor(relVer) {
  const m = SEMVER.exec(String(relVer || '').trim());
  if (!m || !m[4]) return null;
  const last = /(\d+)(?!.*\d)/.exec(m[4]); // ön-sürüm etiketindeki SON sayı (beta.12 → 12); yoksa 0
  const build = last ? Math.min(parseInt(last[1], 10), 65535) : 0;
  return `${m[1]}.${m[2]}.${m[3]}.${build}`;
}
