import { describe, expect, it } from "vitest";
import { activeFilterChips } from "./FilterSummary";

const labels = new Map([[1, "Prints"]]);

describe("activeFilterChips", () => {
  it("lists folder, printed and tags in order", () => {
    expect(
      activeFilterChips(
        { folder: "Minis/Dragons", library: 1, printed: false, tags: ["resin", "32mm"] },
        labels
      )
    ).toEqual(["Minis/Dragons", "Not yet", "resin", "32mm"]);
  });

  it("shows the library label when only a library is selected", () => {
    expect(activeFilterChips({ library: 1 }, labels)).toEqual(["Prints"]);
    expect(activeFilterChips({ library: 7 }, labels)).toEqual(["Library #7"]);
  });

  it("adds by me to the printed chip", () => {
    expect(activeFilterChips({ printed: true, printed_by: "me" }, labels)).toEqual([
      "Printed by me",
    ]);
  });

  it("shows Missing status and ignores search, sort and present status", () => {
    expect(activeFilterChips({ status: "missing" }, labels)).toEqual(["Missing"]);
    expect(activeFilterChips({ status: "present", q: "x", sort: "name" }, labels)).toEqual([]);
  });
});
