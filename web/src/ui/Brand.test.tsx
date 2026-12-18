import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { describe, expect, it } from "vitest";
import pkg from "../../package.json";
import { AppFooter, Brand } from "./Brand";

describe("Brand", () => {
  it("links home with the name in two colours", () => {
    render(
      <MemoryRouter>
        <Brand />
      </MemoryRouter>,
    );
    const link = screen.getByRole("link", { name: "Model Shelf" });
    expect(link).toHaveAttribute("href", "/");
    expect(screen.getByText("Shelf")).toHaveClass("brand-accent");
  });
});

describe("AppFooter", () => {
  it("shows the mark, the version and the build date", () => {
    render(<AppFooter />);
    const footer = screen.getByRole("contentinfo");
    expect(footer).toHaveTextContent(`v${pkg.version}`);
    expect(footer.querySelector("time")?.getAttribute("datetime")).toMatch(/^\d{4}-\d{2}-\d{2}$/);
    expect(footer.querySelector('img[src="/logo.svg"]')).not.toBeNull();
  });
});
