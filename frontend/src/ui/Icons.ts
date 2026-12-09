// Crisp 16x16 / 24x24 SVG icons styled after modern Microsoft Excel (Fluent UI).

function svg(body: string, size = 16): string {
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${String(size)}" height="${String(size)}" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${body}</svg>`;
}

export const Icons = {
  // Quick Access / File
  save: svg(`<path d="M4 3h9l3 3v11H4V3z"/><path d="M7 3v4h6V3"/><rect x="6.5" y="11" width="7" height="6" rx="0.5"/>`, 15),
  undo: svg(`<path d="M7 6L3 10l4 4"/><path d="M4 10h8a4 4 0 1 1 0 8h-2"/>`, 15),
  redo: svg(`<path d="M13 6l4 4-4 4"/><path d="M16 10H8a4 4 0 1 0 0 8h2"/>`, 15),
  print: svg(`<path d="M6 7V3h8v4"/><rect x="3" y="7" width="14" height="7" rx="1.5"/><path d="M6 12h8v5H6v-5z"/>`, 15),
  fileNew: svg(`<path d="M5 2.5h6.5L15.5 6.5v11H5v-15z"/><path d="M11.5 2.5v4h4"/>`, 18),
  fileOpen: svg(`<path d="M2.5 6.5A1.5 1.5 0 0 1 4 5h4l1.5 2H16a1.5 1.5 0 0 1 1.5 1.5v6A1.5 1.5 0 0 1 16 16H4a1.5 1.5 0 0 1-1.5-1.5v-8z"/>`, 18),
  lock: svg(`<rect x="4.5" y="9" width="11" height="8" rx="1.5"/><path d="M7 9V6.5a3 3 0 0 1 6 0V9"/>`, 18),

  // Clipboard
  pasteLg: svg(`<rect x="5" y="4" width="10" height="13" rx="1.5" stroke="#b45309" fill="#fef3c7"/><path d="M7.5 4V3a1 1 0 0 1 1-1h3a1 1 0 0 1 1 1v1" stroke="#b45309"/><rect x="8.5" y="8" width="7.5" height="9.5" rx="1" fill="#ffffff" stroke="var(--og-accent)"/>`, 24),
  cut: svg(`<circle cx="6" cy="14.5" r="2.2"/><circle cx="14" cy="14.5" r="2.2"/><path d="M7.5 12.8L14 4M12.5 12.8L6 4"/>`, 15),
  copy: svg(`<rect x="7" y="6" width="9" height="11" rx="1.2"/><path d="M13 6V4.2A1.2 1.2 0 0 0 11.8 3H5.2A1.2 1.2 0 0 0 4 4.2v8.6A1.2 1.2 0 0 0 5.2 14H7"/>`, 15),
  painter: svg(`<path d="M4 4h11v4H4z" fill="#fde68a" stroke="#b45309"/><path d="M9.5 8v3.5l1.5 1.5v4H8v-4l1.5-1.5"/>`, 15),

  // Borders & Alignment
  borders: svg(`<rect x="3" y="3" width="14" height="14" rx="1"/><path d="M10 3v14M3 10h14"/>`, 15),
  alignTop: svg(`<path d="M3 4h14M5 8h10M3 12h14"/>`, 14),
  alignMiddle: svg(`<path d="M3 6h14M5 10h10M3 14h14"/>`, 14),
  alignBottom: svg(`<path d="M3 8h14M5 12h10M3 16h14"/>`, 14),
  alignLeft: svg(`<path d="M3 5h14M3 9h9M3 13h12M3 17h8"/>`, 14),
  alignCenter: svg(`<path d="M3 5h14M5.5 9h9M4 13h12M6 17h8"/>`, 14),
  alignRight: svg(`<path d="M3 5h14M8 9h9M5 13h12M9 17h8"/>`, 14),
  wrapText: svg(`<path d="M3 5h14M3 10h11a2.5 2.5 0 0 1 0 5h-3"/><path d="M12.5 13l-2 2 2 2"/><path d="M3 15h5"/>`, 15),
  merge: svg(`<rect x="2.5" y="4" width="15" height="12" rx="1"/><path d="M7 10h6M8.5 8l-2 2 2 2M11.5 8l2 2-2 2"/>`, 15),
  rotate: svg(`<path d="M5 15L14 6"/><path d="M9 6h5v5"/><path d="M4 16h12" stroke-opacity="0.45"/>`, 14),

  // Styles & Cells
  condFmtLg: svg(`<rect x="2.5" y="3" width="15" height="14" rx="1.5" stroke="#475569"/><rect x="4.5" y="5" width="4.5" height="3" fill="#fca5a5" stroke="none"/><rect x="10.5" y="5" width="5" height="3" fill="#86efac" stroke="none"/><rect x="4.5" y="9.5" width="7" height="2.5" fill="#60a5fa" stroke="none"/><rect x="4.5" y="13.5" width="10" height="2" fill="#3b82f6" stroke="none"/>`, 22),
  tableLg: svg(`<rect x="2.5" y="3.5" width="15" height="13" rx="1.5" stroke="var(--og-accent)"/><rect x="2.5" y="3.5" width="15" height="4" fill="var(--og-accent)" stroke="none"/><path d="M2.5 11.5h15M7.5 7.5v9M12.5 7.5v9" stroke="var(--og-accent)" stroke-opacity="0.7"/>`, 22),
  insertRow: svg(`<rect x="3" y="4" width="14" height="12" rx="1"/><path d="M3 8h14M3 12h14"/><path d="M10 9.2v1.6M9.2 10h1.6" stroke="var(--og-accent)"/>`, 15),
  deleteRow: svg(`<rect x="3" y="4" width="14" height="12" rx="1"/><path d="M3 8h14M3 12h14"/><path d="M8.5 9l3 2M11.5 9l-3 2" stroke="#dc2626"/>`, 15),
  clearFmt: svg(`<path d="M14 5l-7 9H4l-1.5-2 7-8.5L14 5z" fill="#fbcfe8" stroke="#be185d"/><path d="M7 14h9"/>`, 15),

  // Editing & Data
  fillDown: svg(`<rect x="4" y="3" width="12" height="5" rx="1"/><path d="M10 9v8M7 14l3 3 3-3" stroke="var(--og-accent)"/>`, 15),
  filter: svg(`<path d="M3 4h14l-5.5 6.5V16l-3-1.5v-4L3 4z" stroke="var(--og-accent)"/>`, 15),
  cellStylesLg: svg(`<rect x="2.5" y="3" width="7" height="6" rx="1" fill="var(--og-accent)" fill-opacity="0.25"/><rect x="10.5" y="3" width="7" height="6" rx="1"/><rect x="2.5" y="11" width="7" height="6" rx="1"/><rect x="10.5" y="11" width="7" height="6" rx="1" fill="var(--og-accent)" fill-opacity="0.5"/>`, 24),
  autoSum: svg(`<path d="M15 4H5l5.5 6L5 16h10" stroke="var(--og-accent)" stroke-width="1.8"/>`, 16),
  sortAsc: svg(`<path d="M6 4v12M3.5 13.5L6 16l2.5-2.5" stroke="var(--og-accent)"/><path d="M12 6h5M12 10h4M12 14h3"/>`, 15),
  sortDesc: svg(`<path d="M6 16V4M3.5 6.5L6 4l2.5 2.5" stroke="var(--og-accent)"/><path d="M12 6h3M12 10h4M12 14h5"/>`, 15),
  filterLg: svg(`<path d="M3 4.5h14l-5.2 6v5l-3.6 1.5v-6.5L3 4.5z" fill="#e0f2fe" stroke="#0369a1"/>`, 22),
  findLg: svg(`<circle cx="9" cy="9" r="5.2" stroke="var(--og-accent)"/><path d="M13 13l4.2 4.2" stroke="var(--og-accent)" stroke-width="1.8"/>`, 22),

  // Insert / Charts / Pivot / Tools
  pivotLg: svg(`<rect x="3" y="3" width="14" height="14" rx="1.5" stroke="var(--og-accent)"/><rect x="3" y="3" width="14" height="3.5" fill="var(--og-accent-soft)" stroke="none"/><rect x="3" y="6.5" width="4" height="10.5" fill="var(--og-accent-soft)" stroke="none"/><path d="M11 10h3v3M14 10l-4 4" stroke="var(--og-accent)"/>`, 22),
  chartColLg: svg(`<path d="M3 16.5h14"/><rect x="4.5" y="10" width="2.8" height="6.5" fill="var(--og-accent)" stroke="none"/><rect x="8.8" y="6" width="2.8" height="10.5" fill="#0ea5e9" stroke="none"/><rect x="13.1" y="8" width="2.8" height="8.5" fill="#f59e0b" stroke="none"/>`, 22),
  chartLineLg: svg(`<path d="M3 16.5h14"/><path d="M4 13l4-5 4 3 4.5-6" stroke="var(--og-accent)" stroke-width="1.8"/>`, 22),
  chartPieLg: svg(`<circle cx="10" cy="10" r="6.5" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/><path d="M10 10V3.5A6.5 6.5 0 0 1 16.5 10H10z" fill="var(--og-accent)" stroke="none"/>`, 22),
  chartScatterLg: svg(`<path d="M3.5 3.5v13h13"/><circle cx="7" cy="12" r="1.3" fill="var(--og-accent)" stroke="none"/><circle cx="10" cy="9" r="1.3" fill="#0ea5e9" stroke="none"/><circle cx="13.5" cy="6.5" r="1.3" fill="var(--og-accent)" stroke="none"/><circle cx="15" cy="11" r="1.3" fill="#f59e0b" stroke="none"/>`, 22),
  imageLg: svg(`<rect x="3" y="4" width="14" height="12" rx="1.5" stroke="#0369a1" fill="#f0f9ff"/><circle cx="7.5" cy="8" r="1.3" fill="#f59e0b" stroke="none"/><path d="M3.5 14l3.5-3.5 2.5 2.5 3-3.5 4 4.5" stroke="#0369a1"/>`, 22),
  // Insert tab
  pivotRecLg: svg(`<rect x="2.5" y="3" width="15" height="14" rx="1.5"/><path d="M2.5 7h15M7 3v14"/><path d="M12.5 9.5l.9 1.9 2.1.3-1.5 1.4.4 2.1-1.9-1-1.9 1 .4-2.1-1.5-1.4 2.1-.3z" fill="#f59e0b" stroke="none"/>`, 22),
  chartRecLg: svg(`<path d="M3 16.5h14"/><rect x="4.5" y="10" width="2.6" height="6.5" fill="var(--og-accent)" stroke="none"/><rect x="8.6" y="7" width="2.6" height="9.5" fill="#0ea5e9" stroke="none"/><path d="M15 3.5l.8 1.7 1.9.3-1.4 1.3.3 1.9-1.6-.9-1.7.9.3-1.9-1.4-1.3 1.9-.3z" fill="#f59e0b" stroke="none"/>`, 22),
  pivotChartLg: svg(`<rect x="2.5" y="2.5" width="9" height="9" rx="1"/><path d="M2.5 5.5h9M5.5 2.5v9"/><path d="M9 17.5h9"/><rect x="11" y="13" width="2" height="4.5" fill="var(--og-accent)" stroke="none"/><rect x="14.5" y="10.5" width="2" height="7" fill="#0ea5e9" stroke="none"/>`, 22),
  shapesLg: svg(`<rect x="2.5" y="3" width="8" height="7" rx="1" fill="#bfdbfe"/><circle cx="13.5" cy="13" r="4.5" fill="#fde68a"/>`, 22),
  textBoxLg: svg(`<rect x="2.5" y="3.5" width="15" height="13" rx="1" stroke-dasharray="2 1.5"/><path d="M6.5 7.5h7M10 7.5v6"/>`, 22),
  wordArtLg: svg(`<path d="M4 16l4.5-12h1L14 16" stroke="var(--og-accent)" stroke-width="2"/><path d="M5.8 11.5h6.4" stroke="var(--og-accent)" stroke-width="2"/><path d="M15 6.5l2 2" stroke="#f59e0b"/>`, 22),
  headerFooterLg: svg(`<rect x="4" y="2.5" width="12" height="15" rx="1"/><path d="M6 5h8M6 15h8" stroke="var(--og-accent)" stroke-width="1.8"/><path d="M6.5 8.5h7M6.5 11h5" stroke="#94a3b8"/>`, 22),
  symbolLg: svg(`<path d="M5 15.5h3.2v-1.2A5 5 0 0 1 5.5 9.8 4.5 4.5 0 0 1 10 5a4.5 4.5 0 0 1 4.5 4.8 5 5 0 0 1-2.7 4.5v1.2H15"/>`, 22),
  slicerLg: svg(`<rect x="3" y="2.5" width="14" height="15" rx="1.5"/><path d="M3 6h14"/><rect x="5" y="8" width="10" height="2.5" rx="0.6" fill="var(--og-accent)" stroke="none"/><rect x="5" y="11.5" width="10" height="2.5" rx="0.6"/>`, 22),
  timelineLg: svg(`<rect x="2.5" y="5" width="15" height="10" rx="1.5"/><path d="M2.5 9h15"/><path d="M5.5 9v6M8.5 9v6M11.5 9v6M14.5 9v6" stroke="#94a3b8"/><rect x="8.5" y="9.6" width="6" height="4.8" fill="var(--og-accent)" stroke="none" opacity="0.8"/>`, 22),
  chartCol: svg(`<path d="M3 16.5h14"/><rect x="5" y="9" width="2.6" height="7.5"/><rect x="9" y="5" width="2.6" height="11.5"/><rect x="13" y="11" width="2.6" height="5.5"/>`),
  chartLine: svg(`<path d="M3 16.5h14"/><path d="M4 13l4-4 3 2.5L16.5 5"/>`),
  chartPie: svg(`<circle cx="10" cy="10" r="6.5"/><path d="M10 3.5V10h6.5"/>`),
  sparkLine: svg(`<path d="M3 12.5l3-4 3 2.5 3.5-5 4.5 4"/>`),
  sparkColumn: svg(`<path d="M4 15V9M7.5 15V6M11 15v-4M14.5 15V4"/>`),
  sparkWinLoss: svg(`<path d="M3 10h14" stroke="#94a3b8"/><path d="M5 10V6M8 10V6M14 10V6" stroke="var(--og-accent)" stroke-width="2"/><path d="M11 10v4" stroke="#ef4444" stroke-width="2"/>`),
  sparklineLg: svg(`<rect x="2.5" y="5" width="15" height="10" rx="1.5" stroke="#64748b"/><path d="M4.5 12l2.5-3 2.5 2 3-4 3 3.5" stroke="var(--og-accent)" stroke-width="1.7"/>`, 22),
  linkLg: svg(`<path d="M8.5 11.5l3-3"/><path d="M7 13a3 3 0 0 1 0-4.2l1.8-1.8a3 3 0 0 1 4.2 0"/><path d="M13 7a3 3 0 0 1 0 4.2L11.2 13a3 3 0 0 1-4.2 0"/>`, 22),
  commentLg: svg(`<path d="M3.5 4.5h13v9h-7l-3.5 3v-3h-2.5v-9z" fill="#fef9c3" stroke="#ca8a04"/>`, 22),
  fxLg: svg(`<path d="M7 16c1-6 1.5-11 4.5-11 .8 0 1.4.4 1.7.9M5 9.5h6M12.5 11l4 5M16.5 11l-4 5" stroke="var(--og-accent)" stroke-width="1.6"/>`, 22),
  namesLg: svg(`<rect x="3" y="4" width="14" height="12" rx="1.5" stroke="#475569"/><path d="M6 8h8M6 12h5" stroke="var(--og-accent)"/>`, 22),
  traceLg: svg(`<circle cx="5" cy="6" r="1.5" fill="#2563eb" stroke="none"/><circle cx="15" cy="14" r="1.5" fill="#16a34a" stroke="none"/><path d="M6.5 6.8l7 6.4" stroke="#2563eb"/><path d="M11 13.5h3v-3" stroke="#2563eb"/>`, 22),
  recalcLg: svg(`<path d="M16 10a6 6 0 1 1-1.8-4.3"/><path d="M16 4v3.5h-3.5"/>`, 22),
  sqlLg: svg(`<ellipse cx="10" cy="5.5" rx="6" ry="2.2" fill="#e0f2fe" stroke="#0369a1"/><path d="M4 5.5v9c0 1.2 2.7 2.2 6 2.2s6-1 6-2.2v-9"/><path d="M4 10c0 1.2 2.7 2.2 6 2.2s6-1 6-2.2"/>`, 22),
  etlLg: svg(`<path d="M3.5 6h5l2 4-2 4h-5z" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/><path d="M11.5 6h5v8h-5l2-4-2-4z" fill="#dbeafe" stroke="#2563eb"/>`, 22),
  validationLg: svg(`<rect x="3" y="4" width="14" height="12" rx="1.5" stroke="#475569"/><path d="M6.5 10l2.2 2.2 4.8-4.8" stroke="var(--og-accent)" stroke-width="1.8"/>`, 22),
  toolsLg: svg(`<path d="M12.8 4.2a4 4 0 0 0-5.2 5.2L3.5 13.5l3 3 4.1-4.1a4 4 0 0 0 5.2-5.2l-2.2 2.2-2-2 2.2-2.2z" stroke="#475569"/>`, 22),
  groupLg: svg(`<path d="M4 5h12M4 10h12M4 15h12"/><rect x="2" y="8" width="5" height="5" rx="0.8" fill="#ffffff" stroke="var(--og-accent)"/><path d="M3.5 10.5h2" stroke="var(--og-accent)"/>`, 22),
  shieldLg: svg(`<path d="M10 2.8l6 2.4v4.6c0 3.7-2.6 6.4-6 7.4-3.4-1-6-3.7-6-7.4V5.2l6-2.4z" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/>`, 22),
  diffLg: svg(`<rect x="2.5" y="4" width="6.5" height="12" rx="1" stroke="#475569"/><rect x="11" y="4" width="6.5" height="12" rx="1" stroke="var(--og-accent)"/><path d="M4.5 8h2.5M13 8h2.5M13 12h2.5"/>`, 22),
  freezeLg: svg(`<rect x="3" y="3.5" width="14" height="13" rx="1.5" stroke="#0369a1"/><rect x="3" y="3.5" width="14" height="3.8" fill="#bae6fd" stroke="none"/><rect x="3" y="3.5" width="4.5" height="13" fill="#e0f2fe" stroke="none"/><path d="M3 7.3h14M7.5 3.5v13" stroke="#0369a1"/>`, 22),
  macroLg: svg(`<path d="M6.5 5l8 5-8 5V5z" fill="var(--og-accent-soft)" stroke="var(--og-accent)"/>`, 22),
  themeToggle: svg(`<circle cx="10" cy="10" r="6"/><path d="M10 4v12a6 6 0 0 0 0-12z" fill="currentColor" stroke="none"/>`, 14)
};
