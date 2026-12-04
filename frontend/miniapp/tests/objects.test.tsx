import React, { act } from "react";
import { once } from "node:events";

import test from "node:test";
import assert from "node:assert/strict";
import { pressButton } from "./sidebar_dom";

import { rid, other, oid, resource, flush, fixture } from "./object_fixture";
test("Object creation needs only a name and retries an unknown result with the original identity", async () => {
  const posts: { key: string | null; body: unknown }[] = [];
  const f = await fixture(async (request) => {
    if (request.method === "POST") {
      posts.push({ key: request.headers.get("Idempotency-Key"), body: await request.json() });
      if (posts.length === 1) throw new Error("network lost");
      return Response.json(resource());
    }
    return Response.json({ items: [], nextCursor: "" });
  });
  try {
    await f.click("新增物件");
    await f.fill("物件名稱", "測試物件");
    assert.equal(document.querySelectorAll("[aria-label=新增物件] input").length, 1);
    for (const label of ["來源項次", "來源頁碼", "料號"])
      assert.ok(
        ![...document.querySelectorAll("label")].some((node) => node.textContent === label),
      );
    await f.click("建立物件");
    assert.equal(
      document.querySelector<HTMLInputElement>("[aria-label=新增物件] input")!.matches(":disabled"),
      true,
    );
    await f.click("重試原物件建立請求");
    assert.equal(posts.length, 2);
    assert.deepEqual(posts[0], posts[1]);
    assert.deepEqual(posts[0].body, { name: "測試物件" });
    for (const key of ["sourceItemNo", "sourcePages", "materialCode"])
      assert.ok(!(key in (posts[0].body as object)));
    assert.ok(!("status" in (posts[0].body as object)), "server owns initial tracking status");
    assert.match(document.body.textContent!, /已建立物件/);
  } finally {
    await f.dispose();
  }
});

test("Object detail is read-only for other creators and version conflicts require an explicit fresh read", async () => {
  let conflict = true;
  const patches: unknown[] = [];
  const f = await fixture(async (request, actor) => {
    if (request.method === "PATCH") {
      patches.push(await request.json());
      if (conflict)
        return Response.json(
          { error: { code: "version_conflict", message: "版本已變更" } },
          { status: 409 },
        );
      return Response.json(resource({ version: 3, status: "completed" }));
    }
    return Response.json(
      new URL(request.url).pathname.endsWith(oid)
        ? resource({ version: 2, canEdit: actor === "A" })
        : { items: [resource({ canEdit: actor === "A" })], nextCursor: "" },
    );
  });
  try {
    await f.click("測試物件");
    await f.click("儲存物件");
    assert.equal((patches[0] as { expectedVersion: number }).expectedVersion, 2);
    const save = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
      (node) => node.textContent === "儲存物件",
    )!;
    assert.equal(save.disabled, true);
    conflict = false;
    await f.click("重新讀取物件");
    assert.equal(
      [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (node) => node.textContent === "儲存物件",
      )!.disabled,
      false,
    );
    await f.fill("完成數", "11");
    await f.selectType("non_work");
    await f.selectType("work");
    await f.click("儲存物件");
    assert.equal((patches[1] as { completedQuantity: string }).completedQuantity, "11");
    assert.ok(!("status" in (patches[1] as object)));
    assert.equal((patches[1] as { sourceRevision: string }).sourceRevision, "v0");
    for (const key of ["sourceItemNo", "sourcePages", "materialCode"])
      assert.ok(
        !(key in (patches[1] as object)),
        "hidden provenance is omitted so the API preserves its stored value",
      );
    await f.verifyAs("B");
    await f.click("測試物件");
    assert.equal(
      [...document.querySelectorAll("button")].some((node) => node.textContent === "儲存物件"),
      false,
    );
    assert.equal(
      document.querySelector<HTMLInputElement>("fieldset input")!.matches(":disabled"),
      true,
    );
  } finally {
    await f.dispose();
  }
});

