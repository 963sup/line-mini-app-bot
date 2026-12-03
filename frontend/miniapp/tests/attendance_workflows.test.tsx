import React from "react";
import { test } from "node:test";
import assert from "node:assert/strict";
import { act } from "react";
import { AttendancePunchView as Punch } from "../src/business/attendance/punch/AttendancePunchView";
import { AttendanceLeaveView as Leave } from "../src/business/attendance/leave/AttendanceLeaveView";
import { AttendanceRecordsView as History } from "../src/business/attendance/records/AttendanceRecordsView";
import { AttendanceCorrectionsView as Correction } from "../src/business/attendance/corrections/AttendanceCorrectionsView";
import { Requests as CorrectionRequests } from "../src/business/attendance/corrections/Requests";
import { AttendanceApprovalsView as Review } from "../src/business/attendance/approvals/AttendanceApprovalsView";
import { launch, record, flush, fixture, position } from "./workflow_fixture";
test("Strict Mode initializes SDK once, auto punches once, ignores duplicate callbacks and clears state on logout", async () => {
  const f = await fixture(<Punch />, "?launch=" + launch, async (r, next) => {
    if (r.url.endsWith("/punches"))
      return Response.json({ code: "new_server_action", accepted: true, message: "success" });
    const response = await next(r);
    if (r.url.endsWith("/session") && r.method === "POST") {
      const value = await response.json();
      return Response.json({ ...value, expiresAt: new Date(Date.now() + 300000).toISOString() });
    }
    return response;
  });
  try {
    assert.equal(f.init, 1);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/session/refresh")).length, 1);
    assert.equal(f.watchers.length, 1);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/launch")).length, 1);
    await act(async () => {
      f.watchers[0].ok(position);
      f.watchers[0].ok(position);
      await flush();
    });
    assert.equal(f.close, 1);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/punches")).length, 1);
    const punchRequest = f.requests.find((r) => r.url.endsWith("/punches"))!;
    assert.equal(punchRequest.credentials, "same-origin");
    assert.equal(punchRequest.headers.get("Authorization"), null);
    assert.equal(punchRequest.headers.get("X-CSRF-Token"), "c".repeat(43));
    assert.equal(f.watchers[0].cleared, true);
    assert.equal(f.node("punch-status").textContent, "success");
    const paths = f.requests.map((r) => new URL(r.url).pathname);
    assert.ok(
      paths.indexOf("/api/v1/attendance/punches/preflight") <
        paths.indexOf("/api/v1/attendance/punches"),
    );
    // A completed submission is recovered before any new location request.
    const previous = f.setHandler(async (r) =>
      r.url.endsWith("/punches/preflight")
        ? Response.json({ code: "clocked_in", accepted: true, message: "saved result" })
        : previous(r),
    );
    await f.click("punch");
    assert.equal(f.watchers.length, 1);
    assert.equal(f.node("punch-status").textContent, "saved result");
    assert.equal(f.close, 1);
    f.setHandler(async (r) =>
      r.url.endsWith("/punches/preflight")
        ? Response.json({ code: "already_in", accepted: false, message: "already clocked in" })
        : previous(r),
    );
    await f.click("punch");
    assert.equal(f.watchers.length, 1);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/punches")).length, 1);
    assert.equal(f.node("punch-status").textContent, "already clocked in");
    assert.equal(f.close, 1);
    await f.click("verify");
    assert.equal(f.watchers.length, 1);
    await f.click("logout");
    assert.equal(f.node<HTMLDListElement>("identity").hidden, true);
    assert.equal(f.logout, 0);
    assert.match(f.node("punch-status").textContent!, /清除/);
  } finally {
    await f.dispose();
  }
});

