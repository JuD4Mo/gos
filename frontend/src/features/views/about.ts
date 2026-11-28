import { h } from "../../components/dom";
import { logo, record, ornament } from "../../components/art";

export function aboutView(version: string, goVersion: string, gopls: string): HTMLElement {
  const credit = (name: string, what: string, license: string) =>
    h("li", {}, h("strong", {}, name), h("span", {}, what), h("em", {}, license));
  const el = h("section", { class: "view view-page view-about", "aria-label": "About Go's" },
    h("div", { class: "page about" },
      h("div", { class: "about-hero" },
        h("div", { class: "about-record" }),
        h("div", { class: "about-text" },
          h("div", { class: "about-logo" }),
          h("p", { class: "about-version" }, `Version ${version}`, goVersion ? ` · ${goVersion}` : "", gopls ? ` · gopls ${gopls}` : ""),
          h("p", { class: "about-lede" }, "Go's is a little space for curiosity, experimentation, and the joy of learning Go. Inspired by the warmth, nostalgia, and creative spirit of Her's."),
          h("p", { class: "muted" }, "Go's is an independent, personal project. It is not affiliated with, sponsored or endorsed by Her's, their label, or the Go project. No music, photographs or album artwork are included; all illustrations and lettering are original."))),
      h("div", { class: "about-sep" }),
      h("div", { class: "about-cols" },
        h("section", {},
          h("h2", {}, "Made with"),
          h("ul", { class: "credits" },
            credit("Go", "language, toolchain, gofmt", "BSD-3-Clause"),
            credit("gopls", "language server (runs locally)", "BSD-3-Clause"),
            credit("Wails", "desktop runtime", "MIT"),
            credit("Monaco Editor", "code editor", "MIT"),
            credit("Lucide", "icons", "ISC"),
            credit("Vite & TypeScript", "build tooling", "MIT / Apache-2.0"))),
        h("section", {},
          h("h2", {}, "Typefaces"),
          h("ul", { class: "credits" },
            credit("Fraunces", "editorial type, by Undercase Type", "SIL OFL 1.1"),
            credit("DM Sans", "interface type, by Colophon Foundry", "SIL OFL 1.1"),
            credit("JetBrains Mono", "code type, by JetBrains", "SIL OFL 1.1")),
          h("p", { class: "muted small" }, "Fonts are bundled with the app and loaded locally; no request ever leaves your computer. Full license texts are in the LICENSES folder.")),
        h("section", {},
          h("h2", {}, "Promises"),
          h("ul", { class: "promises" },
            h("li", {}, "Works offline."),
            h("li", {}, "No telemetry, no accounts, no cloud."),
            h("li", {}, "Your code and output stay on this machine."),
            h("li", {}, "Nothing runs unless you press Run."))))));
  (el.querySelector(".about-record") as HTMLElement).innerHTML = record();
  (el.querySelector(".about-logo") as HTMLElement).innerHTML = logo({ title: true });
  (el.querySelector(".about-sep") as HTMLElement).innerHTML = ornament();
  return el;
}
