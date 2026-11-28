// Original vector artwork for Go's. Everything here is drawn for this
// project: monoline script lettering, tulips, diagonal shadow planes. Colors
// come from CSS custom properties so the art follows the active theme.

const LETTERS = [
  "M108 46 C102 24 72 16 50 32 C26 50 26 96 54 107 C76 116 100 104 102 84 L102 80 L90 80",
  "M102 92 C108 104 118 108 126 104",
  "M152 82 C136 74 122 86 126 98 C130 110 150 108 154 96 C157 86 152 80 146 81 C152 90 162 92 174 86",
  "M192 108 C198 100 204 90 208 80 C212 90 224 98 218 108 C213 117 198 116 190 109",
];
const SWASH = "M36 132 C100 122 196 126 272 104";
const PETAL = "M178 38 C188 28 200 36 193 52 C189 60 183 64 176 68 C180 58 168 50 178 38 Z";

/**
 * The Go's lettering. `animate` draws the strokes in on first paint
 * (respecting prefers-reduced-motion through CSS).
 */
export function logo(opts: { swash?: boolean; animate?: boolean; title?: boolean } = {}): string {
  const swash = opts.swash ?? true;
  const paths = (cls: string) =>
    LETTERS.map((d, i) => `<path class="${cls}" style="--i:${i}" pathLength="1" d="${d}"/>`).join("") +
    (swash ? `<path class="${cls} swash" style="--i:4" pathLength="1" d="${SWASH}"/>` : "");
  const vb = swash ? "20 14 266 128" : "20 14 214 106";
  return `<svg class="logo${opts.animate ? " logo-draw" : ""}" viewBox="${vb}" role="img" aria-label="Go's">
    ${opts.title ? "<title>Go's</title>" : ""}
    <g fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="8.5">
      <g class="logo-shadow" transform="translate(3.5 3.5)">${paths("ls")}</g>
      <g class="logo-ink">${paths("li")}</g>
    </g>
    <path class="logo-petal" d="${PETAL}"/>
  </svg>`;
}

/** Small mark for tight spaces (toolbar). */
export function mark(): string {
  return `<svg class="mark" viewBox="0 0 512 512" aria-hidden="true">
    <circle cx="256" cy="262" r="200" class="mark-disc"/>
    <g fill="none" stroke-linecap="round" stroke-linejoin="round" stroke-width="34">
      <path class="mark-shadow" transform="translate(9 9)" d="M318 186 C300 140 236 126 196 160 C150 198 156 290 210 312 C254 330 300 302 304 262 L304 252 L270 252"/>
      <path class="mark-ink" d="M318 186 C300 140 236 126 196 160 C150 198 156 290 210 312 C254 330 300 302 304 262 L304 252 L270 252"/>
    </g>
    <path class="mark-ink-fill" d="M352 150 C372 128 398 144 386 178 C379 196 366 206 350 214 C358 192 332 176 352 150 Z"/>
  </svg>`;
}

function tulip(x: number, y: number, s: number, tone: string, tilt = 0, stem = 210, leaf = 1): string {
  // A tulip head: three overlapping petals; stem and a long leaf.
  return `<g class="tulip" transform="translate(${x} ${y}) rotate(${tilt}) scale(${s})">
    <path class="stem" d="M0 0 C 4 ${stem * 0.4} -6 ${stem * 0.7} 2 ${stem}" />
    <path class="leaf" d="M2 ${stem * 0.92} C ${-50 * leaf} ${stem * 0.7} ${-56 * leaf} ${stem * 0.38} ${-34 * leaf} ${stem * 0.18} C ${-30 * leaf} ${stem * 0.45} ${-16 * leaf} ${stem * 0.7} 2 ${stem * 0.86} Z"/>
    <path class="petal ${tone} back" d="M-26 -30 C -30 -64 -6 -78 0 -82 C 6 -78 30 -64 26 -30 C 20 -6 -20 -6 -26 -30 Z"/>
    <path class="petal ${tone}" d="M-30 -36 C -34 -60 -22 -72 -14 -76 C -6 -60 -2 -46 0 -30 C -4 -4 -26 -6 -30 -36 Z"/>
    <path class="petal ${tone} front" d="M30 -36 C 34 -60 22 -72 14 -76 C 6 -60 2 -46 0 -30 C 4 -4 26 -6 30 -36 Z"/>
    <path class="petal-line" d="M0 -30 C 0 -48 0 -60 0 -70"/>
  </g>`;
}

/** Botanical composition for the welcome screen. */
export function bouquet(): string {
  return `<svg class="bouquet" viewBox="0 0 420 560" preserveAspectRatio="xMidYMid slice" aria-hidden="true">
    <defs>
      <filter id="grain" x="0" y="0" width="100%" height="100%">
        <feTurbulence type="fractalNoise" baseFrequency="0.9" numOctaves="2" stitchTiles="stitch"/>
        <feColorMatrix values="0 0 0 0 0  0 0 0 0 0  0 0 0 0 0  0 0 0 0.22 0"/>
        <feComposite in2="SourceGraphic" operator="in"/>
      </filter>
    </defs>
    <g class="bq-plane">
      <path class="sun" d="M300 40 a 92 92 0 1 1 -0.1 0 Z"/>
      <path class="diag" d="M0 260 L420 40 L420 160 L0 380 Z"/>
      <path class="diag soft" d="M0 420 L420 200 L420 250 L0 470 Z"/>
    </g>
    <g class="bq-flowers">
      ${tulip(320, 330, 1.0, "t-lavender", 14, 240, -1)}
      ${tulip(96, 330, 1.05, "t-coral", -16, 240, 1)}
      ${tulip(250, 260, 1.3, "t-rose", 9, 300, -1)}
      ${tulip(160, 215, 1.5, "t-ivory", -6, 340, 1)}
    </g>
    <rect width="420" height="560" filter="url(#grain)" class="grain"/>
  </svg>`;
}

/** A single small tulip for empty states and section ornaments. */
export function sprig(): string {
  return `<svg class="sprig" viewBox="-60 -100 120 250" aria-hidden="true">${tulip(0, 0, 0.9, "t-rose", 6, 150, 1)}</svg>`;
}

/** Two crossed stems: a quiet ornament for editorial separators. */
export function ornament(): string {
  return `<svg class="ornament" viewBox="0 0 120 20" aria-hidden="true">
    <path d="M2 10 H48 M72 10 H118" />
    <path class="o-petal" d="M60 3 C66 7 66 13 60 17 C54 13 54 7 60 3 Z"/>
  </svg>`;
}

/** Vinyl record motif for the About screen. */
export function record(): string {
  const grooves = Array.from({ length: 9 }, (_, i) =>
    `<circle cx="150" cy="150" r="${132 - i * 10}" class="groove"/>`).join("");
  return `<svg class="record" viewBox="0 0 300 300" aria-hidden="true">
    <circle cx="150" cy="150" r="140" class="vinyl"/>
    ${grooves}
    <circle cx="150" cy="150" r="46" class="label"/>
    <circle cx="150" cy="150" r="5" class="hole"/>
    <path d="M150 10 A140 140 0 0 1 290 150 L150 150 Z" class="sheen"/>
  </svg>`;
}
