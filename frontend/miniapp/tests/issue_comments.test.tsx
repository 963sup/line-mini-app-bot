import React, { act, useState } from "react";
import test from "node:test";
import assert from "node:assert/strict";
import { IssueComments } from "../src/business/issue/IssueComments";
import { fixture, flush } from "./workflow_fixture";

const ignoreState = () => {};
const view = (id: string) => (
  <IssueComments
    key={id}
    repositoryId="repository"
    id={id}
    disabled={false}
    onStateChange={ignoreState}
  />
);
const comment = (body: string) => ({
  id: body,
  issueId: "second",
  repositoryId: "repository",
  body,
  version: 1,
  createdAt: "2026-12-01T10:00:00Z",
  updatedAt: "2026-12-01T10:00:00Z",
  author: { handle: "alice", displayName: "Alice" },
});
const page = (items: ReturnType<typeof comment>[], nextCursor = "") =>
  Response.json({ items, nextCursor });
async function click(label: string) {
  const button = Array.from(document.querySelectorAll("button")).find(
    (b) => b.textContent === label,
  );
  assert.ok(button, label);
  await act(async () => {
    button.click();
    await flush();
  });
}

test("issue comments discard late prior issue data and clear the full list on pagination denial", async () => {
  function Switcher() {
    const [id, select] = useState("first");
    return (
      <>
        <button onClick={() => select("second")}>切換</button>
        {view(id)}
      </>
    );
  }
  let recover = false;
  const pending: ((value: Response) => void)[] = [];
  const f = await fixture(<Switcher />, "", async (r, next) => {
    const url = new URL(r.url);
    if (url.pathname.endsWith("/first/comments"))
      return new Promise((resolve) => pending.push(resolve));
    if (!url.pathname.endsWith("/second/comments")) return next(r);
    if (url.searchParams.has("cursor"))
      return Response.json({ message: "無權限" }, { status: 403 });
    return recover ? page([comment("restored")]) : page([comment("protected")], "cursor");
  });
  try {
    await f.click("verify");
    assert.ok(pending.length);
    await click("切換");
    assert.match(document.body.textContent!, /Alice \(@alice\)/);
    await act(async () => {
      for (const resolve of pending) resolve(page([comment("stale body")]));
      await flush();
    });
    assert.doesNotMatch(document.body.textContent!, /stale body/);
    await click("載入更多留言");
    assert.doesNotMatch(document.body.textContent!, /protected|Alice \(@alice\)|新增問題留言/);
    recover = true;
    await click("重試讀取");
    assert.match(document.body.textContent!, /restored/);
  } finally {
    await f.dispose();
  }
});

test("issue comments retry an uncertain creation with its original key and body and reload the authoritative list", async () => {
  const posts: { key: string | null; body: unknown }[] = [];
  const f = await fixture(view("second"), "", async (r, next) => {
    if (!new URL(r.url).pathname.endsWith("/second/comments")) return next(r);
    if (r.method === "GET") return page(posts.length ? [comment("server record")] : []);
    posts.push({ key: r.headers.get("Idempotency-Key"), body: await r.json() });
    if (posts.length === 1) throw new TypeError("connection lost");
    return Response.json(comment("server record"), { status: 201 });
  });
  try {
    await f.click("verify");
    const editor = document.querySelector("textarea");
    assert.ok(editor);
    editor.id = "comment-body";
    await f.input("comment-body", " a comment ");
    await click("新增問題留言");
    assert.equal(editor.disabled, true);
    await click("重試原留言");
    assert.equal(posts.length, 2);
    assert.match(posts[0].key!, /^[0-9a-f-]{36}$/);
    assert.deepEqual(posts[0], { key: posts[1].key, body: { body: "a comment" } });
    assert.deepEqual(posts[1], posts[0]);
    assert.equal(editor.value, "");
    assert.equal(document.querySelectorAll('section[aria-label="問題留言"] li').length, 1);
    assert.match(document.body.textContent!, /server record/);
  } finally {
    await f.dispose();
  }
});