for (const scope of ["repository", "identity"]) {
  test(`Object state rejects late list responses after ${scope} changes`, async () => {
    let finish!: (response: Response) => void;
    const f = await fixture(async (request, actor) =>
      new URL(request.url).pathname.includes(rid) && actor === "A"
        ? new Promise((resolve) => {
            finish = resolve;
          })
        : Response.json({ items: [resource({ id: other, name: "新範圍項目" })], nextCursor: "" }),
    );
    try {
      if (scope === "repository") await f.switchRepository();
      else await f.verifyAs("B");
      await act(async () => {
        finish(Response.json({ items: [resource({ name: "舊範圍秘密" })], nextCursor: "" }));
        await flush();
      });
      assert.ok(!document.body.textContent!.includes("舊範圍秘密"));
      assert.match(document.body.textContent!, /新範圍項目/);
    } finally {
      await f.dispose();
    }
  });
}

test("repository tab focus keeps the current panel until keyboard activation", async () => {
  const reads: string[] = [];
  const f = await fixture(async (request) => {
    reads.push(new URL(request.url).pathname);
    return Response.json({ items: [], nextCursor: "" });
  }, true);
  try {
    const issues = document.querySelector<HTMLButtonElement>('[role=tab][aria-label="問題"]')!;
    await act(async () => {
      issues.focus();
      await flush();
    });
    assert.equal(issues.getAttribute("aria-selected"), "false");
    assert.ok(!reads.some((path) => path.endsWith("/issues")));
    await act(async () => {
      if (
        issues.dispatchEvent(
          new window.KeyboardEvent("keydown", { key: "Enter", bubbles: true, cancelable: true }),
        )
      )
        issues.click();
      await flush();
    });
    assert.equal(issues.getAttribute("aria-selected"), "true");
    assert.ok(reads.some((path) => path.endsWith("/issues")));
  } finally {
    await f.dispose();
  }
});

test("repository exposes Problems and Objects and retains an uncertain creation when tab navigation is attempted", async () => {
  const f = await fixture(
    async (request) =>
      request.method === "POST"
        ? Promise.reject(new Error("unknown"))
        : Response.json({ items: [], nextCursor: "" }),
    true,
  );
  try {
    assert.ok(document.querySelector('[aria-label="問題"]'));
    assert.equal(document.querySelector('[aria-label="事項"]'), null);
    assert.equal(document.querySelector('[aria-label="空間功能"] [aria-label="專案"]'), null);
    assert.ok(document.querySelector('[aria-label="空間功能"] [aria-label="稽核"]'));
    assert.equal(document.querySelector('[aria-label="空間功能"] [aria-label="稽核紀錄"]'), null);
    assert.equal(document.querySelector('a[href^="/miniapp/projects?"]'), null);
    await f.click("物件");
    await f.click("新增物件");
    await f.fill("物件名稱", "保留請求");
    await f.click("建立物件");
    assert.equal(
      document
        .querySelector<HTMLButtonElement>('[aria-label="問題"]')!
        .getAttribute("aria-disabled") === "true",
      true,
    );
    await f.click("問題");
    assert.match(document.body.textContent!, /重試原物件建立請求/);
    assert.equal(
      [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (node) => node.textContent === "重新載入空間",
      ),
      undefined,
    );
  } finally {
    await f.dispose();
  }
});

