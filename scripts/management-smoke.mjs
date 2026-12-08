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
try {
  const department = await create("/departments", {
    name: `验证部门-${suffix}`,
    parent_id: "",
  });
  await call(
    `/departments/${department}`,
    "PUT",
    { name: `已更新部门-${suffix}`, parent_id: "", version: 1 },
    204,
  );
  const user = await create("/users", {
    username: `smoke-${suffix}`,
    display_name: "验证用户",
    department_id: department,
    password: randomUUID(),
  });
  await call(
    `/users/${user}`,
    "PUT",
    {
      display_name: "已更新用户",
      department_id: department,
      active: false,
      version: 1,
    },
    204,
  );
  await call(
    `/users/${user}`,
    "PUT",
    {
      display_name: "旧版本",
      department_id: department,
      active: true,
      version: 1,
    },
    409,
  );
  assert.equal((await call(`/users/${user}`)).data.active, false);
  assert.equal((await call(`/users?q=smoke-${suffix}`)).data.total, 1);
  await call(`/departments/${department}`, "DELETE", undefined, 409, 2);
  const permissions = (await call("/permissions")).data.items;
  assert.ok(permissions.includes("iam.user.update"));
  const roleCode = `smoke-role-${suffix}`;
  const role = await create("/roles", {
    code: roleCode,
    name: "验证角色",
    permissions: ["iam.user.read"],
  });
  await call(`/roles/${role}`, "PUT", {
    code: roleCode,
    name: "已更新角色",
    permissions: ["iam.user.read", "iam.department.read"],
    version: 1,
  });
  const groupCode = `smoke-group-${suffix}`;
  const group = await create("/groups", {
    code: groupCode,
    name: "验证用户组",
    member_ids: [user],
  });
  await call(`/groups/${group}`, "PUT", {
    code: groupCode,
    name: "已更新用户组",
    member_ids: [user],
    version: 1,
  });
  const bindingInput = {
    role_id: role,
    subject_type: "group",
    subject_id: group,
    scope_kind: "department",
    department_id: department,
    expires_at: null,
  };
  const binding = await create("/role-bindings", bindingInput);
  await call(`/role-bindings/${binding}`, "PUT", {
    ...bindingInput,
    scope_kind: "department_tree",
    version: 1,
  });
  assert.equal(
    (await call(`/role-bindings/${binding}`)).data.scope_kind,
    "department_tree",
  );
  await call(`/roles/${role}`, "DELETE", undefined, 409, 2);
  await call(`/groups/${group}`, "DELETE", undefined, 409, 2);
  for (const path of [
    "/users",
    "/departments",
    "/roles",
    "/groups",
    "/role-bindings",
  ])
    await call(path);
} finally {
  const failures = [];
  for (const remove of cleanup) {
    try {
      await remove();
    } catch (error) {
      failures.push(error);
    }
  }
  await call("/auth/logout", "POST", {}, 204);
  if (failures.length)
    throw new AggregateError(failures, "Smoke record cleanup failed");
}
console.log(
  "HTTPS management smoke passed: five CRUD modules, search, versions and reference protection; test records removed.",
);
