import { beforeEach, describe, expect, it } from "vitest";
import { loadView, saveView } from "./savedView";

describe("savedView", () => {
  beforeEach(() => window.localStorage.clear());

  it("round-trips per user", () => {
    saveView(2, { sort: "name", view: "table", tags: ["a"], printed: true, printed_by: "me" });
    expect(loadView(2)).toEqual({
      sort: "name",
      view: "table",
      tags: ["a"],
      printed: true,
      printed_by: "me",
    });
    expect(loadView(3)).toBeNull();
    expect(window.localStorage.getItem("modelshelf.listState.2")).not.toBeNull();
  });

  it("returns null for bad JSON or non-objects", () => {
    window.localStorage.setItem("modelshelf.listState.2", "{nope");
    expect(loadView(2)).toBeNull();
    window.localStorage.setItem("modelshelf.listState.2", "[1]");
    expect(loadView(2)).toBeNull();
  });

  it("ignores a malformed tags field", () => {
    window.localStorage.setItem("modelshelf.listState.2", JSON.stringify({ sort: "name", tags: "x" }));
    expect(loadView(2)).toEqual({ sort: "name" });
  });
});
