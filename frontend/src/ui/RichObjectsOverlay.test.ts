// @vitest-environment jsdom
import { describe, expect, it, vi } from "vitest";
import {
  SMARTART_LAYOUTS,
  openEquationModal,
  openSmartArtModal,
  renderMathHTML,
  renderSmartArtSVG
} from "./RichObjectDialogs";
import { RichObjectsOverlay } from "./RichObjectsOverlay";

describe("RichObjectDialogs math renderer & modal", () => {
  it("renders fractions, square roots, superscripts, Greek symbols and escapes XSS", () => {
    const html = renderMathHTML(`\\frac{-b \\pm \\sqrt{b^2 - 4ac}}{2a} + \\pi <script>alert(1)</script>`);
    expect(html).toContain("og-math-frac");
    expect(html).toContain("og-math-sqrt");
    expect(html).toContain("<sup");
    expect(html).toContain("±");
    expect(html).toContain("π");
    expect(html).not.toContain("<script>");
    expect(html).toContain("&lt;script&gt;");
  });

  it("opens equation modal, lets user pick a preset and submit", async () => {
    const p = openEquationModal();
    const presets = document.querySelectorAll<HTMLButtonElement>(".og-eq-preset-card");
    expect(presets.length).toBeGreaterThanOrEqual(5);
    presets[1]?.click(); // Pythagorean Theorem
    const submitBtn = Array.from(document.querySelectorAll<HTMLButtonElement>(".og-modal-footer button"))
      .find((b) => b.textContent.includes("Insert Equation"));
    expect(submitBtn).toBeDefined();
    submitBtn?.click();
    const res = await p;
    expect(res?.latex).toContain("a^2 + b^2 = c^2");
  });
});

describe("SmartArt SVG & modal", () => {
  it("renders all 9 SmartArt layouts and read-only cachedShapes fallback", () => {
    for (const def of SMARTART_LAYOUTS) {
      const svg = renderSmartArtSVG({
        id: "sa",
        layout: def.id,
        category: def.category,
        palette: "emerald",
        nodes: def.defaultNodes.map((n, i) => ({ id: String(i), text: n.text, level: n.level })),
        x: 100,
        y: 100,
        width: 420,
        height: 240
      });
      expect(svg.tagName.toLowerCase()).toBe("svg");
      expect(svg.querySelectorAll("text").length).toBe(def.defaultNodes.length);
    }

    const fallback = renderSmartArtSVG({
      id: "ro",
      layout: "unknown_excel",
      category: "Custom",
      nodes: [],
      readOnly: true,
      x: 50,
      y: 50,
      width: 300,
      height: 180,
      cachedShapes: [
        { id: "s1", kind: "roundRect", x: 0, y: 0, width: 120, height: 50, text: "Cached Node" }
      ]
    });
    expect(fallback.textContent).toContain("Cached Node");
  });

  it("indents and outdents SmartArt nodes via Tab and Shift+Tab", async () => {
    const p = openSmartArtModal();
    const ta = document.querySelector<HTMLTextAreaElement>(".og-modal-body textarea");
    expect(ta).not.toBeNull();
    if (!ta) return;
    ta.value = "Director\nManager";
    ta.setSelectionRange(10, 10);
    ta.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true, cancelable: true }));
    expect(ta.value).toBe("Director\n  Manager");

    ta.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", shiftKey: true, bubbles: true, cancelable: true }));
    expect(ta.value).toBe("Director\nManager");

    ta.dispatchEvent(new KeyboardEvent("keydown", { key: "Tab", bubbles: true, cancelable: true }));
    const submitBtn = Array.from(document.querySelectorAll<HTMLButtonElement>(".og-modal-footer button"))
      .find((b) => b.textContent.includes("Insert SmartArt"));
    submitBtn?.click();
    const res = await p;
    expect(res?.nodes.length).toBe(2);
    expect(res?.nodes[1]?.level).toBe(1);
  });
});

describe("RichObjectsOverlay", () => {
  it("mounts equations, SmartArt, and embedded cards with edit, open, sync, and delete callbacks", () => {
    const host = document.createElement("div");
    const onEquationEdit = vi.fn();
    const onEquationDelete = vi.fn();
    const onSmartArtEdit = vi.fn();
    const onEmbeddedOpen = vi.fn();
    const onEmbeddedSync = vi.fn();

    const overlay = new RichObjectsOverlay(host, {
      onEquationEdit,
      onEquationMove: vi.fn(),
      onEquationDelete,
      onSmartArtEdit,
      onSmartArtMove: vi.fn(),
      onSmartArtDelete: vi.fn(),
      onEmbeddedOpen,
      onEmbeddedSync,
      onEmbeddedMove: vi.fn(),
      onEmbeddedDelete: vi.fn()
    });

    overlay.render({
      equations: [{ id: "eq1", latex: "x^2", x: 80, y: 60, width: 200, height: 60 }],
      smartArts: [{
        id: "sa1",
        layout: "basic_process",
        category: "Process",
        nodes: [{ id: "n1", text: "A", level: 0 }, { id: "n2", text: "B", level: 0 }],
        x: 80,
        y: 140,
        width: 300,
        height: 150
      }],
      embedded: [{
        id: "emb1",
        fileName: "spec.pdf",
        mimeType: "application/pdf",
        label: "Spec PDF",
        sizeBytes: 2048,
        x: 80,
        y: 320,
        width: 180,
        height: 70
      }]
    });

    const eqCard = host.querySelector<HTMLElement>(".og-equation-card");
    const saCard = host.querySelector<HTMLElement>(".og-smartart-card");
    const embCard = host.querySelector<HTMLElement>(".og-embedded-card");
    expect(eqCard).not.toBeNull();
    expect(saCard).not.toBeNull();
    expect(embCard).not.toBeNull();

    eqCard?.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
    expect(onEquationEdit).toHaveBeenCalledTimes(1);
    eqCard?.querySelector<HTMLButtonElement>(".og-rich-del")?.click();
    expect(onEquationDelete).toHaveBeenCalledWith("eq1");

    saCard?.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
    expect(onSmartArtEdit).toHaveBeenCalledTimes(1);

    embCard?.dispatchEvent(new MouseEvent("dblclick", { bubbles: true }));
    expect(onEmbeddedOpen).toHaveBeenCalledWith("emb1");
    embCard?.querySelector<HTMLButtonElement>(".og-embedded-sync")?.click();
    expect(onEmbeddedSync).toHaveBeenCalledWith("emb1");
  });
});