for (const first of ["create", "tab"] as const) {
  test(`Object write and parent navigation handshake is synchronous (${first} first)`, async () => {
    let posts = 0;
    const f = await fixture(async (request) => {
      if (request.method === "POST") {
        posts++;
        throw new Error("unknown");
      }
      return Response.json({ items: [], nextCursor: "" });
    }, true);
    try {
      await f.click("物件");
      await f.click("新增物件");
      await f.fill("物件名稱", "同步建立");
      const form = document.querySelector("form")!;
      const tab = document.querySelector<HTMLButtonElement>('[aria-label="問題"]')!;
      await act(async () => {
        if (first === "create") {
          form.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
          pressButton(tab);
        } else {
          pressButton(tab);
          form.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
        }
        await flush();
      });
      assert.equal(
        posts,
        first === "create" ? 1 : 0,
        "pending navigation confirmation prevents a stale form submission",
      );
      if (first !== "create") assert.ok(document.querySelector("[role=alertdialog]"));
      if (first === "create") assert.match(document.body.textContent!, /重試原物件建立請求/);
    } finally {
      await f.dispose();
    }
  });
}

for (const direction of ["create-to-detail", "detail-to-create"] as const) {
  test(`Object internal navigation rejects a stale same-batch form submission (${direction})`, async () => {
    let writes = 0;
    const f = await fixture(async (request) => {
      if (request.method === "POST" || request.method === "PATCH") {
        writes++;
        return Response.json(resource());
      }
      return Response.json(
        new URL(request.url).pathname.endsWith(oid)
          ? resource()
          : { items: [resource()], nextCursor: "" },
      );
    });
    try {
      if (direction === "create-to-detail") {
        await f.click("新增物件");
        await f.fill("物件名稱", "舊建立意圖");
      } else {
        await f.click("測試物件");
        await f.fill("物件名稱", "舊修改意圖");
      }
      const oldForm = document.querySelector("form")!;
      await act(async () => {
        const target = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
          (button) =>
            (button.getAttribute("aria-label") || button.textContent) ===
            (direction === "create-to-detail" ? "測試物件" : "新增物件"),
        )!;
        target.click();
        oldForm.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
        await flush();
      });
      assert.equal(writes, 0, "navigation must invalidate the previous form before React commits");
    } finally {
      await f.dispose();
    }
  });
}

test("object list displays five labeled lines and omits source item metadata", async () => {
  const name = "ExtremelyLongUnbrokenObjectNameWithoutSpacesThatMustRemainComplete1234567890";
  const f = await fixture(async () =>
    Response.json({
      items: [
        resource({
          name,
          sourceItemNo: "450",
          quantity: "9007199254740993.123456",
        }),
      ],
      nextCursor: "",
    }),
  );
  try {
    const item = document.querySelector('[data-slot="item-group"] [data-slot="item"]')!;
    assert.equal(item.tagName, "DIV");
    assert.ok(item.querySelector(`[aria-label="在「${name}」下新增子物件"]`));
    assert.equal(item.querySelectorAll("button button").length, 0);
    assert.match(item.textContent!, /9007199254740993\.123456 SET/);
    const lines = [...item.querySelectorAll('[data-slot="item-title"] button .sr-only,p')].map(
      (node) => node.textContent,
    );
    assert.deepEqual(lines, [
      `名稱：${name}`,
      "數量：9007199254740993.123456 SET",
      "類型：施作",
      "狀態：未開始",
      "進度：0/9007199254740993.123456 SET",
    ]);
    assert.ok(!item.textContent!.includes("來源項次"));
  } finally {
    await f.dispose();
  }
});

test("work completion editing uses exact decimals and non-work omits completion and status", async () => {
  const writes: Record<string, unknown>[] = [];
  let current = resource();
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      const body = await request.json();
      writes.push(body);
      current = resource({ ...body, version: current.version + 1 });
      return Response.json(current);
    }
    return Response.json(
      new URL(request.url).pathname.endsWith(oid) ? current : { items: [current], nextCursor: "" },
    );
  });
  try {
    await f.click("數量：11 SET");
    assert.equal(document.activeElement?.getAttribute("data-edit-field"), "quantity");
    await f.fill("數量", "9007199254740993.123455");
    await f.fill("完成數", "9007199254740993.123456");
    await f.click("儲存物件");
    assert.equal(writes.length, 0);
    assert.match(document.body.textContent!, /0至數量之間/);
    await f.fill("完成數", "9007199254740993.123454");
    await f.click("儲存物件");
    assert.equal(writes[0].completedQuantity, "9007199254740993.123454");
    assert.ok(!("status" in writes[0]));
    await f.click("測試物件");
    await f.fill("完成數", "0");
    await f.click("儲存物件");
    await f.click("測試物件");
    await f.selectType("non_work");
    assert.equal(
      [...document.querySelectorAll("label")].some((node) => node.textContent === "完成數"),
      false,
    );
    await f.click("儲存物件");
    assert.equal(writes[2].type, "non_work");
    assert.ok(!("completedQuantity" in writes[2]));
  } finally {
    await f.dispose();
  }
});

