import { readFileSync } from "node:fs";
import https from "node:https";
import assert from "node:assert/strict";

const origin = process.env.SMOKE_ORIGIN ?? "https://localhost:5173";
const ca = readFileSync(new URL("../.local/certs/ca.crt", import.meta.url));
const password = readFileSync(
  new URL("../.local/admin-password", import.meta.url),
  "utf8",
).trim();
let cookie = "";
let csrf = "";

function call(path, method = "GET", input, includeCSRF = true) {
  return new Promise((resolve, reject) => {
    const body = input === undefined ? "" : JSON.stringify(input);
    const request = https.request(
      `${origin}${path}`,
      {
        ca,
        method,
        timeout: 15000,
        headers: {
          Origin: origin,
          ...(cookie ? { Cookie: cookie } : {}),
          ...(method === "POST"
            ? {
                "Content-Type": "application/json",
                "X-Requested-With": "ai-devops",
                ...(includeCSRF ? { "X-CSRF-Token": csrf } : {}),
              }
            : {}),
        },
      },
      (response) => {
        let data = "";
        response.setEncoding("utf8");
        response.on("data", (part) => {
          data += part;
        });
        response.on("end", () =>
          resolve({
            status: response.statusCode,
            headers: response.headers,
            body: data,
          }),
        );
      },
    );
    request.on("error", reject);
    request.on("timeout", () =>
      request.destroy(new Error("HTTPS smoke request timed out")),
    );
    request.end(body);
  });
}

const html = await call("/");
assert.equal(html.status, 200);
assert.ok(html.body.includes('id="app"'));
assert.equal((await call("/api/v1/health")).status, 200);
const login = await call("/api/v1/auth/login", "POST", {
  username: "admin",
  password,
});
assert.equal(login.status, 200);
cookie = login.headers["set-cookie"]?.[0]?.split(";")[0] ?? "";
csrf = JSON.parse(login.body).csrf_token;
assert.ok(cookie && csrf);
assert.equal((await call("/api/v1/me")).status, 200);
assert.equal((await call("/api/v1/users")).status, 200);
assert.equal((await call("/api/v1/departments")).status, 200);
for (const path of [
  "asset-types",
  "assets",
  "asset-groups",
  "asset-relation-types",
  "ip-addresses",
  "projects",
  "workflow-templates",
  "requests",
  "notifications",
  "cloud/accounts",
  "cloud/jobs",
  "cloud/schedules",
  "directory/status",
  "audit-events",
])
  assert.equal((await call("/api/v1/" + path)).status, 200);
assert.equal(
  (await call("/api/v1/auth/logout", "POST", {}, false)).status,
  403,
);
assert.equal((await call("/api/v1/auth/logout", "POST", {})).status, 204);
assert.equal((await call("/api/v1/me")).status, 401);
console.log(
  "HTTPS smoke passed: frontend, verified proxy, login, scoped lists, CSRF and logout.",
);
