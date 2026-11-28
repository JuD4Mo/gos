import {
  createElement, type IconNode,
  Play, Square, Sparkles, BookmarkPlus, Sprout, Disc3, Sun, Moon, Settings2, History,
  Library, SquareCode, PanelLeftClose, PanelLeftOpen, CornerDownLeft, Copy, Trash2, Eraser,
  ArrowDownToLine, Search, ChevronDown, ChevronUp, Command, FileCode2, Info, CircleCheck,
  CircleX, TriangleAlert, OctagonX, Timer, LoaderCircle, Upload, Download, Pencil, CopyPlus,
  RotateCcw, X, Plus, Keyboard, Hourglass, Ban, RefreshCw, BookOpen, Maximize2, Minimize2,
  Terminal, Flower, ArrowUpDown, Flower2, FolderOpen, Scale,
} from "lucide";

const registry: Record<string, IconNode> = {
  play: Play, stop: Square, format: Sparkles, bookmark: BookmarkPlus, sprout: Sprout, disc: Disc3,
  sun: Sun, moon: Moon, settings: Settings2, history: History, library: Library, editor: SquareCode,
  collapse: PanelLeftClose, expand: PanelLeftOpen, enter: CornerDownLeft, copy: Copy, trash: Trash2,
  clear: Eraser, autoscroll: ArrowDownToLine, search: Search, down: ChevronDown, up: ChevronUp,
  command: Command, file: FileCode2, info: Info, success: CircleCheck, error: CircleX,
  warning: TriangleAlert, panic: OctagonX, timer: Timer, loader: LoaderCircle, upload: Upload,
  download: Download, edit: Pencil, duplicate: CopyPlus, restore: RotateCcw, close: X, plus: Plus,
  keyboard: Keyboard, hourglass: Hourglass, ban: Ban, refresh: RefreshCw, book: BookOpen,
  maximize: Maximize2, minimize: Minimize2, terminal: Terminal, flower: Flower, sort: ArrowUpDown,
  tulip: Flower2, folder: FolderOpen, scale: Scale,
};

export type IconName = keyof typeof registry;

export function icon(name: IconName, size = 16, extraClass = ""): SVGElement {
  const el = createElement(registry[name], {
    width: size, height: size, "stroke-width": 1.75, "aria-hidden": "true",
    class: `icon ${extraClass}`.trim(),
  });
  return el;
}