test("unclassified objects remain unclassified until explicitly converted to work", async () => {
  const patches: Record<string, unknown>[] = [];
  const old = resource({
    type: "",
    completedQuantity: undefined,
    status: undefined,
  });
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      patches.push(await request.json());
      return Response.json(old);
    }
    return Response.json(
      new URL(request.url).pathname.endsWith(oid) ? old : { items: [old], nextCursor: "" },
    );
  });
  try {
    await f.click("測試物件");
    assert.equal(document.querySelector<HTMLSelectElement>("fieldset select")!.value, "");
    await f.click("儲存物件");
    assert.equal(patches[0].type, "");
    assert.ok(!("completedQuantity" in patches[0]));
    await f.click("測試物件");
    await f.selectType("work");
    await f.click("儲存物件");
    assert.equal(patches.length, 1);
    await f.fill("完成數", "3.500000");
    await f.click("儲存物件");
    assert.equal(patches[1].completedQuantity, "3.500000");
  } finally {
    await f.dispose();
  }
});

test("work with progress cannot change to non-work before saving zero", async () => {
  let writes = 0;
  const item = resource({
    completedQuantity: "0.000001",
    status: "in_progress",
    requiresProgressReset: true,
  });
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") writes++;
    return Response.json(
      new URL(request.url).pathname.endsWith(oid) ? item : { items: [item], nextCursor: "" },
    );
  });
  try {
    await f.click("測試物件");
    await f.selectType("non_work");
    await f.click("儲存物件");
    assert.equal(writes, 0);
    assert.match(document.body.textContent!, /先將完成數改為0並儲存/);
  } finally {
    await f.dispose();
  }
});

test("list distinguishes measured, non-work, and unmeasured work", async () => {
  const f = await fixture(async () =>
    Response.json({
      items: [
        resource({
          id: "1".repeat(32),
          name: "有進度",
          completedQuantity: "2.500000",
          status: "in_progress",
        }),
        resource({
          id: "2".repeat(32),
          name: "不追蹤",
          type: "non_work",
          completedQuantity: undefined,
        }),
        resource({
          id: "3".repeat(32),
          name: "待量測",
          quantity: "",
          completedQuantity: undefined,
          status: undefined,
        }),
      ],
      nextCursor: "",
    }),
  );
  try {
    const text = (name: string) =>
      document.querySelector(`[aria-label="${name}"]`)!.closest('[data-slot="item"]')!.textContent!;
    assert.match(text("有進度"), /類型：施作狀態：進行中進度：2.500000\/11 SET/);
    assert.match(text("不追蹤"), /類型：非施作狀態：不適用進度：不適用/);
    assert.match(text("待量測"), /狀態：尚未設定進度：待補／待確認/);
  } finally {
    await f.dispose();
  }
});

