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

  it("maps a 403 origin_not_allowed to the allowed-origins message", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(
          JSON.stringify({ error: { code: "origin_not_allowed", message: "Origin not allowed." } }),
          { status: 403, headers: { "Content-Type": "application/json" } }
        )
      )
    );
    const client = createClient("https://api.lan");
    await expect(client.send("POST", "/api/scan")).rejects.toMatchObject({
      name: "ApiError",
      status: 403,
      code: "origin_not_allowed",
      message: FORBIDDEN_ORIGIN_MESSAGE,
    });
  });

  it("keeps the server message for 403 forbidden and 401 unauthenticated", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValueOnce(
          new Response(JSON.stringify({ error: { code: "forbidden", message: "Admins only" } }), {
            status: 403,
            headers: { "Content-Type": "application/json" },
          })
        )
        .mockResolvedValueOnce(
          new Response(
            JSON.stringify({ error: { code: "unauthenticated", message: "Unknown username or PIN" } }),
            { status: 401, headers: { "Content-Type": "application/json" } }
          )
        )
    );
    const client = createClient("https://api.lan");
    await expect(client.send("POST", "/api/scan")).rejects.toMatchObject({
      status: 403,
      code: "forbidden",
      message: "Admins only",
    });
    await expect(client.send("POST", "/api/session", {})).rejects.toMatchObject({
      status: 401,
      code: "unauthenticated",
      message: "Unknown username or PIN",
    });
  });

  it("sends credentials on GET and on send", async () => {
    const fetchMock = vi.fn().mockImplementation(() =>
      Promise.resolve(
        new Response("{}", { status: 200, headers: { "Content-Type": "application/json" } })
      )
    );
    vi.stubGlobal("fetch", fetchMock);
    const client = createClient("https://api.lan");
    await client.get("/api/session");
    await client.send("POST", "/api/session", { username: "bob", pin: "1234" });
    expect(fetchMock.mock.calls[0][1]).toMatchObject({ credentials: "include" });
    expect(fetchMock.mock.calls[1][1]).toMatchObject({ credentials: "include" });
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
