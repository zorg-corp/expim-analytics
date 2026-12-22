export class ApiError extends Error {
  constructor(code, message, details) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.details = details ?? {};
  }
}

async function requestJSON(path, options = {}) {
  const response = await fetch(path, {
    ...options,
    headers: { Accept: "application/json", ...(options.headers ?? {}) },
  });
  let body = null;
  try {
    body = await response.json();
  } catch {
    body = null;
  }
  if (!response.ok) {
    const payload = body?.error ?? {};
    throw new ApiError(payload.code ?? "internal", payload.message ?? "", payload.details ?? {});
  }
  if (body === null) {
    throw new ApiError("internal", "", {});
  }
  return body;
}

export function getJSON(path) {
  return requestJSON(path);
}

export function postJSON(path, payload) {
  return requestJSON(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
}
