(() => {
  "use strict";
  const key = "sovereign_token";

  // Only the game and bug-report client participate in the legacy migration.
  // Never patch Storage, fetch, or unrelated browser requests.
  function setToken(value) {
    if (value) localStorage.setItem(key, value);
    else localStorage.removeItem(key);
    localStorage.removeItem("token");
  }

  function getToken() {
    const current = localStorage.getItem(key);
    const legacy = localStorage.getItem("token");
    if (legacy) setToken(current || legacy);
    return current || legacy || "";
  }

  function normalizePayload(data) {
    if (Array.isArray(data?.logs)) {
      data.logs = data.logs.map(entry => ({ ...entry, msg: entry.message ?? entry.msg ?? "" }));
    }
    const event = data?.sector?.event;
    if (event) {
      event.name = event.title || event.name || event.kind || "Active event";
      event.effect = [
        event.description || event.effect,
        event.commodity && `Commodity: ${event.commodity}`,
        event.price_percent != null && `Price effect: ${event.price_percent}%`,
      ].filter(Boolean).join("\n");
    }
    return data;
  }

  async function request(path, options = {}, token = getToken()) {
    if (!path.startsWith("/api/")) throw new Error("Invalid API path.");
    const headers = new Headers();
    if (token) headers.set("Authorization", `Bearer ${token}`);
    let body = options.body;
    if (options.json !== undefined) {
      headers.set("Content-Type", "application/json");
      body = JSON.stringify(options.json);
    }
    const res = await fetch(path, {
      method: options.method || "GET", headers, body,
      mode: "same-origin", redirect: "error", cache: "no-store", signal: options.signal,
    });
    if (res.ok && options.download) return res.blob();
    const isJSON = res.headers.get("content-type")?.includes("application/json");
    const data = isJSON ? await res.json() : null;
    if (!res.ok || !isJSON) {
      const err = new Error(data?.message || data?.error || `Request failed (HTTP ${res.status}).`);
      err.status = res.status;
      err.data = data;
      throw err;
    }
    return normalizePayload(data);
  }

  window.SCClient = Object.freeze({ getToken, setToken, request });
})();
