import { readFileSync } from "node:fs";
import https from "node:https";
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";

const origin = process.env.SMOKE_ORIGIN ?? "https://localhost:9443";
const ca = readFileSync(new URL("../.local/certs/ca.crt", import.meta.url));
const password = readFileSync(
  new URL("../.local/admin-password", import.meta.url),
  "utf8",
).trim();
let cookie = "";
let csrf = "";
async function call(path, method = "GET", input, expected = 200, version) {
  const result = await new Promise((resolve, reject) => {
    const request = https.request(
      `${origin}/api/v1${path}`,
      {
        ca,
        method,
        timeout: 15000,
        headers: {
          Origin: origin,
          Cookie: cookie,
          "Content-Length": Buffer.byteLength(
            input === undefined ? "" : JSON.stringify(input),
          ),
          "Content-Type": "application/json",
          "X-Requested-With": "ai-devops",
          "X-CSRF-Token": csrf,
          ...(version ? { "If-Match": String(version) } : {}),
        },
      },
      (response) => {
        let body = "";
        response.setEncoding("utf8");
        response.on("data", (part) => {
          body += part;
        });
        response.on("end", () =>
          resolve({
            status: response.statusCode,
            headers: response.headers,
            body,
          }),
        );
      },
    );
    request.on("error", reject);
    request.on("timeout", () =>
      request.destroy(new Error("Management smoke timed out")),
    );
    request.end(input === undefined ? "" : JSON.stringify(input));
  });
  assert.equal(result.status, expected, `${method} ${path}: unexpected status`);
  return { ...result, data: result.body ? JSON.parse(result.body) : undefined };
}
const login = await call("/auth/login", "POST", {
  username: "admin",
  password,
});
cookie = login.headers["set-cookie"]?.[0]?.split(";")[0] ?? "";
csrf = login.data.csrf_token;
assert.ok(cookie && csrf);
const suffix = randomUUID().slice(0, 8);
const cleanup = [];
// Only records created by this run are changed. Read latest versions for cleanup.
async function create(path, input) {
  const { data } = await call(path, "POST", input, 201);
  cleanup.unshift(async () => {
    const record = (await call(`${path}/${data.id}`)).data;
    await call(`${path}/${data.id}`, "DELETE", undefined, 204, record.version);
    await call(`${path}/${data.id}`, "GET", undefined, 404);
  });
  return data.id;
}
let primaryFailure;
try {
  const me = (await call("/me")).data.user;
  const id = await create("/assets", {
    code: "smoke-asset-" + suffix,
    name: "HTTPS 资产验证",
    type_version_id: "00000000-0000-4001-8000-000000000003",
    department_id: me.department_id,
    project_id: "",
    environment: "development",
    status: "registered",
    description: "",
    metadata: {},
    attributes: { serial_number: "serial-" + suffix },
    reason: "HTTPS smoke",
  });
  // Asset deletion uses an explicit reason as well as the version precondition.
  cleanup.shift();
  cleanup.unshift(async () => {
    const row = (await call("/assets/" + id)).data;
    if (row.deleted_at === null)
      await call(
        "/assets/" + id,
        "DELETE",
        { reason: "smoke cleanup", version: row.version },
        204,
        row.version,
      );
  });
  const input = {
    code: "smoke-asset-" + suffix,
    name: "已更新验证资产",
    type_version_id: "00000000-0000-4001-8000-000000000003",
    department_id: me.department_id,
    project_id: "",
    environment: "development",
    status: "in_use",
    description: "",
    metadata: { business_owner: "smoke" },
    attributes: { serial_number: "serial-" + suffix },
    reason: "验证编辑",
    version: 1,
  };
  await call("/assets/" + id, "PUT", input);
  assert.equal((await call("/assets/" + id + "/history")).data.items.length, 2);
  const ip = await create("/ip-addresses", {
    network_space: "smoke-" + suffix,
    address: "192.0.2.10",
    department_id: me.department_id,
    asset_id: "",
    purpose: "smoke",
  });
  cleanup.shift();
  cleanup.unshift(async () => {
    const row = (await call("/ip-addresses")).data.items.find(
      (item) => item.id === ip,
    );
    if (row)
      await call("/ip-addresses/" + ip, "DELETE", undefined, 204, row.version);
  });
  await call("/ip-addresses/" + ip, "PUT", {
    network_space: "smoke-" + suffix,
    address: "192.0.2.10",
    department_id: me.department_id,
    asset_id: "",
    purpose: "updated smoke",
    version: 1,
  });
  await call(
    "/assets/" + id,
    "DELETE",
    { reason: "验证回收站", version: 2 },
    204,
    2,
  );
  await call(
    "/assets/" + id + "/restore",
    "POST",
    { reason: "验证恢复", version: 3 },
    204,
  );
  assert.equal((await call("/assets/" + id)).data.version, 4);
} catch (error) {
  primaryFailure = error;
} finally {
  const failures = primaryFailure ? [primaryFailure] : [];
  for (const remove of cleanup) {
    try {
      await remove();
    } catch (error) {
      failures.push(error);
    }
  }
  try {
    await call("/auth/logout", "POST", {}, 204);
  } catch (error) {
    failures.push(error);
  }
  if (failures.length)
    throw new AggregateError(failures, "Asset smoke cleanup failed");
}
console.log(
  "HTTPS asset smoke passed: create, update, immutable revisions, recycle/restore and IP CRUD; active test records removed.",
);
