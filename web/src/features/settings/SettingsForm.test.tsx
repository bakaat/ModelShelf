import { useState } from "react";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import type { SettingsValues } from "../../api/types";
import { SettingsForm, unlockedSettingsPatch } from "./SettingsForm";

const baseValues: SettingsValues = {
  scan_interval: "1h",
  scan_on_start: true,
  scan_workers: 2,
  preview_max_mb: 150,
  model_subdir_names: ["stl", "parts"],
  model_subdir_contains: [],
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

  it("edits the contains list and allows it empty", async () => {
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

    const contains = screen.getByLabelText(/Generic subfolder name contains/i);
    await user.type(contains, "support, pre_sup");
    expect(latest.model_subdir_contains).toEqual(["support", "pre_sup"]);
    await user.clear(contains);
    expect(latest.model_subdir_contains).toEqual([]);
  });

  it("disables the contains list when locked and leaves it out of the patch", () => {
    render(
      <SettingsForm value={baseValues} locked={{ model_subdir_contains: true }} onChange={vi.fn()} />
    );
    expect(screen.getByLabelText(/Generic subfolder name contains/i)).toBeDisabled();
    expect(unlockedSettingsPatch(baseValues, {})).toHaveProperty("model_subdir_contains", []);
    expect(unlockedSettingsPatch(baseValues, { model_subdir_contains: true })).not.toHaveProperty(
      "model_subdir_contains"
    );
  });

  it("hides the contains list when an older api omits it", () => {
    const { model_subdir_contains: _omit, ...older } = baseValues;
    render(<SettingsForm value={older as SettingsValues} locked={{}} onChange={vi.fn()} />);

    expect(screen.queryByLabelText(/Generic subfolder name contains/i)).not.toBeInTheDocument();
    expect(screen.getByLabelText(/Generic model subfolder names/i)).toBeInTheDocument();
    expect(unlockedSettingsPatch(older as SettingsValues, {})).not.toHaveProperty(
      "model_subdir_contains"
    );
  });
});
