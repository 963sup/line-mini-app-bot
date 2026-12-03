import React from "react";
import assert from "node:assert/strict";
import test from "node:test";
import { PublicCollaboration } from "../src/business/repository/PublicCollaboration";
import { fixture, flush } from "./workflow_fixture";

for (const collection of ["issues", "discussions"])
  test(`public ${collection} render attributed comments and keep pagination scoped to the thread`, async () => {
    const repository = "b".repeat(32);
    const thread = "c".repeat(32);
    const prefix = "/api/v1/repositories/" + repository + "/" + collection + "/" + thread;
    const f = await fixture(
      <PublicCollaboration repositoryId={repository} />,
      "?collection=" + collection + "&item=" + thread,
      async (req, next) => {
        const path = new URL(req.url).pathname;
        if (path === prefix)
          return Response.json({ id: thread, title: "巡檢紀錄", body: "第一天" });
        if (path === prefix + "/comments")
          return Response.json({
            items: [
              {
                id: "reply",
                body: "已完成",
                author: { handle: "inspector", displayName: "巡檢員" },
              },
            ],
            nextCursor: "next",
          });
        return next(req);
      },
    );
    try {
      await flush();
      assert.match(document.body.textContent!, /巡檢紀錄/);
      assert.match(document.body.textContent!, /已完成/);
      assert.match(document.body.textContent!, /巡檢員 \(@inspector\)/);
      const next = document.querySelector<HTMLAnchorElement>('a[href*="cursor="]')!;
      assert.equal(new URL(next.href).searchParams.get("item"), thread);
    } finally {
      await f.dispose();
    }
  });
