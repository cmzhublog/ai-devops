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
    req.on("timeout", () => req.destroy(new Error("Schedule smoke timed out")));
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
let schedule = "",
  version = 1,
  primaryError;
try {
  const accounts = (await call("/cloud/accounts")).data.items;
  const existing = (await call("/cloud/schedules")).data.items;
  const candidates = accounts.flatMap((account) =>
    ["ecs", "rds"].map((type) => ({ account, type })),
  );
  const candidate = candidates.find(
    ({ account, type }) =>
      !existing.some(
        (plan) => plan.account_id === account.id && plan.type_code === type,
      ),
  );
  if (!candidate)
    console.log(
      "Schedule CRUD smoke skipped: no existing account/type without a configured plan; HTTPS list checks passed.",
    );
  else {
    const input = {
      name: "定时测试-" + randomUUID().slice(0, 8),
      account_id: candidate.account.id,
      type_code: candidate.type,
      cron_expression: "0 2 * * *",
      timezone: "Asia/Shanghai",
      enabled: false,
    };
    const bad = (
      await call(
        "/cloud/schedules",
        "POST",
        { ...input, cron_expression: "0 * * * * *" },
        400,
      )
    ).data;
    assert.ok(bad.field_errors.cron_expression);
    schedule = (await call("/cloud/schedules", "POST", input, 201)).data.id;
    const list = (await call("/cloud/schedules")).data.items;
    const row = list.find((plan) => plan.id === schedule);
    assert.equal(row.enabled, false);
    assert.equal(row.next_run_at, null);
    assert.equal(row.timezone, "Asia/Shanghai");
    assert.equal(
      (await call("/cloud/schedules/" + schedule + "/runs")).data.items.length,
      0,
    );
    await call(
      "/cloud/schedules/" + schedule,
      "PUT",
      { ...input, version, cron_expression: "*/15 * * * *" },
      200,
    );
    version = 2;
    await call(
      "/cloud/schedules/" + schedule,
      "PUT",
      { ...input, version: 1 },
      409,
    );
    await call(
      "/cloud/schedules/" + schedule,
      "DELETE",
      undefined,
      204,
      version,
    );
    schedule = "";
    console.log(
      "HTTPS schedule smoke passed: cron guidance, paused create, list, history, edit, version conflict and delete; no sync job or cloud request started.",
    );
  }
} catch (error) {
  primaryError = error;
} finally {
  const failures = primaryError ? [primaryError] : [];
  if (schedule) {
    try {
      await call(
        "/cloud/schedules/" + schedule,
        "DELETE",
        undefined,
        204,
        version,
      );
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
    throw new AggregateError(failures, "Schedule smoke failed");
}
