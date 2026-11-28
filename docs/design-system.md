# Design system

> *Imagine an independent music record translated into a thoughtfully designed Go playground.*

Go's borrows the mood of Her's' album art — *Songs of Her's* (diagonal shadows,
magenta planes, plum darkness) and *Invitation to Her's* (tulips, romance,
delicate lettering) — and reinterprets it. Nothing is copied: the lettering,
illustrations and icon are drawn for this project, and the palette is our
reading of those references, not an official one.

Balance: **80 % quiet, technical interface — 20 % expression.** The art lives in
the Welcome sleeve, About, Learning and empty states. The editor never has
textures, photos, gradients or ornaments behind code.

## Tokens

All colors are CSS custom properties in `frontend/src/styles/tokens.css`,
switched by `<html data-theme="…">`. Monaco themes mirror them in
`features/editor/monaco.ts`, so the whole app — editor included — changes at once.

| Token | Songs of Go (dark) | Invitation to Go (light) |
|---|---|---|
| `--bg` | `#251727` | `#F8EFF1` |
| `--sidebar` | `#301936` | `#F0DFE7` |
| `--editor-bg` | `#211724` | `#FFF9F7` |
| `--surface` / `--surface-2` | `#382139` / `#48263F` | `#F5E6EB` / `#FFF9F7` |
| `--accent` | `#A51D68` | `#A51D68` |
| `--active` | `#C98DB5` | `#64264E` |
| `--deco` | `#E44743` | `#E44743` |
| `--text` / `-2` / `-3` | `#F8EFF1` / `#D1B5CB` / **`#B398AE`** | `#301936` / `#64264E` / `#76596E` |
| `--border` | `#59374F` | `#DEC5D4` |
| `--selection` | `#64264E` | `#E2C8DC` |
| success / warning / error | `#A7C99B` / `#F4BE86` / `#FF8585` | `#3D6945` / `#95601E` / `#B62D36` |

**Contrast (WCAG 2.1, measured):** every text/background pair is ≥ 4.5:1. The only
pair that failed was dark muted text on the elevated surface (`#AB8FA7` on
`#48263F` = 4.44), so `--text-3` was lightened to `#B398AE` (4.94). All Monaco
syntax colors are ≥ 4.59:1 against their editor background.

Intense colors are reserved: magenta for the primary action (Run) and the
active nav marker, coral for the cursor, the active console tab and small
editorial accents. Surfaces stay desaturated plum or ivory; never pure white.

## Type

| Level | Family | Use |
|---|---|---|
| Brand | Original vector lettering (`components/art.ts`) | Logo only |
| Editorial | **Fraunces** (variable, opsz/SOFT/WONK axes) | Page titles, welcome, About, learning headers, small italic captions |
| Interface | **DM Sans** | Everything functional |
| Code | **JetBrains Mono** | Editor, console, paths, metrics; ligatures off by default (setting) |

Fonts are bundled through `@fontsource-variable/*` and served locally; license
texts are in `/LICENSES`.

## Brand

- **Logo** — a monoline script "Go's" with a coral offset shadow (retro two-colour
  print), a tulip-petal apostrophe, and an underline swash. Strokes draw in on the
  welcome screen. Variants follow the theme through `--logo-ink`, `--logo-shadow`,
  `--logo-petal`.
- **Icon** (`assets/brand/icon.svg` → `build/appicon.png`) — the script G and
  petal on a magenta record, with a diagonal shadow plane; legible at 32 px.
- The Gopher is intentionally absent: the brand stands on its own.

## Illustration

Tulips (three-petal heads, botanical-green stems and leaves), a coral sun,
diagonal shadow planes and a fine SVG grain (`feTurbulence`). Used in the
Welcome "sleeve", the sidebar sprig, empty states, the Learning header and the
About record.

## Layout

```text
┌ topbar 44px: logo · tagline │ experiment name · status pill │ theme · palette · settings ┐
├ sidebar 248px (resizable, collapses to 56px) ┬ editor toolbar 40px: file · origin · Format · Save · Stop · Run ┤
│ Workspace / Learn / concepts / sprig          │ Monaco (dominant)                                               │
│                                               ├ ═ resizable divider ═                                           │
│ Settings · About · Collapse                   │ Console: Output | Problems · meta · find/scroll/copy/clear      │
├───────────────────────────────────────────────┴─────────────────────────────────────────────────────────────────┤
└ status bar 26px: Go version · gopls · local runtime · problems … run state · Ln/Col · UTF-8 · saved ┘
```

## Motion

120–420 ms, one easing curve (`cubic-bezier(.22,.61,.36,1)`). Used for: theme
crossfade, sidebar width, console expand, view fade-in, button press, status
pulse while compiling/running, logo draw-in, tulips rising on the welcome
screen, autosave flash. `prefers-reduced-motion` disables all of it.

## Accessibility

Keyboard: every action is a button or has a shortcut; dividers are focusable
separators that move with arrow keys; dialogs trap Escape/Enter and restore
focus. Status is never color-only: history rows and the console show an icon
and a word for each state. Focus rings use `--focus`.
