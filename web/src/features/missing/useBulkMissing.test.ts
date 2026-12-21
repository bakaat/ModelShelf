import { describe, expect, it } from "vitest";
import { runBulk } from "./useBulkMissing";

describe("runBulk", () => {
  it("calls ids in order, one at a time", async () => {
    const order: string[] = [];
    const call = (id: number) => {
      order.push(`start ${id}`);
      return Promise.resolve().then(() => {
        order.push(`end ${id}`);
      });
    };
    const progress: Array<[number, number]> = [];
    const r = await runBulk([1, 2, 3], call, (d, t) => progress.push([d, t]));
    expect(order).toEqual(["start 1", "end 1", "start 2", "end 2", "start 3", "end 3"]);
    expect(progress).toEqual([
      [0, 3],
      [1, 3],
      [2, 3],
      [3, 3],
    ]);
    expect(r).toEqual({ succeeded: [1, 2, 3], failed: [], firstError: null });
  });

  it("continues after a failure", async () => {
    const call = (id: number) =>
      id === 2 ? Promise.reject(new Error("Model is not missing")) : Promise.resolve();
    const r = await runBulk([1, 2, 3], call, () => {});
    expect(r).toEqual({ succeeded: [1, 3], failed: [2], firstError: "Model is not missing" });
  });

  it("keeps the first error message only", async () => {
    const call = (id: number) => Promise.reject(new Error(`boom ${id}`));
    expect((await runBulk([4, 5], call, () => {})).firstError).toBe("boom 4");
  });

  it("uses a generic message for a non-Error rejection", async () => {
    const call = () => Promise.reject("nope");
    expect((await runBulk([1], call, () => {})).firstError).toBe("Request failed");
  });
});