test("object editor stays in its row, cancel preserves a draft until confirmed, save closes and updates only that row", async () => {
  let writes = 0;
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      writes++;
      return Response.json(resource({ name: "更新名稱", version: 2 }));
    }
    return Response.json(
      new URL(request.url).pathname.endsWith(oid)
        ? resource()
        : { items: [resource(), resource({ id: other, name: "另一物件" })], nextCursor: "" },
    );
  });
  try {
    await f.click("測試物件");
    const row = document.querySelector('[aria-label="測試物件"]')!.closest('[data-slot="item"]')!;
    assert.ok(row.querySelector("form"));
    assert.equal(document.querySelectorAll("form").length, 1);
    await f.fill("物件名稱", "更新名稱");
    await f.click("另一物件");
    assert.ok(document.querySelector("[role=alertdialog]"));
    assert.equal(document.activeElement?.textContent, "繼續編輯");
    const input = row.querySelector("input")!;
    async function continueEditing() {
      // The dialog restores focus from a timer after the dialog unmounts.
      await Promise.all([
        once(input, "focus", { signal: AbortSignal.timeout(2_000) }),
        f.click("繼續編輯"),
      ]);
      assert.ok(document.activeElement === input, "focus returns to the editor");
    }
    await continueEditing();
    await f.click("取消");
    await continueEditing();
    assert.equal(writes, 0);
    assert.equal(row.querySelector<HTMLInputElement>("input")!.value, "更新名稱");
    await f.click("儲存物件");
    assert.equal(writes, 1);
    assert.equal(document.querySelector("form"), null);
    assert.ok(document.querySelector('[aria-label="更新名稱"]'));
    assert.ok(document.querySelector('[aria-label="另一物件"]'));
    await f.click("更新名稱");
    await f.fill("物件名稱", "放棄內容");
    await f.click("取消");
    await f.click("放棄修改");
    assert.equal(document.querySelector("form"), null);
    assert.equal(writes, 1);
  } finally {
    await f.dispose();
  }
});

test("work conversion requires explicitly confirming the exact completed quantity", async () => {
  const old = resource({
    type: "",
    completedQuantity: undefined,
    status: undefined,
  });
  let patch: Record<string, unknown> | undefined;
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") patch = await request.json();
    return Response.json(
      new URL(request.url).pathname.endsWith(oid) ? old : { items: [old], nextCursor: "" },
    );
  });
  try {
    await f.click("測試物件");
    await f.fill("數量", "9007199254740993.123456");
    await f.selectType("work");
    await f.click("儲存物件");
    assert.equal(patch, undefined);
    await f.fill("完成數", "9007199254740993.123456");
    await f.click("儲存物件");
    assert.equal(
      (patch as Record<string, unknown> | undefined)?.completedQuantity,
      "9007199254740993.123456",
    );
  } finally {
    await f.dispose();
  }
});

test("template result opens its root directly even when it is outside the first repository page", async () => {
  let reads = 0;
  const f = await fixture(
    async (request) => {
      if (new URL(request.url).pathname.endsWith("/" + oid)) {
        reads++;
        return Response.json(resource({ name: "套用結果" }));
      }
      return Response.json({ items: [], nextCursor: "" });
    },
    false,
    false,
    oid,
  );
  try {
    assert.equal(
      document.querySelector<HTMLInputElement>('[data-edit-field="name"]')?.value,
      "套用結果",
    );
    assert.equal(reads, 1);
    await f.click("取消");
    assert.equal(document.querySelector('[data-edit-field="name"]'), null);
    assert.equal(reads, 1);
  } finally {
    await f.dispose();
  }
});

test("editing the name of unmeasured work requires no progress", async () => {
  const item = resource({ quantity: "", completedQuantity: undefined, status: undefined });
  let patch: Record<string, unknown> | undefined;
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      patch = await request.json();
      return Response.json(item);
    }
    if (new URL(request.url).pathname.endsWith(oid)) return Response.json(item);
    return Response.json({ items: [item], nextCursor: "" });
  });
  try {
    await f.click("測試物件");
    await f.fill("物件名稱", "舊工項");
    await f.click("儲存物件");
    assert.equal(patch?.name, "舊工項");
    assert.ok(patch && !("completedQuantity" in patch));
  } finally {
    await f.dispose();
  }
});
