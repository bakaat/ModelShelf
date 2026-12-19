import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { SettingsValues } from "../../api/types";
import { SettingsForm } from "./SettingsForm";

const baseValues: SettingsValues = {
  scan_interval: "1h",
  scan_on_start: true,
  scan_workers: 2,
  preview_max_mb: 150,
  model_subdir_names: ["stl", "parts"],
  cors_origins: ["https://models.lan"],
  allow_signup: false,
};

describe("SettingsForm", () => {
  it("disables locked fields and shows 'Set by environment'", () => {
    const onChange = vi.fn();
    render(
      <SettingsForm
        value={baseValues}
        locked={{ scan_interval: true, preview_max_mb: false }}
        onChange={onChange}
      />
    );

    const intervalInput = screen.getByLabelText(/Scan interval/i);
    expect(intervalInput).toBeDisabled();
    expect(screen.getByText(/Set by environment/i)).toBeInTheDocument();

    const previewInput = screen.getByLabelText(/Preview max/i);
    expect(previewInput).not.toBeDisabled();
  });

  it("preserves comma/newline separators and numeric editing across controlled parent updates", async () => {
    let latest: SettingsValues = baseValues;
    function Harness() {
      const [val, setVal] = useState<SettingsValues>(baseValues);
      return (
        <SettingsForm
          value={val}
          locked={{}}
          onChange={(next) => {
            latest = next;
            setVal(next);
          }}
        />
      );
    }

    const user = userEvent.setup();
    render(<Harness />);

    const subdirs = screen.getByLabelText(/Generic model subfolder names/i);
    await user.type(subdirs, ", custom");
    expect(latest.model_subdir_names).toEqual(["stl", "parts", "custom"]);

    const origins = screen.getByLabelText(/Allowed CORS origins/i);
    await user.type(origins, "\nhttps://second.lan");
    expect(latest.cors_origins).toEqual(["https://models.lan", "https://second.lan"]);

    const preview = screen.getByLabelText(/Preview max/i);
    await user.clear(preview);
    await user.type(preview, "250");
    expect(latest.preview_max_mb).toBe(250);
  });
});
