import { readFileSync } from "node:fs";
import https from "node:https";
import { randomUUID } from "node:crypto";
import assert from "node:assert/strict";
const origin = process.env.SMOKE_ORIGIN ?? "https://localhost:9443",
  ca = readFileSync(new URL("../.local/certs/ca.crt", import.meta.url));
let cookie = "",
  csrf = "";
async function call(path, method = "GET", input, expected = 200, version) {
  const result = await new Promise((resolve, reject) => {
    const body = input === undefined ? "" : JSON.stringify(input);
    const req = https.request(
      origin + "/api/v1" + path,
      {
        ca,
        method,
        timeout: 15000,
        headers: {
          Origin: origin,
          Cookie: cookie,
          "Content-Type": "application/json",
          "Content-Length": Buffer.byteLength(body),
          "X-Requested-With": "ai-devops",
          "X-CSRF-Token": csrf,
          ...(version ? { "If-Match": String(version) } : {}),
        },
      },
      (res) => {
        let text = "";
        res.setEncoding("utf8");
        res.on("data", (part) => (text += part));
        res.on("end", () =>
          resolve({
            status: res.statusCode,
            headers: res.headers,
            data: text ? JSON.parse(text) : undefined,
          }),
        );
      },
    );
    req.on("error", reject);
    req.on("timeout", () => req.destroy(new Error("Project smoke timed out")));
    req.end(body);
  });
  assert.equal(
    result.status,
    expected,
    method + " " + path + ": unexpected status",
  );
  return result;
}
const login = await call("/auth/login", "POST", {
  username: "admin",
  password: readFileSync(
    new URL("../.local/admin-password", import.meta.url),
    "utf8",
  ).trim(),
});
cookie = login.headers["set-cookie"][0].split(";")[0];
csrf = login.data.csrf_token;
const user = login.data.user,
  suffix = randomUUID().slice(0, 8);
let group = "",
  project = "",
  department = "",
  primaryError;
try {
  group = (
    await call(
      "/groups",
      "POST",
      {
        code: "project-smoke-" + suffix,
        name: "项目校验测试组",
        member_ids: [],
      },
      201,
    )
  ).data.id;
  const departments = (await call("/departments")).data.items;
  let other = departments.find((row) => row.id !== user.department_id);
  if (!other) {
    other = (
      await call(
        "/departments",
        "POST",
        { name: "项目校验测试部门-" + suffix, parent_id: "" },
        201,
      )
    ).data;
    department = other.id;
  }
  const input = {
    code: "th_project_smoke_" + suffix,
    name: "项目校验测试-" + suffix,
    department_id: other.id,
    owner_id: user.id,
    support_group_id: group,
    environment: "development",
    archived: false,
  };
  const rejected = (await call("/projects", "POST", input, 400)).data;
  assert.ok(rejected.field_errors.owner_id);
  assert.equal(rejected.field_errors.code, undefined);
  const eligible = (
    await call("/users?department_id=" + other.id + "&active_only=true")
  ).data;
  assert.ok(
    eligible.items.every((row) => row.active && row.department_id === other.id),
  );
  input.department_id = user.department_id;
  project = (await call("/projects", "POST", input, 201)).data.id;
  const duplicate = (await call("/projects", "POST", input, 409)).data;
  assert.ok(duplicate.field_errors.code);
} catch (error) {
  primaryError = error;
} finally {
  const failures = primaryError ? [primaryError] : [];
  for (const remove of [
    async () => {
      if (project)
        await call("/projects/" + project, "DELETE", undefined, 204, 1);
    },
    async () => {
      if (group) await call("/groups/" + group, "DELETE", undefined, 204, 1);
    },
    async () => {
      if (department)
        await call("/departments/" + department, "DELETE", undefined, 204, 1);
    },
    async () => {
      await call("/auth/logout", "POST", {}, 204);
    },
  ]) {
    try {
      await remove();
    } catch (error) {
      failures.push(error);
    }
  }
  if (failures.length)
    throw new AggregateError(failures, "Project smoke failed");
}
console.log(
  "HTTPS project smoke passed: precise owner error, department filtering, valid underscore code and duplicate-code guidance; fixtures removed.",
);
