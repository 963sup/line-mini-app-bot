import React from "react";
import { test } from "node:test";
import assert from "node:assert/strict";
import { act } from "react";
import { AttendanceRecordsView as History } from "../src/business/attendance/records/AttendanceRecordsView";
import { flush, fixture } from "./workflow_fixture";
test("failed server verification cannot enable a workflow; retry and external logout work", async () => {
  let denied = true;
  const f = await fixture(
    <History />,
    "",
    async (r, next) =>
      denied && r.url.endsWith("/session") && r.method === "POST"
        ? Response.json(
            { error: { code: "unauthorized", message: "invalid token" } },
            { status: 401 },
          )
        : next(r),
    false,
  );
  try {
    assert.equal(f.node<HTMLFieldSetElement>("history-controls").disabled, true);
    assert.equal(f.node<HTMLElement>("identity").hidden, true);
    assert.match(f.node("mini-status").textContent!, /invalid token/);
    assert.equal(f.requests.filter((r) => r.url.includes("/groups/")).length, 0);
    denied = false;
    await f.click("verify");
    assert.equal(f.node<HTMLFieldSetElement>("history-controls").disabled, false);
    assert.equal(
      f.requests
        .find((r) => r.url.endsWith("/session") && r.method === "POST")!
        .headers.get("Authorization"),
      "Bearer token",
    );
    await f.click("logout");
    assert.equal(f.logout, 1);
    assert.equal(f.node<HTMLElement>("login").hidden, false);
  } finally {
    await f.dispose();
  }
});
for (const client of [false, true])
  test("failed session login control respects LINE browser context: " + client, async () => {
    const f = await fixture(
      <History />,
      "",
      async (r, next) =>
        r.url.endsWith("/session") && r.method === "POST"
          ? Response.json(
              {
                error: {
                  code: "unauthenticated",
                  message: "LINE 登入已失效，請重新登入。（LINE HTTP 400）",
                },
              },
              { status: 401 },
            )
          : next(r),
      client,
    );
    try {
      assert.match(f.node("mini-status").textContent!, /HTTP 401.*LINE HTTP 400/);
      const writes = f.requests.filter((r) => r.method !== "GET").length;
      await f.click("login");
      assert.deepEqual(f.sdkEvents, client ? [] : ["logout", "login"]);
      assert.equal(
        f.requests.filter((r) => r.method !== "GET").length,
        writes,
        "login redirect does not create another application session",
      );
    } finally {
      await f.dispose();
    }
  });

test("pagehide rejects late identity responses; BFCache restoration verifies again", async () => {
  const f = await fixture(<History />);
  try {
    let resolve!: (response: Response) => void;
    const previous = f.setHandler((r) =>
      r.url.endsWith("/session") && r.method === "POST"
        ? new Promise<Response>((done) => (resolve = done))
        : previous(r),
    );
    await f.click("verify");
    await act(async () => {
      window.dispatchEvent(new Event("pagehide"));
      await flush();
      resolve(
        Response.json({
          user: { userId: "obsolete", displayName: "Old" },
          csrfToken: "c".repeat(43),
          expiresAt: new Date(Date.now() + 1800000).toISOString(),
        }),
      );
      await flush();
    });
    assert.equal(f.node<HTMLElement>("identity").hidden, true);
    assert.equal(f.node("user-id").textContent, "");
    f.setHandler(previous);
    await act(async () => {
      window.dispatchEvent(new PageTransitionEvent("pageshow", { persisted: true }));
      await flush();
    });
    assert.equal(f.node("user-id").textContent, "u1");
  } finally {
    await f.dispose();
  }
});
