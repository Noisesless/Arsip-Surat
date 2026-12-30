# Design System — Arsip Surat Desa

- **Palet Utama:** Cloud Dancer (`#5`, Static Light default + Dark Mode tonal toggle `[data-theme="dark"]`)
- **Tipografi (Offline Bundled `.woff2`):**
  - Heading: `Plus Jakarta Sans` (`500`, `600`, `700`)
  - Body: `Source Sans 3` (`400`, `500`, `600`, `700`), base `16px`, minimum label `0.75rem` (`12px`)
- **Ikon:** `Phosphor Icons` (`Phosphor.woff2`, lokal offline)
- **Token CSS (`web/static/css/app.css`):**
  - Light: `--vibe-background: oklch(96.8% 0.007 247.9)`, `--vibe-surface: oklch(100% 0 0)`, `--vibe-text-main: oklch(20.8% 0.042 265.7)`, `--vibe-text-sub: oklch(44.6% 0.043 257.3)`, `--vibe-accent-1: oklch(53.4% 0.095 194.7)`
  - Dark: `--vibe-background: oklch(17.5% 0.022 256.8)`, `--vibe-surface: oklch(22.0% 0.024 256.8)`, `--vibe-text-main: oklch(94.5% 0.008 247.9)`, `--vibe-accent-1: oklch(66.0% 0.115 194.7)`
- **Layout:** Vertical sidebar kiri, topbar sticky dengan theme switch, split login borderless, logo as-is tanpa kotak/border, focus-visible ring global (`WCAG 2.2 AA`).
- **Print Stylesheet:** Halaman cetak surat (`A4` `210×297mm` / `F4` `215×330mm`), disposisi, dan agenda selalu berlatar putih bersih (`#fff`).
