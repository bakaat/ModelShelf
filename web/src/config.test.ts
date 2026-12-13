import { beforeEach, describe, expect, it } from "vitest";
import { SERVER_KEY, clearApiBase, resolveApiBase, saveApiBase } from "./config";

describe("config API base resolution", () => {
  beforeEach(() => {
    window.localStorage.clear();
    delete window.__CONFIG__;
  });

  it("prefers window.__CONFIG__.apiUrl over localStorage", () => {
    window.__CONFIG__ = { apiUrl: "https://api.lan/" };
    window.localStorage.setItem(SERVER_KEY, "https://other.lan");
    expect(resolveApiBase(window)).toBe("https://api.lan");
  });

  it("falls back to localStorage when __CONFIG__.apiUrl is empty and strips trailing slash", () => {
    window.__CONFIG__ = { apiUrl: "" };
    window.localStorage.setItem(SERVER_KEY, "https://x/");
    expect(resolveApiBase(window)).toBe("https://x");
  });

  it("returns empty string (same origin) when nothing is configured", () => {
    expect(resolveApiBase(window)).toBe("");
  });

  it("normalizes and saves http(s) URLs, rejecting other schemes", () => {
    saveApiBase("  https://models.lan/// ");
    expect(window.localStorage.getItem(SERVER_KEY)).toBe("https://models.lan");
    expect(() => saveApiBase("ftp://x")).toThrow();
    expect(() => saveApiBase("javascript:alert(1)")).toThrow();
    expect(() => saveApiBase("https://models.lan?foo=1")).toThrow();
    expect(() => saveApiBase("https://models.lan#frag")).toThrow();
    expect(() => saveApiBase("https://user:pass@models.lan")).toThrow();
    expect(() => saveApiBase("not a url")).toThrow();
    clearApiBase();
    expect(window.localStorage.getItem(SERVER_KEY)).toBeNull();
  });

  it("returns null when __CONFIG__.apiUrl or localStorage holds an invalid or unsafe URL", () => {
    window.__CONFIG__ = { apiUrl: "javascript:alert(1)//" };
    expect(resolveApiBase(window)).toBeNull();

    delete window.__CONFIG__;
    window.localStorage.setItem(SERVER_KEY, "data:text/html,hi");
    expect(resolveApiBase(window)).toBeNull();

    window.localStorage.setItem(SERVER_KEY, "https://api.lan?bad=1");
    expect(resolveApiBase(window)).toBeNull();
  });
});