test("ambiguous punch retry preserves request ID, pagehide aborts and ignores late coordinates", async () => {
  const f = await fixture(<Punch />, "?launch=" + launch);
  try {
    const previous = f.setHandler(async (r) => {
      if (r.url.endsWith("/punches")) throw new TypeError("network");
      return previous(r);
    });
    await act(async () => {
      f.watchers[0].ok(position);
      await flush();
    });
    assert.match(f.node("punch-status").textContent!, /結果尚未確認/);
    await f.click("punch");
    assert.equal(f.requests.filter((r) => r.url.endsWith("/launch")).length, 1);
    await act(async () => {
      f.watchers[1].ok(position);
      await flush();
    });
    const bodies = await Promise.all(
      f.requests.filter((r) => r.url.endsWith("/punches")).map((r) => r.json()),
    );
    assert.equal(bodies.length, 2);
    assert.equal(bodies[0].requestId, bodies[1].requestId);
    await f.click("punch");
    await act(async () => {
      window.dispatchEvent(new Event("pagehide"));
      await flush();
    });
    assert.equal(f.watchers[2].cleared, true);
    await act(async () => {
      f.watchers[2].ok(position);
      await flush();
    });
    assert.equal(f.requests.filter((r) => r.url.endsWith("/punches")).length, 2);
  } finally {
    await f.dispose();
  }
});

test("personal history ignores legacy group filters and switches months automatically", async () => {
  let decemberReads = 0;
  const f = await fixture(<History />, "?group=g1&month=2026-11", async (r, next) => {
    const url = new URL(r.url);
    if (!url.pathname.endsWith("/records")) return next(r);
    if (url.searchParams.get("month") === "2026-12") {
      if (++decemberReads === 1) return new Response(null, { status: 503 });
      return Response.json({ items: [], nextCursor: "" });
    }
    return Response.json({
      items: [record, { ...record, RecordID: "r2", GroupID: "g2" }],
      nextCursor: "",
    });
  });
  try {
    const initial = f.requests.find((r) => new URL(r.url).pathname.endsWith("/records"))!;
    assert.equal(new URL(initial.url).searchParams.has("group"), false);
    assert.equal(new URLSearchParams(location.search).has("group"), false);
    assert.match(f.node("record-list").innerHTML, /group=g2.*record=r2/);
    assert.equal(document.getElementById("next-records"), null);
    await act(async () => {
      const input = f.node<HTMLInputElement>("history-month");
      const setter = Object.getOwnPropertyDescriptor(
        window.HTMLInputElement.prototype,
        "value",
      )!.set!;
      setter.call(input, "2026-12");
      input.dispatchEvent(new Event("input", { bubbles: true }));
      await flush();
    });
    assert.equal(new URLSearchParams(location.search).get("month"), "2026-12");
    assert.match(f.node("history").textContent!, /無法載入出勤紀錄/);
    assert.doesNotMatch(f.node("history").textContent!, /本月沒有出勤紀錄/);
    await act(async () => {
      [...f.node("history").querySelectorAll("button")]
        .find((button) => button.textContent === "重試讀取")!
        .click();
      await flush();
    });
    assert.equal(decemberReads, 2);
    assert.match(f.node("history").textContent!, /本月沒有出勤紀錄/);
    assert.equal(document.getElementById("record-list"), null);
    await f.click("logout");
    assert.equal(document.getElementById("record-list"), null);
  } finally {
    await f.dispose();
  }
});

test("group attendance restricts the record query and missing punch link", async () => {
  const group = "C" + "a".repeat(32);
  const f = await fixture(<History />, `?attendanceGroup=${group}&month=2026-11`);
  try {
    const read = f.requests.find((r) => new URL(r.url).pathname.endsWith("/records"))!;
    assert.equal(new URL(read.url).searchParams.get("group"), group);
    assert.match(f.node("history").textContent!, /本群組出勤紀錄/);
    assert.ok(
      f.node("history").querySelector(`a[href*="missing-punch?month=2026-11&group=${group}"]`),
    );
  } finally {
    await f.dispose();
  }
});

test("review controls and details clear on logout", async () => {
  const f = await fixture(<Review />);
  try {
    assert.equal(f.node<HTMLButtonElement>("approve-correction").disabled, true);
    await f.click("logout");
    assert.equal(f.node<HTMLFieldSetElement>("review-controls").disabled, true);
    assert.equal(f.node("review-details").textContent, "");
  } finally {
    await f.dispose();
  }
});

test("personal history navigates with cursors without loading a group summary", async () => {
  const f = await fixture(<History />, "?group=g1&month=2026-11", async (r, next) => {
    if (new URL(r.url).pathname.endsWith("/records"))
      return Response.json({
        items: [
          {
            ...record,
            RecordID: new URL(r.url).searchParams.get("cursor") ? "page2" : "page1",
          },
        ],
        nextCursor: new URL(r.url).searchParams.get("cursor") ? "" : "cursor2",
      });
    return next(r);
  });
  try {
    assert.match(f.node("record-list").innerHTML, /page1/);
    await f.click("next-records");
    assert.match(f.node("record-list").innerHTML, /page2/);
    assert.equal(f.node("record-page").textContent, "第 2 頁");
    await f.click("previous-records");
    assert.match(f.node("record-list").innerHTML, /page1/);
    assert.equal(
      f.requests.filter(
        (r) => r.url.includes("/monthly/summary") || r.url.includes("/attendance/groups"),
      ).length,
      0,
    );
  } finally {
    await f.dispose();
  }
});

