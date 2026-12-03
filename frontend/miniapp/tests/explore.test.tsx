import React, { act } from "react";
import assert from "node:assert/strict";
import test from "node:test";
import { useSession } from "../src/identity/Session";
import { ExploreView } from "../src/business/explore/ExploreView";
import { fixture, flush } from "./workflow_fixture";

test("discovery offers a repository link and refresh removes withdrawn results", async () => {
  const id = "b".repeat(32);
  let isPublic = true;
  const f = await fixture(<ExploreView />, "", async (req, next) => {
    const url = new URL(req.url);
    if (url.pathname !== "/api/v1/explore") return next(req);
    assert.equal(url.searchParams.get("q"), "Alpha");
    return Response.json({
      items: isPublic ? [{ id, type: "repository", displayName: "Alpha" }] : [],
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
    assert.equal(new URLSearchParams(window.location.search).get("q"), "Alpha");
    const result = () => document.querySelector<HTMLAnchorElement>('ul[aria-label="搜尋結果"] a');
    assert.equal(result()?.getAttribute("href"), "/repository-overview?id=" + id);
    assert.equal(
      f.requests.some((r) => new URL(r.url).pathname.endsWith("/repositories/" + id)),
      false,
    );
    isPublic = false;
    await search();
    assert.equal(result(), null);
    assert.match(document.body.textContent!, /找不到結果/);
  } finally {
    await f.dispose();
  }
});

test("returning to an Explore URL restores the filter and reads current results", async () => {
  let observedSession = false;
  function ReturningPage() {
    const { user } = useSession();
    React.useLayoutEffect(() => {
      if (!user) return;
      observedSession = true;
      // The first authenticated render can precede restoration of the URL filter.
      const input = document.querySelector<HTMLInputElement>('form[role=search] input')!;
      assert.ok(input.disabled || input.value === "Alpha", "editable before query restoration");
    }, [user]);
    return <ExploreView />;
  }
  const f = await fixture(<ReturningPage />, "?q=Alpha", async (req, next) => {
    const url = new URL(req.url);
    if (url.pathname !== "/api/v1/explore") return next(req);
    assert.equal(url.searchParams.get("q"), "Alpha");
    return Response.json({ items: [], nextCursor: "" });
  });
  try {
    assert.ok(observedSession);
    const input = document.querySelector<HTMLInputElement>('form[role=search] input')!;
    assert.equal(input.disabled, false);
    assert.equal(input.value, "Alpha");
    assert.match(document.body.textContent!, /找不到結果/);
  } finally {
    await f.dispose();
  }
});

for (const status of [403, 404, 503]) {
  test(`Explore handles HTTP ${status} after the first page of results`, async () => {
    const f = await fixture(<ExploreView />, "?q=Alpha", async (req, next) => {
      const url = new URL(req.url);
      if (url.pathname !== "/api/v1/explore") return next(req);
      if (url.searchParams.get("cursor") === "more") {
        return Response.json({ error: { message: "搜尋失敗" } }, { status });
      }
      return Response.json({
        items: [{ id: "b".repeat(32), type: "repository", displayName: "Alpha" }],
        nextCursor: "more",
      });
    });
    const result = () => document.querySelector('ul[aria-label="搜尋結果"] a');
    const more = () =>
      Array.from(document.querySelectorAll("button")).find((b) => b.textContent === "載入更多");
    try {
      assert.equal(result()?.textContent, "Alpha");
      const button = more();
      assert.ok(button);
      await act(async () => {
        button.click();
        await flush();
      });
      assert.match(document.body.textContent!, /搜尋失敗/);
      assert.equal(Boolean(result()), status === 503);
      assert.equal(Boolean(more()), status === 503);
    } finally {
      await f.dispose();
    }
  });
}
