import React, { act } from "react";

import test from "node:test";
import assert from "node:assert/strict";

import { rid, other, oid, resource, fixture } from "./object_fixture";
test("document candidates require review and use the object creation form", async () => {
  const writes: unknown[] = [];
  const f = await fixture(
    async (request) => {
      if (new URL(request.url).pathname.endsWith("/candidates")) {
        assert.deepEqual(await request.json(), { filename: "list.txt", data: "YWJj" });
        return Response.json({
          status: "completed",
          rawResponse: "test response",
          candidates: [
            { name: "電纜", quantity: "2.50", location: "第 1 行", quote: "電纜 2.50" },
            { name: "配管", quote: "" },
          ],
        });
      }
      if (request.method === "POST") {
        writes.push(await request.json());
        return Response.json(resource());
      }
      return Response.json({ items: [], nextCursor: "" });
    },
    false,
    true,
  );
  try {
    await act(async () => {
      const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
      assert.equal(
        input.hasAttribute("accept"),
        false,
        "native picker must not filter document formats",
      );
      assert.equal(input.disabled, false);
      Object.defineProperty(input, "files", { value: [new window.File(["abc"], "list.txt")] });
      input.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    await f.click("辨識候選");
    assert.match(document.body.textContent ?? "", /引文待核對/);
    await f.click("覆核並填入新增表單");
    assert.equal(writes.length, 0);
    await f.click("建立物件");
    assert.equal(writes.length, 1);
    assert.deepEqual(writes[0], {
      name: "電纜",
      description: "電纜 2.50",
      sourceDocument: "list.txt",
      sourcePages: "第 1 行",
    });
    const links = [...document.querySelectorAll("a")].filter(
      (link) => link.textContent === "查看已建立物件",
    );
    assert.equal(links.length, 1);
    assert.equal(new URL(links[0].href).searchParams.get("object"), oid);
    assert.ok(
      [...document.querySelectorAll("button")].find((b) => b.textContent === "已建立")?.disabled,
    );
  } finally {
    await f.dispose();
  }
});

test("batch import only retries unknown selected rows with their original keys", async () => {
  const posts: { key: string | null; body: { name: string } }[] = [];
  const f = await fixture(
    async (request) => {
      if (new URL(request.url).pathname.endsWith("/candidates")) {
        return Response.json({
          status: "completed",
          candidates: ["電纜", "配管", "開關"].map((name) => ({ name, quote: name })),
        });
      }
      if (request.method === "POST") {
        const body = await request.json();
        posts.push({ key: request.headers.get("Idempotency-Key"), body });
        if (posts.length === 2) throw new Error("network lost");
        return Response.json(resource({ id: posts.length === 1 ? oid : other }));
      }
      return Response.json({ items: [], nextCursor: "" });
    },
    false,
    true,
  );
  try {
    await act(async () => {
      const input = document.querySelector<HTMLInputElement>('input[type="file"]')!;
      Object.defineProperty(input, "files", { value: [new window.File(["abc"], "list.txt")] });
      input.dispatchEvent(new window.Event("change", { bubbles: true }));
    });
    await f.click("辨識候選");
    const all = document.querySelector<HTMLElement>('[role="checkbox"]')!;
    const confirm = () =>
      [...document.querySelectorAll("button")].find((b) => b.textContent?.startsWith("確認匯入"))!;
    assert.equal(confirm().disabled, true);
    await act(async () => all.click());
    assert.equal(confirm().textContent, "確認匯入 3 筆");
    await act(async () => all.click());
    assert.equal(confirm().disabled, true);
    await act(async () => {
      const boxes = document.querySelectorAll<HTMLInputElement>(
        'input[type="checkbox"]:not([aria-hidden="true"])',
      );
      boxes[0].click();
      boxes[1].click();
    });
    assert.equal(posts.length, 0);
    assert.equal(all.getAttribute("aria-checked"), "mixed");
    await f.click("確認匯入 2 筆");
    assert.deepEqual(
      posts.map(({ body }) => body.name),
      ["電纜", "配管"],
    );
    assert.ok(posts[0].key && posts[1].key);
    assert.notEqual(posts[0].key, posts[1].key);
    await f.click("重試 1 筆未確認結果");
    assert.equal(posts.length, 3);
    assert.deepEqual(posts[2], posts[1]);
    assert.equal(
      [...document.querySelectorAll("a")].filter((a) => a.textContent === "查看已建立物件").length,
      2,
    );
  } finally {
    await f.dispose();
  }
});

test("pending import resumes after remount only for the original actor and repository", async () => {
  const key = JSON.stringify(["object-import", "A", rid]);
  const row = { id: "batch-0", key: "saved-original-key", body: { name: "配管" } };
  window.sessionStorage.setItem(key, JSON.stringify([row]));
  const requests: Request[] = [];
  const f = await fixture(
    async (request) => {
      if (request.method === "POST") {
        requests.push(request);
        return Response.json(resource({ id: oid }));
      }
      return Response.json({ items: [], nextCursor: "" });
    },
    false,
    true,
  );
  try {
    await f.verifyAs("B");
    assert.ok(!document.body.textContent?.includes("重試 1 筆未確認結果"));
    await f.verifyAs("A");
    await f.click("重試 1 筆未確認結果");
    assert.equal(requests.length, 1);
    assert.equal(requests[0].headers.get("Idempotency-Key"), row.key);
    assert.deepEqual(await requests[0].json(), row.body);
    assert.equal(window.sessionStorage.getItem(key), null);
  } finally {
    window.sessionStorage.removeItem(key);
    await f.dispose();
  }
});