test("correction double submit and ambiguous retry retain the original key and body", async () => {
  const f = await fixture(
    <Correction mode="missing-punch" />,
    "?group=g1&record=r1",
    async (r, next) =>
      new URL(r.url).pathname.endsWith("/records/r1")
        ? Response.json({ ...record, ClockOutAt: "0001-01-01T00:00:00Z" })
        : r.url.endsWith("/corrections")
          ? Promise.reject(new TypeError("network"))
          : next(r),
  );
  try {
    assert.equal(document.getElementById("correction-start"), null);
    await f.input("correction-end", "2026-11-01T18:00");
    await f.input("correction-reason", "Reason");
    await f.click("correction-confirm");
    const submit = () =>
      f
        .node("correction-form")
        .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
    await act(async () => {
      submit();
      submit();
      await flush();
    });
    assert.equal(f.requests.filter((r) => r.url.endsWith("/corrections")).length, 1);
    await act(async () => {
      submit();
      await flush();
    });
    let posts = f.requests.filter((r) => r.url.endsWith("/corrections"));
    assert.equal(posts.length, 2);
    assert.equal(posts[0].headers.get("Idempotency-Key"), posts[1].headers.get("Idempotency-Key"));
    assert.equal((await posts[0].clone().json()).reason, "Reason");
    assert.equal((await posts[0].clone().json()).start, new Date(record.ClockInAt).toISOString());
    await f.input("correction-reason", "Changed");
    await act(async () => {
      submit();
      await flush();
    });
    posts = f.requests.filter((r) => r.url.endsWith("/corrections"));
    assert.equal(posts.length, 3);
    assert.deepEqual(await posts[2].clone().json(), await posts[1].clone().json());
    assert.equal(posts[1].headers.get("Idempotency-Key"), posts[2].headers.get("Idempotency-Key"));
  } finally {
    await f.dispose();
  }
  // Exercise the same submission flow without an original shift.
  const missing = await fixture(
    <Correction mode="missing-punch" />,
    "?group=g1",
    async (r, next) => {
      if (new URL(r.url).pathname.endsWith("/corrections")) {
        if (r.method === "POST") return Response.json({ id: "missing1", status: "accepted" });
        return Response.json({
          items: [
            {
              id: "missing1",
              groupId: "g1",
              recordId: "correction-missing1",
              start: record.ClockInAt,
              end: record.ClockOutAt,
              reason: "整班漏卡",
              status: "rejected",
              decisionReason: "請提供出勤佐證",
            },
          ],
          nextCursor: "",
        });
      }
      return next(r);
    },
  );
  try {
    await missing.input("correction-start", "2026-11-01T09:00");
    await missing.input("correction-end", "2026-11-01T18:00");
    await missing.input("correction-reason", "整班漏卡");
    await missing.click("correction-confirm");
    await act(async () => {
      missing
        .node("correction-form")
        .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
      await flush();
    });
    const post = missing.requests.find(
      (r) => r.method === "POST" && new URL(r.url).pathname.endsWith("/corrections"),
    );
    assert.ok(post);
    const body = await post.clone().json();
    assert.equal(body.groupId, "g1");
    assert.equal("recordId" in body, false);
    assert.match(missing.node("correction-status").textContent!, /等待審核/);
    assert.match(missing.node("requests-list").textContent!, /已駁回/);
    assert.match(missing.node("requests-list").textContent!, /請提供出勤佐證/);
  } finally {
    await missing.dispose();
  }
});

