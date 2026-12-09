import { describe, expect, it } from "vitest";
import { cellToA1, colToName, normalizeRange, parseA1 } from "./coords";

describe("grid coords", () => {
  it("converts column indices to Excel names", () => {
    expect(colToName(0)).toBe("A");
    expect(colToName(25)).toBe("Z");
    expect(colToName(26)).toBe("AA");
    expect(colToName(16383)).toBe("XFD");
  });

  it("parses A1 addresses and validates bounds", () => {
    expect(parseA1("a1")).toEqual({ r: 0, c: 0 });
    expect(parseA1("XFD1048576")).toEqual({ r: 1_048_575, c: 16_383 });
    expect(parseA1("XFE1")).toBeNull();
    expect(parseA1("A0")).toBeNull();
    expect(cellToA1(4, 1)).toBe("B5");
  });

  it("normalizes inverted ranges", () => {
    expect(normalizeRange({ r1: 5, c1: 4, r2: 1, c2: 2 })).toEqual({
      r1: 1,
      c1: 2,
      r2: 5,
      c2: 4
    });
  });
});
