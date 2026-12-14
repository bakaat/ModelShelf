import { afterEach, describe, expect, it, vi } from "vitest";
import { ApiError, createClient, FORBIDDEN_ORIGIN_MESSAGE } from "./client";

describe("ApiClient", () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it("builds URLs with query parameters including comma-joined arrays", () => {
    const client = createClient("https://api.lan");
    expect(
      client.url("/api/models", {
        tags: ["a", "b"],
        printed: true,
        empty: "",
        skipped: undefined,
      })
    ).toBe("https://api.lan/api/models?tags=a%2Cb&printed=true");
  });

  it("throws ApiError with code and payload on error JSON", async () => {
    const fetchMock = vi.fn().mockImplementation(() =>
      Promise.resolve(
        new Response(
          JSON.stringify({
            error: { code: "conflict", message: "Folder overlaps" },
            overlaps: { id: 2, label: "Prints" },
          }),
          { status: 409, headers: { "Content-Type": "application/json" } }
        )
      )
    );
    vi.stubGlobal("fetch", fetchMock);

    const client = createClient("https://api.lan");
    await expect(client.send("POST", "/api/libraries", { path: "prints" })).rejects.toMatchObject({
      name: "ApiError",
      status: 409,
      code: "conflict",
      message: "Folder overlaps",
    });

    try {
      await client.send("POST", "/api/libraries", { path: "prints" });
    } catch (err) {
      expect(err).toBeInstanceOf(ApiError);
      expect((err as ApiError).data).toMatchObject({ overlaps: { id: 2, label: "Prints" } });
    }
  });

  it("maps a 403 forbidden to the allowed-origins message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({ error: { code: "forbidden", message: "Origin not allowed." } }),
          { status: 403, headers: { "Content-Type": "application/json" } }
        )
      )
    );
    const client = createClient("https://api.lan");
    await expect(client.send("POST", "/api/scan")).rejects.toMatchObject({
      name: "ApiError",
      status: 403,
      code: "forbidden",
      message: FORBIDDEN_ORIGIN_MESSAGE,
    });
  });

  it("handles 204 No Content without trying to parse JSON", async () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(new Response(null, { status: 204 })));
    const client = createClient("");
    const res = await client.send<void>("DELETE", "/api/models/1/printed");
    expect(res).toBeUndefined();
  });

  it("rejects non-JSON 200 responses so Gate can detect unconfigured /api proxy", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response("<!doctype html><html></html>", {
          status: 200,
          headers: { "Content-Type": "text/html" },
        })
      )
    );
    const client = createClient("");
    await expect(client.get("/api/health")).rejects.toThrow();
  });

  it("falls back to clean ApiError on malformed or non-envelope JSON error bodies", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValueOnce(
        new Response("{bad json", {
          status: 502,
          statusText: "",
          headers: { "Content-Type": "application/json" },
        })
      ).mockResolvedValueOnce(
        new Response(JSON.stringify({ error: "bad gateway" }), {
          status: 502,
          statusText: "",
          headers: { "Content-Type": "application/json" },
        })
      )
    );
    const client = createClient("");
    await expect(client.get("/api/health")).rejects.toMatchObject({
      name: "ApiError",
      status: 502,
      code: "http_error",
      message: "HTTP 502",
    });
    await expect(client.get("/api/health")).rejects.toMatchObject({
      name: "ApiError",
      status: 502,
      code: "http_error",
      message: "HTTP 502",
    });
  });
});
