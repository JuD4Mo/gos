// Monaco setup: only the editor core, its standard features and our own Go
// tokenizer are loaded (no TypeScript/CSS/HTML language workers).
import * as monaco from "monaco-editor/editor/editor.api";
import "monaco-editor/features/register.all";
import EditorWorker from "monaco-editor/editor/editor.worker?worker";

(self as unknown as { MonacoEnvironment: monaco.Environment }).MonacoEnvironment = {
  getWorker: () => new EditorWorker(),
};

export { monaco };

// ---------- Go language ----------

const keywords = [
  "break", "case", "chan", "const", "continue", "default", "defer", "else", "fallthrough", "for",
  "func", "go", "goto", "if", "import", "interface", "map", "package", "range", "return", "select",
  "struct", "switch", "type", "var",
];
const types = [
  "bool", "byte", "complex64", "complex128", "error", "float32", "float64", "int", "int8", "int16",
  "int32", "int64", "rune", "string", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr", "any",
  "comparable",
];
const constants = ["true", "false", "nil", "iota"];
const builtins = [
  "append", "cap", "clear", "close", "complex", "copy", "delete", "imag", "len", "make", "max", "min",
  "new", "panic", "print", "println", "real", "recover",
];

const goLanguage: monaco.languages.IMonarchLanguage = {
  defaultToken: "",
  tokenPostfix: ".go",
  keywords, types, constants, builtins,
  operators: [
    "+", "-", "*", "/", "%", "&", "|", "^", "<<", ">>", "&^", "+=", "-=", "*=", "/=", "%=", "&=", "|=",
    "^=", "<<=", ">>=", "&^=", "&&", "||", "<-", "++", "--", "==", "<", ">", "=", "!", "!=", "<=", ">=",
    ":=", "...", "~",
  ],
  symbols: /[=><!~?:&|+\-*/^%]+/,
  escapes: /\\(?:[abfnrtv\\"']|x[0-9A-Fa-f]{2}|u[0-9A-Fa-f]{4}|U[0-9A-Fa-f]{8}|[0-7]{3})/,
  tokenizer: {
    root: [
      // a name directly followed by "(" or "[...](": a call or declaration
      [/[a-zA-Z_]\w*(?=\s*\()/, {
        cases: { "@keywords": "keyword", "@types": "type", "@builtins": "predefined", "@default": "function" },
      }],
      [/[A-Z]\w*(?=\s*[{.\]])/, "type.identifier"],
      [/[a-zA-Z_]\w*/, {
        cases: { "@keywords": "keyword", "@types": "type", "@constants": "constant", "@builtins": "predefined", "@default": "identifier" },
      }],
      { include: "@whitespace" },
      [/[{}()[\]]/, "@brackets"],
      [/@symbols/, { cases: { "@operators": "operator", "@default": "" } }],
      [/\d*\.\d+([eE][-+]?\d+)?i?/, "number.float"],
      [/0[xX][0-9a-fA-F_]+/, "number.hex"],
      [/0[oO]?[0-7_]+/, "number.octal"],
      [/0[bB][01_]+/, "number.binary"],
      [/\d[\d_]*(\.\d*)?([eE][-+]?\d+)?i?/, "number"],
      [/[;,.]/, "delimiter"],
      [/"([^"\\]|\\.)*$/, "string.invalid"],
      [/"/, "string", "@string"],
      [/`/, "string", "@rawstring"],
      [/'[^\\']'/, "string"],
      [/(')(@escapes)(')/, ["string", "string.escape", "string"]],
      [/'/, "string.invalid"],
    ],
    whitespace: [
      [/[ \t\r\n]+/, ""],
      [/\/\*/, "comment", "@comment"],
      [/\/\/.*$/, "comment"],
    ],
    comment: [
      [/[^/*]+/, "comment"],
      [/\*\//, "comment", "@pop"],
      [/[/*]/, "comment"],
    ],
    string: [
      [/[^\\"%]+/, "string"],
      [/%[-+# 0]*(\d+|\*)?(\.(\d+|\*))?[vTtbcdoOqxXUeEfFgGsp%]/, "string.format"],
      [/%/, "string"],
      [/@escapes/, "string.escape"],
      [/\\./, "string.escape.invalid"],
      [/"/, "string", "@pop"],
    ],
    rawstring: [
      [/[^`]+/, "string"],
      [/`/, "string", "@pop"],
    ],
  },
};

const goConfiguration: monaco.languages.LanguageConfiguration = {
  comments: { lineComment: "//", blockComment: ["/*", "*/"] },
  brackets: [["{", "}"], ["[", "]"], ["(", ")"]],
  autoClosingPairs: [
    { open: "{", close: "}" },
    { open: "[", close: "]" },
    { open: "(", close: ")" },
    { open: "`", close: "`", notIn: ["string"] },
    { open: '"', close: '"', notIn: ["string"] },
    { open: "'", close: "'", notIn: ["string", "comment"] },
  ],
  surroundingPairs: [
    { open: "{", close: "}" }, { open: "[", close: "]" }, { open: "(", close: ")" },
    { open: "`", close: "`" }, { open: '"', close: '"' }, { open: "'", close: "'" },
  ],
  indentationRules: {
    increaseIndentPattern: /^.*(\{[^}]*|\([^)]*|\[[^\]]*)$/,
    decreaseIndentPattern: /^\s*[})\]]/,
  },
  wordPattern: /(-?\d*\.\d\w*)|([^`~!@#%^&*()\-=+[{\]}\\|;:'",.<>/?\s]+)/g,
};

monaco.languages.register({ id: "go", extensions: [".go"], aliases: ["Go", "golang"] });
monaco.languages.setMonarchTokensProvider("go", goLanguage);
monaco.languages.setLanguageConfiguration("go", goConfiguration);

// ---------- themes ----------

interface Palette {
  base: "vs" | "vs-dark";
  bg: string; fg: string; keyword: string; string: string; number: string; func: string; type: string;
  operator: string; comment: string; error: string; constant: string; predefined: string; escape: string;
  selection: string; lineHighlight: string; gutter: string; lineNumber: string; lineNumberActive: string;
  cursor: string; indent: string; indentActive: string; widget: string; widgetBorder: string;
  accent: string; muted: string; warning: string; info: string; bracketMatch: string; findMatch: string;
}

const songs: Palette = {
  base: "vs-dark",
  bg: "#211724", fg: "#F8EFF1", keyword: "#E398C5", string: "#B3CC9F", number: "#F4B48C",
  func: "#E2C8DC", type: "#D4B8E8", operator: "#E398C5", comment: "#AA8CA4", error: "#FF8585",
  constant: "#F4B48C", predefined: "#E9A6B9", escape: "#F4BE86",
  selection: "#64264E", lineHighlight: "#2A1C2E", gutter: "#211724", lineNumber: "#6E5169",
  lineNumberActive: "#C98DB5", cursor: "#E44743", indent: "#3A2840", indentActive: "#59374F",
  widget: "#382139", widgetBorder: "#59374F", accent: "#A51D68", muted: "#B398AE", warning: "#F4BE86",
  info: "#C9B8E8", bracketMatch: "#64264E80", findMatch: "#A51D6888",
};

const invitation: Palette = {
  base: "vs",
  bg: "#FFF9F7", fg: "#301936", keyword: "#A51D68", string: "#456B42", number: "#9A482D",
  func: "#64264E", type: "#76528E", operator: "#A51D68", comment: "#826C7C", error: "#B62D36",
  constant: "#9A482D", predefined: "#8F2E57", escape: "#95601E",
  selection: "#E2C8DC", lineHighlight: "#F8EAEE", gutter: "#FFF9F7", lineNumber: "#B9A0B0",
  lineNumberActive: "#A51D68", cursor: "#E44743", indent: "#EEDDE5", indentActive: "#DEC5D4",
  widget: "#F5E6EB", widgetBorder: "#DEC5D4", accent: "#A51D68", muted: "#76596E", warning: "#95601E",
  info: "#5B4A86", bracketMatch: "#E2C8DCAA", findMatch: "#C98DB588",
};

const strip = (c: string) => c.replace("#", "");

function defineTheme(name: string, p: Palette) {
  monaco.editor.defineTheme(name, {
    base: p.base,
    inherit: true,
    rules: [
      { token: "", foreground: strip(p.fg) },
      { token: "identifier", foreground: strip(p.fg) },
      { token: "keyword", foreground: strip(p.keyword), fontStyle: "" },
      { token: "type", foreground: strip(p.type) },
      { token: "type.identifier", foreground: strip(p.type) },
      { token: "function", foreground: strip(p.func) },
      { token: "predefined", foreground: strip(p.predefined) },
      { token: "constant", foreground: strip(p.constant) },
      { token: "string", foreground: strip(p.string) },
      { token: "string.format", foreground: strip(p.escape) },
      { token: "string.escape", foreground: strip(p.escape) },
      { token: "string.invalid", foreground: strip(p.error) },
      { token: "number", foreground: strip(p.number) },
      { token: "operator", foreground: strip(p.operator) },
      { token: "delimiter", foreground: strip(p.muted) },
      { token: "comment", foreground: strip(p.comment), fontStyle: "italic" },
    ],
    colors: {
      "editor.background": p.bg,
      "editor.foreground": p.fg,
      "editorCursor.foreground": p.cursor,
      "editor.selectionBackground": p.selection,
      "editor.inactiveSelectionBackground": p.selection + "99",
      "editor.selectionHighlightBackground": p.selection + "88",
      "editor.wordHighlightBackground": p.selection + "77",
      "editor.wordHighlightStrongBackground": p.selection + "AA",
      "editor.lineHighlightBackground": p.lineHighlight,
      "editor.lineHighlightBorder": p.lineHighlight,
      "editorGutter.background": p.gutter,
      "editorLineNumber.foreground": p.lineNumber,
      "editorLineNumber.activeForeground": p.lineNumberActive,
      "editorIndentGuide.background1": p.indent,
      "editorIndentGuide.activeBackground1": p.indentActive,
      "editorWhitespace.foreground": p.indent,
      "editorBracketMatch.background": p.bracketMatch,
      "editorBracketMatch.border": p.accent,
      "editorBracketHighlight.foreground1": p.keyword,
      "editorBracketHighlight.foreground2": p.type,
      "editorBracketHighlight.foreground3": p.number,
      "editorError.foreground": p.error,
      "editorWarning.foreground": p.warning,
      "editorInfo.foreground": p.info,
      "editorOverviewRuler.border": p.bg,
      "editorOverviewRuler.errorForeground": p.error,
      "editorOverviewRuler.warningForeground": p.warning,
      "editorWidget.background": p.widget,
      "editorWidget.foreground": p.fg,
      "editorWidget.border": p.widgetBorder,
      "editorHoverWidget.background": p.widget,
      "editorHoverWidget.border": p.widgetBorder,
      "editorSuggestWidget.background": p.widget,
      "editorSuggestWidget.border": p.widgetBorder,
      "editorSuggestWidget.foreground": p.fg,
      "editorSuggestWidget.selectedBackground": p.selection,
      "editorSuggestWidget.highlightForeground": p.keyword,
      "editorSuggestWidget.focusHighlightForeground": p.keyword,
      "list.hoverBackground": p.lineHighlight,
      "list.highlightForeground": p.keyword,
      "editor.findMatchBackground": p.findMatch,
      "editor.findMatchHighlightBackground": p.selection + "99",
      "editor.findRangeHighlightBackground": p.lineHighlight,
      "input.background": p.bg,
      "input.border": p.widgetBorder,
      "input.foreground": p.fg,
      "inputOption.activeBorder": p.accent,
      "inputOption.activeBackground": p.selection,
      "focusBorder": p.accent,
      "scrollbar.shadow": "#00000000",
      "scrollbarSlider.background": p.muted + "33",
      "scrollbarSlider.hoverBackground": p.muted + "55",
      "scrollbarSlider.activeBackground": p.muted + "77",
      "minimap.background": p.bg,
      "minimapSlider.background": p.muted + "22",
      "editorCodeLens.foreground": p.muted,
      "editorLink.activeForeground": p.keyword,
      "editorGhostText.foreground": p.muted,
      "editorStickyScroll.background": p.bg,
      "editorMarkerNavigation.background": p.widget,
      "editorMarkerNavigationError.background": p.error,
      "peekViewEditor.background": p.bg,
      "peekViewResult.background": p.widget,
      "widget.shadow": "#00000040",
      "menu.background": p.widget,
      "menu.foreground": p.fg,
      "menu.selectionBackground": p.selection,
      "quickInput.background": p.widget,
      "quickInputList.focusBackground": p.selection,
    },
  });
}

defineTheme("songs-of-go", songs);
defineTheme("invitation-to-go", invitation);
