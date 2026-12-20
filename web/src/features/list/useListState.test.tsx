import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { MemoryRouter, useLocation } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { useListState } from "./useListState";

function setup(initial: string) {
  const wrapper = ({ children }: { children: ReactNode }) => (
    <MemoryRouter initialEntries={[initial]}>{children}</MemoryRouter>
  );
  return renderHook(() => ({ list: useListState(), location: useLocation() }), { wrapper });
}

describe("useListState", () => {
  it("set forwards replace and state", () => {
    const { result } = setup("/");
    act(() => result.current.list.set({ tags: ["a"] }, { replace: true, state: { filtersOpen: true } }));
    expect(result.current.location.search).toContain("tags=a");
    expect(result.current.location.state).toEqual({ filtersOpen: true });
  });

  it("clear forwards state", () => {
    const { result } = setup("/?tags=a");
    act(() => result.current.list.clear({ replace: true, state: { filtersOpen: true } }));
    expect(result.current.location.search).toBe("");
    expect(result.current.location.state).toEqual({ filtersOpen: true });
  });
});
