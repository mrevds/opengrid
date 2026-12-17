import { describe, expect, it } from "vitest";
import { FORMULA_CATEGORIES, getFormulaDescription } from "./FormulaCatalog";
import { hasFormulaSignature, parseSignatureParams } from "./FormulaSignatures";

describe("FormulaCatalog integrity", () => {
  it("has a signature in FormulaSignatures.ts for every catalog function", () => {
    const missing: string[] = [];
    for (const cat of FORMULA_CATEGORIES) {
      expect(cat.items.length).toBeGreaterThan(0);
      for (const item of cat.items) {
        if (!hasFormulaSignature(item.name)) {
          missing.push(`${cat.id}:${item.name}`);
        }
      }
    }
    expect(missing).toEqual([]);
  });

  it("provides descriptions for catalog entries and parses parameters", () => {
    expect(getFormulaDescription("SUM")).toContain("Sum");
    expect(getFormulaDescription("ALLOCATE")).toContain("Allocate");
    expect(getFormulaDescription("СУММАПРОПИСЬЮ")).toBe("");
    expect(parseSignatureParams("PMT(rate, nper, pv, [fv], [type])")).toEqual([
      "rate",
      "nper",
      "pv",
      "[fv]",
      "[type]"
    ]);
    expect(parseSignatureParams("TODAY()")).toEqual([]);
  });
});
