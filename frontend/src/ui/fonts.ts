export const DEFAULT_OFFICE_FONTS: readonly string[] = [
  "Calibri",
  "Aptos",
  "Arial",
  "Times New Roman",
  "Verdana",
  "Tahoma",
  "Georgia",
  "Cambria",
  "Trebuchet MS",
  "Segoe UI",
  "Consolas",
  "Courier New",
  "Helvetica Neue",
  "Inter",
  "Roboto",
  "PT Sans",
  "PT Serif",
  "Ubuntu",
  "Liberation Sans",
  "Liberation Serif",
  "DejaVu Sans",
  "DejaVu Serif",
  "Noto Sans",
  "JetBrains Mono"
];

export const EXCEL_FONT_SIZES: readonly number[] = [
  8, 9, 10, 11, 12, 14, 16, 18, 20, 22, 24, 26, 28, 36, 48, 72
];

const METRIC_FALLBACKS: Record<string, string> = {
  calibri: '"Calibri", "Carlito", "Liberation Sans", -apple-system, sans-serif',
  aptos: '"Aptos", "Inter", "Liberation Sans", -apple-system, sans-serif',
  arial: '"Arial", "Liberation Sans", "Helvetica Neue", sans-serif',
  "times new roman": '"Times New Roman", "Liberation Serif", "DejaVu Serif", Georgia, serif',
  cambria: '"Cambria", "Caladea", "DejaVu Serif", Georgia, serif',
  consolas: '"Consolas", "Liberation Mono", "JetBrains Mono", monospace',
  "courier new": '"Courier New", "Liberation Mono", monospace',
  georgia: '"Georgia", "DejaVu Serif", serif',
  verdana: '"Verdana", "DejaVu Sans", sans-serif',
  tahoma: '"Tahoma", "DejaVu Sans", sans-serif',
  "trebuchet ms": '"Trebuchet MS", "Liberation Sans", sans-serif',
  "segoe ui": '"Segoe UI", -apple-system, "Ubuntu", sans-serif'
};

export function resolveCanvasFontStack(family: string | undefined, fallback: string): string {
  const clean = family?.trim();
  if (!clean) return fallback;
  const mapped = METRIC_FALLBACKS[clean.toLowerCase()];
  if (mapped) return mapped;
  const escaped = clean.replace(/"/g, "");
  return `"${escaped}", ${fallback}`;
}

export function ensureSelectHasOption(sel: HTMLSelectElement, val: string): void {
  if (!val) return;
  for (const opt of Array.from(sel.options)) {
    if (opt.value === val) return;
  }
  const o = document.createElement("option");
  o.value = val;
  o.textContent = val;
  sel.appendChild(o);
}