test("editing review ID rejects a late proposal and prevents approval of another ID", async () => {
  let decision = "pending";
  let resolve!: (response: Response) => void;
  const f = await fixture(<Review />, "", async (r, next) =>
    r.url.endsWith("/reviewer-groups")
      ? Response.json([{ id: "g1", name: "Group" }])
      : new URL(r.url).pathname.endsWith("/corrections")
        ? Response.json({
            items: [
              {
                id: "c2",
                status: decision,
                reason: "漏下班",
                start: record.ClockInAt,
                end: record.ClockOutAt,
              },
            ],
            nextCursor: "",
          })
        : r.url.endsWith("/review")
          ? new Promise<Response>((done) => (resolve = done))
          : next(r),
  );
  try {
    const listRequest = f.requests.find(
      ({ url }) => new URL(url).searchParams.get("scope") === "review",
    );
    assert.ok(listRequest);
    assert.equal(new URL(listRequest.url).searchParams.has("group"), false);
    assert.equal(
      f.requests.some(({ url }) => url.endsWith("/reviewer-groups")),
      false,
    );
    assert.match(f.node("requests-list").textContent!, /待審核/);
    await f.input("correction-id", "c1");
    await f.click("review-correction");
    await f.input("correction-id", "c2");
    await act(async () => {
      resolve(Response.json({ reason: "obsolete" }));
      await flush();
    });
    assert.equal(f.node("review-details").textContent, "");
    assert.equal(f.node<HTMLButtonElement>("approve-correction").disabled, true);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/approve")).length, 0);
    await f.click("review-correction");
    await act(async () => {
      resolve(
        Response.json({
          id: "c2",
          reason: "漏下班",
          start: record.ClockInAt,
          end: record.ClockOutAt,
          breaks: [],
          restConfirmed: true,
          status: "pending",
          canApprove: true,
          canReject: true,
          canCancel: false,
        }),
      );
      await flush();
    });
    await f.input("rejection-reason", "請提供出勤佐證");
    const original = f.setHandler(async (r) =>
      r.url.endsWith("/reject")
        ? ((decision = "rejected"), Response.json({ status: "rejected" }))
        : original(r),
    );
    await f.click("reject-correction");
    const rejected = f.requests.find((r) => r.url.endsWith("/c2/reject"));
    assert.ok(rejected);
    assert.equal((await rejected.clone().json()).reason, "請提供出勤佐證");
    assert.match(f.node("review-status").textContent!, /已駁回/);
    assert.match(f.node("requests-list").textContent!, /已駁回/);
    assert.doesNotMatch(f.node("requests-list").textContent!, /待審核/);
    assert.equal(
      f.requests.filter((r) => new URL(r.url).pathname.endsWith("/corrections")).length,
      2,
    );
  } finally {
    await f.dispose();
  }
});

for (const { action, label, result } of [
  { action: "approve", label: "查看申請與審核", result: "已核准" },
  { action: "cancel", label: "撤回申請", result: "已撤回" },
] as const) {
  test(`a correction can ${action} only through the matching action and refreshes on success`, async () => {
    const review = action === "approve";
    let decided = false;
    const f = await fixture(review ? <Review /> : <CorrectionRequests />, "", async (r, next) => {
      const path = new URL(r.url).pathname;
      if (path.endsWith(`/c1/${action}`) && r.method === "POST") {
        decided = true;
        return Response.json({ status: review ? "approved" : "cancelled" });
      }
      if (path.endsWith("/corrections")) {
        return Response.json({
          items: [
            {
              id: "c1",
              status: decided ? (review ? "approved" : "cancelled") : "pending",
              groupId: "g1",
              canApprove: review && !decided,
              canCancel: !review && !decided,
            },
          ],
          nextCursor: "",
        });
      }
      return next(r);
    });
    try {
      if (review) assert.equal(f.node<HTMLButtonElement>("approve-correction").disabled, true);
      await act(async () => {
        const button = [...f.node("requests-list").querySelectorAll("button")].find(
          (item) => item.textContent === label,
        );
        assert.ok(button);
        button.click();
        await flush();
      });
      if (review) await f.click("approve-correction");
      const posts = f.requests.filter(
        (r) => r.method === "POST" && r.url.includes("/corrections/"),
      );
      assert.deepEqual(
        posts.map((r) => new URL(r.url).pathname),
        [`/api/v1/attendance/corrections/c1/${action}`],
      );
      assert.match(f.node("requests-list").textContent!, new RegExp(result));
      if (review) assert.equal(f.node<HTMLButtonElement>("approve-correction").disabled, true);
      else assert.doesNotMatch(f.node("requests-list").textContent!, /撤回申請/);
    } finally {
      await f.dispose();
    }
  });
}

