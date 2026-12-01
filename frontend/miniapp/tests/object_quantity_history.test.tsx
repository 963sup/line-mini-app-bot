import { QuantityHistory } from "../src/business/object/QuantityHistory";
import React from "react";
import { test } from "node:test";
import assert from "node:assert/strict";
import { act } from "react";
import { flush, fixture } from "./workflow_fixture";
test("quantity history keeps pages on interruption and clears them when access is denied", async () => {
  let attempts = 0;
  const f = await fixture(<QuantityHistory repositoryId="repo" />, "", async (r, next) => {
    const url = new URL(r.url);
    if (!url.pathname.endsWith("object-quantity-changes")) return next(r);
    if (!url.searchParams.get("cursor"))
      return Response.json({
        items: [
          {
            objectId: "obj",
            version: 1,
            name: "私人數量紀錄",
            afterQuantity: "2",
            at: "2026-11-23T00:00:00Z",
          },
        ],
        nextCursor: "page2",
      });
    assert.equal(url.searchParams.get("cursor"), "page2");
    const status = ++attempts === 1 ? 503 : 403;
    return Response.json(
      { error: { code: status === 403 ? "forbidden" : "unavailable", message: "讀取失敗" } },
      { status },
    );
  });
  try {
    async function click(text: string) {
      const button = [...document.querySelectorAll("button")].find(
        (item) => item.textContent === text,
      )!;
      await act(async () => {
        button.click();
        await flush();
      });
    }
    await click("載入更早紀錄");
    assert.match(document.body.textContent!, /私人數量紀錄/);
    await click("重試讀取");
    assert.equal(attempts, 2);
    assert.doesNotMatch(document.body.textContent!, /私人數量紀錄/);
  } finally {
    await f.dispose();
  }
});
