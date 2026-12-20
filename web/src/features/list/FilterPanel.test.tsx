import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { FilterPanel } from "./FilterPanel";

function renderPanel(props: Partial<Parameters<typeof FilterPanel>[0]> = {}) {
  const onClose = vi.fn();
  const onClear = vi.fn();
  const utils = render(
    <FilterPanel open onClose={onClose} onClear={onClear} total={3} {...props}>
      <button type="button">Inside</button>
    </FilterPanel>
  );
  return { ...utils, onClose, onClear };
}

describe("FilterPanel", () => {
  it("opens as a modal named Filters", () => {
    const spy = vi.spyOn(HTMLDialogElement.prototype, "showModal");
    renderPanel();
    expect(spy).toHaveBeenCalledTimes(1);
    const dialog = screen.getByRole("dialog", { name: "Filters" });
    expect(dialog).toHaveAttribute("id", "filter-panel");
    expect(screen.getByRole("button", { name: "Inside" })).toBeInTheDocument();
    spy.mockRestore();
  });

  it("close button, Show and backdrop call onClose", async () => {
    const user = userEvent.setup();
    const { onClose } = renderPanel();
    await user.click(screen.getByRole("button", { name: "Close filters" }));
    expect(onClose).toHaveBeenCalledTimes(1);
    await user.click(screen.getByRole("button", { name: "Show 3 models" }));
    expect(onClose).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByRole("dialog"));
    expect(onClose).toHaveBeenCalledTimes(3);
    await user.click(screen.getByRole("button", { name: "Inside" }));
    expect(onClose).toHaveBeenCalledTimes(3);
  });

  it("Show label follows the total", () => {
    const { rerender } = renderPanel({ total: 1 });
    expect(screen.getByRole("button", { name: "Show 1 model" })).toBeInTheDocument();
    rerender(
      <FilterPanel open onClose={() => {}} onClear={() => {}} total={undefined}>
        <span />
      </FilterPanel>
    );
    expect(screen.getByRole("button", { name: "Show models" })).toBeInTheDocument();
  });

  it("Clear all calls onClear and not onClose", async () => {
    const user = userEvent.setup();
    const { onClose, onClear } = renderPanel();
    await user.click(screen.getByRole("button", { name: "Clear all" }));
    expect(onClear).toHaveBeenCalledTimes(1);
    expect(onClose).not.toHaveBeenCalled();
  });

  it("cancel is prevented and routed to onClose", () => {
    const { onClose } = renderPanel();
    const ev = new Event("cancel", { cancelable: true });
    screen.getByRole("dialog").dispatchEvent(ev);
    expect(ev.defaultPrevented).toBe(true);
    expect(onClose).toHaveBeenCalledTimes(1);
  });

  it("close event while still open calls onClose", () => {
    const { onClose, rerender } = renderPanel();
    (screen.getByRole("dialog") as HTMLDialogElement).close();
    expect(onClose).toHaveBeenCalledTimes(1);
    rerender(
      <FilterPanel open={false} onClose={onClose} onClear={() => {}} total={3}>
        <span />
      </FilterPanel>
    );
    const dialog = document.getElementById("filter-panel") as HTMLDialogElement;
    dialog.dispatchEvent(new Event("close"));
    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