test("own location and HTTP deadlines allow retry and reject late success", async () => {
  const originalSet = globalThis.setTimeout,
    originalClear = globalThis.clearTimeout;
  let sequence = -1;
  const timers = new Map<number, { callback: () => void; delay: number }>();
  globalThis.setTimeout = ((callback: () => void, delay: number) => {
    if (delay === 10000 || delay === 15000) {
      const id = sequence--;
      timers.set(id, { callback, delay });
      return id;
    }
    return originalSet(callback, delay);
  }) as typeof setTimeout;
  globalThis.clearTimeout = ((id: ReturnType<typeof setTimeout>) => {
    if (typeof id === "number" && id < 0) {
      timers.delete(id);
      return;
    }
    originalClear(id);
  }) as typeof clearTimeout;
  const expire = async (delay: number) => {
    const entry = [...timers.entries()].find(([, t]) => t.delay === delay);
    assert.ok(entry);
    timers.delete(entry[0]);
    await act(async () => {
      entry[1].callback();
      await flush();
    });
  };
  let resolve!: (response: Response) => void;
  const f = await fixture(<Punch />, "?launch=" + launch, async (r, next) =>
    r.url.endsWith("/punches") ? new Promise<Response>((done) => (resolve = done)) : next(r),
  );
  try {
    await expire(15000);
    assert.equal(f.watchers[0].cleared, true);
    assert.equal(f.node<HTMLButtonElement>("punch").disabled, false);
    await act(async () => {
      f.watchers[0].ok(position);
      await flush();
    });
    assert.equal(f.requests.filter((r) => r.url.endsWith("/punches")).length, 0);
    await f.click("punch");
    await act(async () => {
      f.watchers[1].ok(position);
      await flush();
    });
    await expire(10000);
    assert.match(f.node("punch-status").textContent!, /尚未確認/);
    assert.equal(f.requests.find((r) => r.url.endsWith("/punches"))!.signal.aborted, true);
    await act(async () => {
      resolve(Response.json({ code: "clocked_in", accepted: true, message: "late success" }));
      await flush();
    });
    assert.match(f.node("punch-status").textContent!, /尚未確認/);
    assert.equal(f.close, 0);
  } finally {
    await f.dispose();
    globalThis.setTimeout = originalSet;
    globalThis.clearTimeout = originalClear;
  }
});

test("review without a reported status never offers approval or rejection", async () => {
  const f = await fixture(<Review />);
  try {
    await f.input("correction-id", "c1");
    await f.click("review-correction");
    assert.match(f.node("review-details").textContent!, /狀態無法確認/);
    await f.input("rejection-reason", "查無證據");
    for (const id of ["approve-correction", "reject-correction"])
      assert.ok(f.node<HTMLButtonElement>(id).disabled);
  } finally {
    await f.dispose();
  }
});

for (const hasGroup of [true, false]) {
  test(`new-shift corrections respect the membership catalog: ${hasGroup ? "one group" : "empty"}`, async () => {
    const f = await fixture(<Correction mode="missing-punch" />, "", async (r, next) =>
      new URL(r.url).pathname === "/api/v1/groups"
        ? Response.json({
            items: hasGroup ? [{ id: "g1", groupId: "g1", name: "First group" }] : [],
            nextCursor: "",
          })
        : next(r),
    );
    try {
      assert.equal(document.getElementById("correction-group"), null);
      assert.equal(f.node<HTMLFieldSetElement>("correction-fields").disabled, !hasGroup);
      assert.equal(document.body.textContent?.includes("目前沒有可選群組"), !hasGroup);
      assert.ok(f.requests.some((r) => new URL(r.url).pathname === "/api/v1/groups"));
      assert.equal(
        f.requests.some((r) => new URL(r.url).pathname.endsWith("/attendance/groups")),
        false,
      );
    } finally {
      await f.dispose();
    }
  });
}

