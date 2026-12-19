export class ApiError extends Error {
  status: number;
  code: string;
  data?: Record<string, unknown>;

  constructor(status: number, code: string, message: string, data?: Record<string, unknown>) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.data = data;
  }
}

export type QueryParams = Record<string, unknown>;

export interface ApiClient {
  base: string;
  get<T>(path: string, q?: QueryParams): Promise<T>;
  send<T>(
    method: "POST" | "PUT" | "PATCH" | "DELETE",
    path: string,
    body?: unknown,
    q?: QueryParams
  ): Promise<T>;
  url(path: string, q?: QueryParams): string;
}

function buildQuery(q?: QueryParams): string {
  if (!q) return "";
  const params = new URLSearchParams();
  for (const [key, val] of Object.entries(q)) {
    if (val === undefined || val === null || val === "") continue;
    if (Array.isArray(val)) {
      if (val.length === 0) continue;
      params.set(key, val.join(","));
    } else {
      params.set(key, String(val));
    }
  }
  const qs = params.toString();
  return qs ? `?${qs}` : "";
}

// Only the CORS refusal (code "origin_not_allowed") gets this copy. A 403
// "forbidden" is a role refusal and a 401 means logged out; both keep the
// server's own message.
export const FORBIDDEN_ORIGIN_MESSAGE =
  "This address isn't in the allowed web origins. Add it in Settings → Access, or set CORS_ORIGINS.";

async function parseResponse<T>(res: Response): Promise<T> {
  if (res.status === 204) {
    return undefined as T;
  }
  const contentType = res.headers.get("Content-Type") ?? "";
  const isJSON = contentType.toLowerCase().includes("application/json");
  let payload: unknown = null;
  let jsonValid = false;
  if (isJSON) {
    try {
      payload = await res.json();
      jsonValid = true;
    } catch {
      jsonValid = false;
    }
  }
  if (!res.ok) {
    const fallbackMsg = res.statusText || `HTTP ${res.status}`;
    if (jsonValid && payload && typeof payload === "object" && "error" in payload) {
      const record = payload as Record<string, unknown>;
      const errObj = record.error;
      if (errObj && typeof errObj === "object") {
        const errRec = errObj as Record<string, unknown>;
        const code = typeof errRec.code === "string" && errRec.code ? errRec.code : "error";
        const message =
          res.status === 403 && code === "origin_not_allowed"
            ? FORBIDDEN_ORIGIN_MESSAGE
            : typeof errRec.message === "string" && errRec.message
              ? errRec.message
              : fallbackMsg;
        throw new ApiError(res.status, code, message, record);
      }
    }
    throw new ApiError(res.status, "http_error", fallbackMsg);
  }
  if (!isJSON || !jsonValid) {
    throw new Error("Server did not return valid JSON");
  }
  return payload as T;
}

export function createClient(base: string): ApiClient {
  const cleanBase = base.replace(/\/+$/, "");

  const url = (path: string, q?: QueryParams): string => {
    const cleanPath = path.startsWith("/") ? path : `/${path}`;
    return `${cleanBase}${cleanPath}${buildQuery(q)}`;
  };

  const get = async <T,>(path: string, q?: QueryParams): Promise<T> => {
    const res = await fetch(url(path, q), {
      method: "GET",
      credentials: "include",
      headers: { Accept: "application/json" },
    });
    return parseResponse<T>(res);
  };

  const send = async <T,>(
    method: "POST" | "PUT" | "PATCH" | "DELETE",
    path: string,
    body?: unknown,
    q?: QueryParams
  ): Promise<T> => {
    const headers: Record<string, string> = { Accept: "application/json" };
    let encoded: string | undefined;
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
      encoded = JSON.stringify(body);
    }
    const res = await fetch(url(path, q), {
      method,
      credentials: "include",
      headers,
      body: encoded,
    });
    return parseResponse<T>(res);
  };

  return { base: cleanBase, get, send, url };
}
