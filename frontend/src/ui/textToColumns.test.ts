import { describe, expect, it } from "vitest";
import { splitPreview } from "./ExcelDialogs";

describe("splitPreview", () => {
  it("splits on several delimiters and honors qualifiers", () => {
    expect(splitPreview('a,"b,c";d', { delimiters: ",;", consecutive: false, qualifier: '"' })).toEqual(["a", "b,c", "d"]);
  });
  it("collapses consecutive delimiters", () => {
    expect(splitPreview("a   b", { delimiters: " ", consecutive: true, qualifier: '"' })).toEqual(["a", "b"]);
  });
});

import { filterCriteria } from "./FilterPopup";

describe("filterCriteria", () => {
  it("maps Excel text filters to SUMIF criteria", () => {
    expect(filterCriteria("begins", "ab")).toBe("ab*");
    expect(filterCriteria("ends", "ab")).toBe("*ab");
    expect(filterCriteria("contains", "ab")).toBe("*ab*");
    expect(filterCriteria("notcontains", "ab")).toBe("<>*ab*");
    expect(filterCriteria(">=", "5")).toBe(">=5");
  });
});