test("leave history filters already loaded records by group without issuing another request", async () => {
  const f = await fixture(<Leave />, "", async (r, next) =>
    r.url.endsWith("/leaves")
      ? Response.json(
          ["g1", "g2"].map((groupId) => ({
            id: groupId,
            groupId,
            kind: "personal",
            start: record.ClockInAt,
            end: record.ClockOutAt,
            reason: groupId + " reason",
          })),
        )
      : next(r),
  );
  try {
    const count = f.requests.filter((r) => r.url.endsWith("/leaves")).length;
    const select = document.querySelector<HTMLSelectElement>("select")!;
    assert.equal(document.querySelectorAll('[role="listitem"]').length, 2);
    await act(async () => {
      select.value = "g2";
      select.dispatchEvent(new Event("change", { bubbles: true }));
      await flush();
    });
    const items = document.querySelectorAll('[role="listitem"]');
    assert.equal(items.length, 1);
    assert.match(items[0].textContent!, /g2 reason/);
    assert.equal(f.requests.filter((r) => r.url.endsWith("/leaves")).length, count);
  } finally {
    await f.dispose();
  }
});

test("expired leave launch offers history instead of retrying an unusable link", async () => {
  let posts = 0,
    reads = 0;
  const f = await fixture(<Leave />, "?leave=" + launch, async (r, next) => {
    if (!r.url.endsWith("/leaves")) return next(r);
    if (r.method !== "POST") {
      reads++;
      return Response.json([]);
    }
    if (++posts === 1) throw new Error("connection lost");
    return Response.json(
      { error: { code: "expired_launch", message: "請假連結已過期" } },
      { status: 403 },
    );
  });
  try {
    const form = document.querySelector("form")!;
    const fields = form.querySelectorAll("input");
    fields[0].id = "leave-from";
    fields[1].id = "leave-to";
    form.querySelector("textarea")!.id = "leave-why";
    await f.input("leave-from", "2026-11-01T09:00");
    await f.input("leave-to", "2026-11-01T12:00");
    await f.input("leave-why", "看診");
    await act(async () => {
      form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
      await flush();
    });
    const before = reads;
    await act(async () => {
      form.dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
      await flush();
    });
    assert.ok(reads > before);
    assert.match(document.body.textContent!, /前次結果待確認/);
    assert.match(document.body.textContent!, /請假連結已過期/);
    assert.equal(document.querySelector("form"), null);
    assert.doesNotMatch(document.body.textContent!, /重試原申請/);
  } finally {
    await f.dispose();
  }
});

test("personal corrections load automatically and distinguish older results from pending requests", async () => {
  const f = await fixture(<Correction mode="missing-punch" />, "?group=g1", async (r, next) =>
    new URL(r.url).pathname.endsWith("/corrections")
      ? Response.json({
          items: [
            {
              id: "c1",
              status: "pending",
              reason: "較早待審核",
              createdAt: "2020-01-01T00:00:00Z",
            },
            {
              id: "c2",
              status: "approved",
              reason: "較早已結案",
              createdAt: "2020-01-01T00:00:00Z",
            },
          ],
          nextCursor: "",
        })
      : next(r),
  );
  try {
    assert.equal(document.getElementById("requests-load"), null);
    assert.equal(document.getElementById("correction-group"), null);
    assert.match(f.node("requests-list").textContent!, /較早待審核/);
    assert.doesNotMatch(f.node("requests-list").textContent!, /較早已結案/);
    await act(async () => {
      [...document.querySelectorAll("button")]
        .find((button) => button.textContent === "查看較早的申請")!
        .click();
      await flush();
    });
    assert.match(f.node("requests-list").textContent!, /較早已結案/);
  } finally {
    await f.dispose();
  }
});

test("a denied corrections page clears previously readable requests", async () => {
  const f = await fixture(<Correction mode="missing-punch" />, "?group=g1", async (r, next) => {
    const url = new URL(r.url);
    if (!url.pathname.endsWith("/corrections")) return next(r);
    return url.searchParams.get("cursor")
      ? Response.json({ error: { code: "forbidden", message: "權限已變更" } }, { status: 403 })
      : Response.json({
          items: [{ id: "c1", status: "pending", reason: "私人申請內容" }],
          nextCursor: "page2",
        });
  });
  try {
    assert.match(f.node("requests-list").textContent!, /私人申請內容/);
    await act(async () => {
      [...document.querySelectorAll("button")]
        .find((button) => button.textContent === "載入更多申請")!
        .click();
      await flush();
    });
    assert.doesNotMatch(f.node("requests-list").textContent!, /私人申請內容/);
    assert.match(document.body.textContent!, /權限已變更/);
    assert.match(f.node("requests-load").textContent!, /重試讀取申請/);
  } finally {
    await f.dispose();
  }
});
