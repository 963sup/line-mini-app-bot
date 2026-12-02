import React, { act } from "react";
import assert from "node:assert/strict";
import test from "node:test";
import { ExploreView } from "../src/business/explore/ExploreView";
import { fixture, flush } from "./workflow_fixture";

test("discovery offers a repository link and refresh removes withdrawn results", async () => {
  const id = "b".repeat(32);
  let discoverable = true;
  const f = await fixture(<ExploreView />, "", async (req, next) => {
    const url = new URL(req.url);
    if (url.pathname !== "/api/v1/explore") return next(req);
    assert.equal(url.searchParams.get("q"), "Alpha");
    return Response.json({
      items: discoverable ? [{ id, type: "repository", displayName: "Alpha" }] : [],
      nextCursor: "",
    });
  });
  try {
    const input = document.querySelector<HTMLInputElement>('input[aria-label="儲存庫名稱"]')!;
    input.id = "explore-query";
    await f.input(input.id, "Alpha");
    const search = async () => {
      await act(async () => {
        document
          .querySelector("form")!
          .dispatchEvent(new Event("submit", { bubbles: true, cancelable: true }));
        await flush();
      });
    };
    await search();
    const result = () => document.querySelector<HTMLAnchorElement>('ul[aria-label="搜尋結果"] a');
    assert.equal(result()?.getAttribute("href"), "/miniapp/repositories?id=" + id);
    assert.equal(
      f.requests.some((r) => new URL(r.url).pathname.endsWith("/repositories/" + id)),
      false,
    );
    discoverable = false;
    await search();
    assert.equal(result(), null);
    assert.match(document.body.textContent!, /找不到結果/);
  } finally {
    await f.dispose();
  }
});
