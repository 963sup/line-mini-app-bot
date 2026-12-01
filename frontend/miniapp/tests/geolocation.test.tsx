import React from "react";
import { test } from "node:test";
import assert from "node:assert/strict";
import { act } from "react";
import { attendanceLaunchToken } from "../src/business/attendance/launchToken";
import { GeolocationTest as Geo } from "../src/diagnostics/geolocation-test/GeolocationTest";
import { AttendanceApprovalsView as Review } from "../src/business/attendance/approvals/AttendanceApprovalsView";
import { locate } from "../src/shared/location/position";
import { launch, record, flush, fixture, position } from "./workflow_fixture";
test("geolocation abort, permission failure, invalid coordinates and synchronous callback clean watchers", async () => {
  let ok: PositionCallback = () => {},
    fail: PositionErrorCallback | null = null,
    cleared = 0;
  Object.defineProperty(navigator, "geolocation", {
    configurable: true,
    value: {
      watchPosition(success: PositionCallback, error: PositionErrorCallback) {
        ok = success;
        fail = error;
        return 7;
      },
      clearWatch() {
        cleared++;
      },
    },
  });
  const c = new AbortController(),
    pending = locate(c.signal);
  c.abort();
  await assert.rejects(pending, { name: "AbortError" });
  assert.equal(cleared, 1);
  ok(position);
  const denied = locate(new AbortController().signal);
  fail!({ code: 1 } as GeolocationPositionError);
  await assert.rejects(denied, /權限/);
  assert.equal(cleared, 2);
  const invalid = locate(new AbortController().signal);
  ok({ ...position, coords: { ...position.coords, latitude: 100 } });
  await assert.rejects(invalid, /無效/);
  Object.defineProperty(navigator, "geolocation", {
    configurable: true,
    value: {
      watchPosition(success: PositionCallback) {
        success(position);
        return 8;
      },
      clearWatch() {
        cleared++;
      },
    },
  });
  await locate(new AbortController().signal);
  assert.equal(cleared, 4);
  assert.equal(attendanceLaunchToken("?request=" + launch, "https://example.test", "launch"), "");
  assert.equal(
    attendanceLaunchToken(
      "?liff.state=" + encodeURIComponent("?launch=" + launch),
      "https://example.test",
      "launch",
    ),
    launch,
  );
});

test("diagnostic location renders only validated coordinates and retains the last success after failure", async () => {
  const f = await fixture(<Geo />, "", async (r, next) => {
    if (!r.url.endsWith("/api/location/validate")) return next(r);
    assert.equal(r.credentials, "omit");
    return Response.json({ valid: true, receivedAt: new Date().toISOString() });
  });
  try {
    assert.equal(f.watchers.length, 0);
    await f.click("locate");
    await act(async () => {
      f.watchers[0].ok(position);
      await flush();
    });
    assert.equal(f.node("latitude").textContent, "25");
    assert.equal(f.node<HTMLDListElement>("result").hidden, false);
    await f.click("locate");
    await act(async () => {
      f.watchers[1].fail!({ code: 1 } as GeolocationPositionError);
      await flush();
    });
    assert.equal(f.node("latitude").textContent, "25");
    assert.match(f.node("captured").textContent!, /上次取得/);
    assert.equal(f.watchers[1].cleared, true);
  } finally {
    await f.dispose();
  }
});

for (const newRecord of [true, false])
  test(`review compares a proposed shift with ${newRecord ? "no original shift" : "the original shift"}`, async () => {
    const f = await fixture(<Review />, "", async (request, next) =>
      request.url.endsWith("/review")
        ? Response.json({
            newRecord,
            before: newRecord ? null : record,
            status: "pending",
            start: record.ClockInAt,
            end: record.ClockOutAt,
            restConfirmed: false,
            applicantName: "員工甲",
            reason: "班次異動",
          })
        : next(request),
    );
    try {
      await f.input("correction-id", "c1");
      await f.click("review-correction");
      const [original, proposed] = f.node("review-details").querySelectorAll('[data-slot="item"]');
      assert.match(original.textContent!, newRecord ? /無原班次/ : /上班：.+下班：/);
      assert.match(proposed.textContent!, /申報班次.*休息完整確認：否/);
      assert.match(f.node("review-details").textContent!, /申請原因：班次異動/);
    } finally {
      await f.dispose();
    }
  });
