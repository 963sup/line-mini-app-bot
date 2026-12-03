import React, { act } from "react";
import assert from "node:assert/strict";
import test from "node:test";
import { TeamGrantEditor } from "../src/business/repository/TeamGrantEditor";
import { TeamRepositories } from "../src/business/team/TeamRepositories";
import { fixture, flush } from "./workflow_fixture";

const id = "a".repeat(32);
const teamId = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
const ancestor = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";

async function submit() {
  await act(async () => {
    document.querySelector("form")!.requestSubmit();
    await flush();
  });
}

test("repository grant editor shows the current role and reloads after a role change", async () => {
  let role = "read";
  const f = await fixture(<TeamGrantEditor id={id} />, "", async (request, next) => {
    const path = new URL(request.url).pathname;
    if (path.endsWith("/team-grants"))
      return Response.json({ items: [{ teamId, name: "工程組", role }] });
    if (path.endsWith("/team-grants/" + teamId)) {
      assert.equal(request.method, "PUT");
      assert.ok(request.headers.has("Idempotency-Key"));
      role = (await request.json()).role;
      return new Response(null, { status: 204 });
    }
    return next(request);
  });
  try {
    const select = () => document.querySelector<HTMLSelectElement>('[name="role"]')!;
    assert.equal(select().value, "read");
    select().value = "write";
    await submit();
    assert.equal(role, "write");
    assert.equal(select().value, "write");
  } finally {
    await f.dispose();
  }
});

test("team repository view removes its own grant and still shows the inherited source", async () => {
  let direct = true;
  const f = await fixture(<TeamRepositories teamId={teamId} />, "", async (request, next) => {
    const path = new URL(request.url).pathname;
    if (path.endsWith("/" + teamId + "/repositories")) {
      const sources = [{ teamId: ancestor, inherited: true, role: "read" }];
      if (direct) sources.unshift({ teamId, inherited: false, role: "write" });
      return Response.json({
        items: [{ id, name: "工程庫", sources, canRemove: direct }],
        nextCursor: "",
      });
    }
    if (path.endsWith("/team-grants/" + teamId)) {
      assert.equal(request.method, "DELETE");
      direct = false;
      return new Response(null, { status: 204 });
    }
    return next(request);
  });
  try {
    assert.match(document.body.textContent!, /本隊直接授權/);
    await submit();
    assert.equal(direct, false);
    assert.doesNotMatch(document.body.textContent!, /本隊直接授權/);
    assert.match(document.body.textContent!, /繼承自/);
    assert.equal(document.querySelector("form"), null);
  } finally {
    await f.dispose();
  }
});
