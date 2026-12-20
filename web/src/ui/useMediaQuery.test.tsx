import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { stubViewport } from "../test/viewport";
import { useMediaQuery } from "./useMediaQuery";

describe("useMediaQuery", () => {
  it("returns the initial match synchronously", () => {
    stubViewport(true);
    const { result } = renderHook(() => useMediaQuery("(max-width: 760px)"));
    expect(result.current).toBe(true);
  });

  it("updates on change", () => {
    const vp = stubViewport(false);
    const { result } = renderHook(() => useMediaQuery("(max-width: 760px)"));
    expect(result.current).toBe(false);
    vp.setMobile(true);
    expect(result.current).toBe(true);
  });
});
