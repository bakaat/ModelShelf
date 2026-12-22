import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { StrictMode } from "react";
import { MemoryRouter, Route, Routes, useNavigate, type InitialEntry } from "react-router-dom";
import { describe, expect, it } from "vitest";
import { Overlay } from "../../ui/Overlay";
import { useOverlay } from "./useOverlay";

function ModelPage() {
  const overlay = useOverlay();
  return (
    <>
      <p>model page</p>
      <button type="button" onClick={() => overlay.show({ kind: "media" })}>
        Open
      </button>
      <Overlay open={overlay.target !== null} title="a.png" counter="1 / 3" onClose={overlay.close}>
        <p>content</p>
      </Overlay>
    </>
  );
}

function BrowserBack() {
  const navigate = useNavigate();
  return (
    <button type="button" onClick={() => navigate(-1)}>
      Browser back
    </button>
  );
}

function renderPage(entries: InitialEntry[] = ["/", "/models/3"]) {
  render(
    <StrictMode>
      <MemoryRouter initialEntries={entries} initialIndex={entries.length - 1}>
        <BrowserBack />
        <Routes>
          <Route path="/" element={<p>list</p>} />
          <Route path="/models/:id" element={<ModelPage />} />
        </Routes>
      </MemoryRouter>
    </StrictMode>
  );
  return userEvent.setup();
}

const dialog = () => screen.queryByRole("dialog", { name: "a.png" });
const click = (user: ReturnType<typeof userEvent.setup>, name: string) =>
  user.click(screen.getByRole("button", { name }));

async function expectClosedOnModelPage() {
  await waitFor(() => expect(dialog()).toBeNull());
  expect(screen.queryByText("content")).toBeNull();
  expect(screen.getByText("model page")).toBeInTheDocument();
}

describe("useOverlay", () => {
  it("opens, and ✕ closes it on the same page", async () => {
    const user = renderPage();
    expect(dialog()).toBeNull();
    await click(user, "Open");
    expect(dialog()).toHaveTextContent("1 / 3");
    expect(screen.getByText("content")).toBeInTheDocument();
    await click(user, "Close");
    await expectClosedOnModelPage();
  });

  it("Escape closes it", async () => {
    const user = renderPage();
    await click(user, "Open");
    fireEvent(dialog()!, new Event("cancel", { cancelable: true }));
    await expectClosedOnModelPage();
  });

  it("browser Back closes it and stays on the page", async () => {
    const user = renderPage();
    await click(user, "Open");
    await click(user, "Browser back");
    await expectClosedOnModelPage();
  });

  it("closing leaves no extra history step", async () => {
    const user = renderPage();
    await click(user, "Open");
    await click(user, "Close");
    await expectClosedOnModelPage();
    await click(user, "Browser back");
    expect(await screen.findByText("list")).toBeInTheDocument();
  });

  it("a double click on ✕ goes back only once", async () => {
    const user = renderPage();
    await click(user, "Open");
    const close = screen.getByRole("button", { name: "Close" });
    // One batch: the second click lands before the first one re-renders.
    close.click();
    close.click();
    await expectClosedOnModelPage();
  });

  it("can be opened and closed again", async () => {
    const user = renderPage();
    for (let i = 0; i < 2; i++) {
      await click(user, "Open");
      expect(dialog()).not.toBeNull();
      await click(user, "Close");
      await expectClosedOnModelPage();
    }
  });

  it("a reload never reopens it and adds no history step", async () => {
    const user = renderPage([
      "/",
      "/models/3",
      { pathname: "/models/3", state: { overlay: { kind: "media" } } },
    ]);
    await expectClosedOnModelPage();
    await click(user, "Browser back");
    expect(await screen.findByText("list")).toBeInTheDocument();
  });
});
