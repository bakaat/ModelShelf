import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { PrintedPill } from "./PrintedPill";

describe("PrintedPill", () => {
  it("renders nothing when printedBy is empty", () => {
    const { container } = render(<PrintedPill printedBy={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("shows Printed pill with 'User · YYYY-MM-DD' tooltip for a single printer", () => {
    render(
      <PrintedPill
        printedBy={[{ user: "Local", printed_at: "2025-11-20T10:00:00Z" }]}
      />
    );
    const pill = screen.getByText("Printed");
    expect(pill).toHaveAttribute("title", "Local · 2025-11-20");
  });

  it("shows comma-separated user names in tooltip for multiple printers", () => {
    render(
      <PrintedPill
        printedBy={[
          { user: "Lukasz", printed_at: "2025-11-20T10:00:00Z" },
          { user: "John", printed_at: "2025-11-21T10:00:00Z" },
          { user: "Paul", printed_at: "2025-11-22T10:00:00Z" },
        ]}
      />
    );
    const pill = screen.getByText("Printed");
    expect(pill).toHaveAttribute("title", "Lukasz, John, Paul");
  });
});
