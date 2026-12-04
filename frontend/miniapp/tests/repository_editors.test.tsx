import React, { act } from "react";
import { createRoot } from "react-dom/client";
import test from "node:test";
import assert from "node:assert/strict";
import { pressButton } from "./sidebar_dom";
import { Shell } from "./shell_fixture";
import { fixture as workflowFixture, flush as flushWorkflow } from "./workflow_fixture";
import { CreateRepository } from "../src/business/repository/Governance";
import { RepositoryInsightsView } from "../src/business/repository/insights/RepositoryInsightsView";
import { RepositoryProvider, useRepositories } from "../src/business/repository/RepositoryContext";
import { RepositoryView } from "../src/business/repository/RepositoryView";

const rid = "a".repeat(32),
  id = "b".repeat(32);
const item = (overrides = {}) => ({
  id,
  repositoryId: rid,
  number: 1,
  title: "測試項目",
  body: "原內容",
  dueDate: "2026-12-01",
  state: "open",
  canEdit: true,
  author: { handle: "alice", displayName: "Alice" },
  version: 2,
  labelIds: [],
  milestoneId: null,
  issueCount: 0,
  completedIssueCount: 0,
  ...overrides,
});
const flush = async () => {
  for (let i = 0; i < 10; i++) await new Promise<void>((resolve) => setImmediate(resolve));
};
async function fixture(
  handle: (request: Request) => Promise<Response | undefined> = async () => undefined,
  canEditAddress = true,
  canTriageIssues = true,
  canWriteContent = true,
  initialURL = `/miniapp/repositories?selected=${rid}`,
  canModerate = true,
  canManageCollaborations = false,
) {
  document.body.innerHTML = '<div id="root"></div>';
  window.history.replaceState(null, "", initialURL);
  const oldFetch = globalThis.fetch,
    oldSDK = window.liff;
  window.liff = {
    init: async () => {},
    isLoggedIn: () => true,
    isInClient: () => false,
    getIDToken: () => "token",
    getProfile: async () => ({ userId: "A", displayName: "A" }),
    login() {},
    logout() {},
    closeWindow() {},
  };
  globalThis.fetch = async (input, init) => {
    const request =
      input instanceof Request ? input : new Request(new URL(String(input), location.origin), init);
    const path = new URL(request.url).pathname;
    if (path.endsWith("/config")) return Response.json({ liffId: "test" });
    if (path.endsWith("/session"))
      return Response.json({
        user: { userId: "A", displayName: "A" },
        csrfToken: "c".repeat(43),
        expiresAt: new Date(Date.now() + 1800000).toISOString(),
      });
    if (path === `/api/v1/organizations/${rid}/members`)
      return Response.json({ isOwner: canEditAddress });
    if (path === `/api/v1/repositories/${rid}` && request.method === "GET")
      return Response.json({
        id: rid,
        ownerType: "ORGANIZATION",
        ownerId: rid,
        name: "測試儲存庫",
        canEditAddress,
        canManageBinding: canEditAddress,
        canManageLabels: canModerate,
        canParticipateInDiscussions: true,
        canTriageIssues,
        canManageMilestones: canModerate,
        canWriteContent,
        status: "ACTIVE",
        version: 1,
      });
    if (path.endsWith("/collaborations") && !canManageCollaborations) {
      return Response.json(
        { error: { code: "not_found", message: "找不到此空間。" } },
        { status: 404 },
      );
    }
    const response = await handle(request);
    if (response) return response;
    if (path.endsWith(id)) return Response.json(item());
    return Response.json({
      items: /\/(issues|milestones|discussions)$/.test(path) ? [item()] : [],
      nextCursor: "",
    });
  };
  const root = createRoot(document.getElementById("root")!);
  await act(async () => {
    root.render(
      <Shell title="測試" workflow="repositories">
        <RepositoryView />
      </Shell>,
    );
    await flush();
  });
  return {
    async click(text: string) {
      await act(async () => {
        const node = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
          (node) => node.textContent === text || node.getAttribute("aria-label") === text,
        );
        assert.ok(node, `missing ${text}`);
        pressButton(node);
        await flush();
      });
    },
    async fill(label: string, value: string) {
      await act(async () => {
        const node = [...document.querySelectorAll("label")]
          .find((node) => node.textContent?.startsWith(label))
          ?.querySelector<HTMLInputElement | HTMLTextAreaElement>("input,textarea");
        assert.ok(node, `missing ${label}`);
        const proto =
          node.tagName === "TEXTAREA"
            ? window.HTMLTextAreaElement.prototype
            : window.HTMLInputElement.prototype;
        Object.getOwnPropertyDescriptor(proto, "value")!.set!.call(node, value);
        node.dispatchEvent(new window.Event("input", { bubbles: true }));
        await flush();
      });
    },
    async dispose() {
      await act(async () => {
        root.unmount();
        await flush();
      });
      globalThis.fetch = oldFetch;
      window.liff = oldSDK;
    },
  };
}

test("repository contributor sees address without management controls", async () => {
  const f = await fixture(undefined, false);
  try {
    assert.match(document.body.textContent!, /尚未設定地址/);
    assert.doesNotMatch(document.body.textContent!, /儲存地址/);
  } finally {
    await f.dispose();
  }
});

test("repository address uses generated PATCH contract and authoritative response", async () => {
  let body: Record<string, unknown> | undefined;
  const f = await fixture(async (request) => {
    if (
      request.method !== "PATCH" ||
      new URL(request.url).pathname !== `/api/v1/repositories/${rid}`
    )
      return;
    body = await request.json();
    return Response.json({
      id: rid,
      ownerType: "ORGANIZATION",
      ownerId: rid,
      name: "測試儲存庫",
      canEditAddress: true,
      canManageBinding: true,
      canManageLabels: true,
      canParticipateInDiscussions: true,
      canTriageIssues: true,
      canManageMilestones: true,
      canWriteContent: true,
      status: "ACTIVE",
      version: 2,
      address: { countryCode: "TW", postalCode: "100", addressLine: "臺北市中正區" },
    });
  });
  try {
    await f.fill("郵遞區號", "100");
    await f.fill("地址", "臺北市中正區");
    await f.click("儲存地址");
    assert.deepEqual(body, {
      expectedVersion: 1,
      address: { countryCode: "TW", postalCode: "100", addressLine: "臺北市中正區" },
    });
    assert.match(document.body.textContent!, /地址已更新/);
  } finally {
    await f.dispose();
  }
});

test("issue status selection stays selected and fetches only on apply", async () => {
  const queries: URLSearchParams[] = [];
  const f = await fixture(async (request) => {
    const url = new URL(request.url);
    if (url.pathname.endsWith("/issues")) queries.push(url.searchParams);
    return undefined;
  });
  try {
    await f.click("問題");
    const before = queries.length;
    await f.click("已關閉");
    await f.click("已關閉");
    assert.equal(queries.length, before);
    await f.click("套用篩選");
    assert.equal(queries.at(-1)?.get("state"), "closed");
    await f.click("全部");
    await f.click("套用篩選");
    assert.equal(queries.at(-1)?.has("state"), false);
  } finally {
    await f.dispose();
  }
});

for (const [name, collection] of [
  ["問題", "issues"],
  ["里程碑", "milestones"],
] as const) {
  test(`${name}: inline draft confirms navigation, conflict freezes writes until fresh read, save updates and closes`, async () => {
    let conflict = true;
    const patches: Record<string, unknown>[] = [];
    const f = await fixture(async (request) => {
      if (request.method === "PATCH") {
        patches.push(await request.json());
        return conflict
          ? Response.json(
              { error: { code: "version_conflict", message: "版本衝突" } },
              { status: 409 },
            )
          : Response.json(item({ title: "更新標題", version: 4 }));
      }
      if (new URL(request.url).pathname.endsWith(`/${collection}/${id}`))
        return Response.json(item({ version: conflict ? 2 : 3 }));
    });
    try {
      await f.click(name);
      await f.click(`編輯${name}：測試項目`);
      const editor = document.querySelector(`[aria-label="${name}編輯"]`)!;
      assert.ok(editor.closest('[data-slot="item"]'));
      const titleInput = [...editor.querySelectorAll("label")]
        .find((label) => label.textContent?.trim() === "標題")
        ?.querySelector("input");
      assert.ok(titleInput, "編輯器應包含標題輸入框");
      assert.ok(document.activeElement === titleInput, "開啟編輯器後應聚焦標題");
      await f.fill("標題", "更新標題");
      await f.click("標籤");
      assert.ok(document.querySelector("[role=alertdialog]"));
      await f.click("繼續編輯");
      assert.equal(titleInput.value, "更新標題");
      await f.click("儲存內容");
      assert.equal(patches[0].expectedVersion, 2);
      assert.equal(
        document
          .querySelector<HTMLButtonElement>('[aria-label="標籤"]')!
          .getAttribute("aria-disabled") === "true",
        true,
      );
      conflict = false;
      await f.click(`重新讀取${name}`);
      await f.click("放棄修改");
      assert.equal(
        document
          .querySelector<HTMLButtonElement>('[aria-label="標籤"]')!
          .getAttribute("aria-disabled") === "true",
        false,
      );
      await f.fill("標題", "更新標題");
      await f.click("儲存內容");
      assert.equal(patches[1].expectedVersion, 3);
      assert.equal(document.querySelector(`[aria-label="${name}編輯"]`), null);
      assert.match(document.body.textContent!, /更新標題/);
    } finally {
      await f.dispose();
    }
  });

  test(`${name}: unknown then forbidden keeps exact create retry and blocks tabs and reload`, async () => {
    const attempts: { key: string | null; body: unknown }[] = [];
    const f = await fixture(async (request) => {
      if (request.method !== "POST" || !request.url.endsWith(collection)) return;
      attempts.push({ key: request.headers.get("Idempotency-Key"), body: await request.json() });
      if (attempts.length === 1) throw new Error("unknown");
      if (attempts.length === 2)
        return Response.json(
          { error: { code: "forbidden", message: "forbidden" } },
          { status: 403 },
        );
      return Response.json(item());
    });
    try {
      await f.click(name);
      await f.click(`新增${name}`);
      await f.fill("標題", "原始請求");
      await f.click(`建立${name}`);
      await f.click("重試原建立請求");
      assert.equal(
        document
          .querySelector<HTMLButtonElement>('[aria-label="標籤"]')!
          .getAttribute("aria-disabled") === "true",
        true,
      );
      const reload = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (node) => node.textContent === "重新載入空間",
      );
      assert.equal(reload, undefined);
      await f.click("重試原建立請求");
      assert.equal(attempts.length, 3);
      assert.deepEqual(attempts[0], attempts[1]);
      assert.deepEqual(attempts[0], attempts[2]);
    } finally {
      await f.dispose();
    }
  });
}

for (const name of ["討論", "標籤"] as const)
  test(`${name}: tab changes confirm drafts without submitting`, async () => {
    let writes = 0;
    const f = await fixture(async (request) => {
      if (request.method === "POST") writes++;
    });
    try {
      await f.click(name);
      if (name === "討論") {
        await f.click("發起討論");
        await f.fill("標題", "保留討論");
      } else await f.fill("標籤名稱", "保留標籤");
      await f.click("物件");
      assert.ok(document.querySelector("[role=alertdialog]"));
      await f.click("繼續編輯");
      await f.click("物件");
      assert.ok(document.querySelector("[role=alertdialog]"));
      await f.click("放棄修改");
      assert.equal(writes, 0);
      assert.ok(document.querySelector('button[aria-label="新增物件"]') !== null);
    } finally {
      await f.dispose();
    }
  });

test("comment draft participates in repository confirmation and unknown send keeps navigation blocked", async () => {
  const f = await fixture(async (request) => {
    if (request.method === "POST" && request.url.endsWith("/comments")) throw new Error("unknown");
  });
  try {
    await f.click("討論");
    await f.click("#1 測試項目");
    await f.fill("新增留言", "留言草稿");
    await f.click("問題");
    await f.click("繼續編輯");
    // The dialog restores focus from a timer when its focus scope unmounts.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    assert.equal(document.activeElement?.tagName, "TEXTAREA");
    await f.click("送出留言");
    assert.equal(
      document
        .querySelector<HTMLButtonElement>('[aria-label="問題"]')!
        .getAttribute("aria-disabled") === "true",
      true,
    );
    assert.ok(
      [...document.querySelectorAll("button")].some((node) => node.textContent === "重試原留言"),
    );
  } finally {
    await f.dispose();
  }
});

for (const name of ["問題", "里程碑"] as const)
  for (const first of ["write", "navigation"] as const) {
    test(`${name}: ${first} first synchronously protects writes and navigation`, async () => {
      let writes = 0;
      const f = await fixture(async (request) => {
        if (request.method === "POST") {
          writes++;
          throw new Error("unknown");
        }
      });
      try {
        await f.click(name);
        await f.click(`新增${name}`);
        await f.fill("標題", "同步操作");
        const form = document.querySelector(`[aria-label="${name}編輯"] form`)!;
        const tab = document.querySelector<HTMLButtonElement>('[aria-label="標籤"]')!;
        await act(async () => {
          if (first === "write") {
            form.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
            pressButton(tab);
          } else {
            pressButton(tab);
            form.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
          }
          await flush();
        });
        assert.equal(writes, first === "write" ? 1 : 0);
        if (first === "navigation") assert.ok(document.querySelector("[role=alertdialog]"));
        else assert.equal(tab.getAttribute("aria-disabled") === "true", true);
      } finally {
        await f.dispose();
      }
    });
  }

for (const [name, collection, create, field, save, retry] of [
  ["討論", "discussions", "發起討論", "標題", "建立討論", "重試原建立請求"],
  ["標籤", "labels", "", "標籤名稱", "建立標籤", "重試原建立請求"],
] as const) {
  test(`${name}: uncertain retry survives a subsequent denial without unlocking tabs`, async () => {
    const attempts: { key: string | null; body: unknown }[] = [];
    const f = await fixture(async (request) => {
      if (request.method !== "POST" || !request.url.endsWith(collection)) return;
      attempts.push({ key: request.headers.get("Idempotency-Key"), body: await request.json() });
      if (attempts.length === 1) throw new Error("unknown");
      if (attempts.length === 2)
        return Response.json(
          { error: { code: "forbidden", message: "forbidden" } },
          { status: 403 },
        );
      return Response.json(name === "標籤" ? { id, name: "原始內容" } : item());
    });
    try {
      await f.click(name);
      if (create) await f.click(create);
      await f.fill(field, "原始內容");
      await f.click(save);
      await f.click(retry);
      assert.equal(
        document
          .querySelector<HTMLButtonElement>('[aria-label="物件"]')!
          .getAttribute("aria-disabled") === "true",
        true,
      );
      await f.click(retry);
      assert.equal(attempts.length, 3);
      assert.deepEqual(attempts[0], attempts[1]);
      assert.deepEqual(attempts[0], attempts[2]);
    } finally {
      await f.dispose();
    }
  });
}

test("object create retains its original retry after unknown then forbidden under the shared guard", async () => {
  const attempts: { key: string | null; body: unknown }[] = [];
  const f = await fixture(async (request) => {
    if (request.method !== "POST" || !request.url.endsWith("/objects")) return;
    attempts.push({ key: request.headers.get("Idempotency-Key"), body: await request.json() });
    if (attempts.length === 1) throw new Error("unknown");
    if (attempts.length === 2)
      return Response.json({ error: { code: "forbidden", message: "forbidden" } }, { status: 403 });
    return Response.json({
      ...item(),
      name: "原始物件",
      type: "work",
      quantity: "1",
      unit: "SET",
      completedQuantity: "0",
      status: "not_started",
    });
  });
  try {
    await f.click("物件");
    await f.click("新增物件");
    await f.fill("物件名稱", "原始物件");
    await f.click("建立物件");
    await f.click("重試原物件建立請求");
    assert.equal(
      document
        .querySelector<HTMLButtonElement>('[aria-label="問題"]')!
        .getAttribute("aria-disabled") === "true",
      true,
    );
    await f.click("重試原物件建立請求");
    assert.equal(attempts.length, 3);
    assert.deepEqual(attempts[0], attempts[1]);
    assert.deepEqual(attempts[0], attempts[2]);
  } finally {
    await f.dispose();
  }
});

const comment = (overrides = {}) => ({
  id: "c".repeat(32),
  canEdit: true,
  author: { handle: "alice", displayName: "Alice" },
  body: "原留言",
  version: 1,
  createdAt: "2026-11-01T00:00:00Z",
  ...overrides,
});

test("comment pagination preserves an edit and failed-page retry; switching comments confirms discarding", async () => {
  let fail = true,
    reads = 0,
    writes = 0;
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      writes++;
      assert.equal((await request.json()).expectedVersion, 1);
      return Response.json(comment({ id: "d".repeat(32), body: "伺服器確認的修改", version: 2 }));
    }
    if (!new URL(request.url).pathname.endsWith("/comments")) return;
    reads++;
    if (new URL(request.url).searchParams.has("cursor")) {
      if (fail) {
        fail = false;
        return Response.json(
          { error: { code: "unavailable", message: "下一頁讀取失敗" } },
          { status: 503 },
        );
      }
      return Response.json({
        items: [comment({ id: "d".repeat(32), body: "另一則留言" })],
        nextCursor: "",
      });
    }
    return Response.json({ items: [comment()], nextCursor: "page2" });
  });
  try {
    await f.click("討論");
    await f.click("#1 測試項目");
    await f.click("編輯留言");
    await f.fill("編輯自己的留言", "未儲存修改");
    for (let i = 0; i < 2; i++) {
      await f.click("載入更多留言");
      assert.ok(
        [...document.querySelectorAll("textarea")].some((node) => node.value === "未儲存修改"),
      );
      assert.equal(document.querySelector("[role=alertdialog]"), null);
    }
    await act(async () => {
      [...document.querySelectorAll<HTMLButtonElement>("button")]
        .filter((node) => node.textContent === "編輯留言")[1]
        .click();
      await flush();
    });
    assert.ok(document.querySelector("[role=alertdialog]"));
    await f.click("繼續編輯");
    assert.ok(
      [...document.querySelectorAll("textarea")].some((node) => node.value === "未儲存修改"),
    );
    await act(async () => {
      [...document.querySelectorAll<HTMLButtonElement>("button")]
        .filter((node) => node.textContent === "編輯留言")[1]
        .click();
      await flush();
    });
    await f.click("放棄修改");
    assert.ok(
      [...document.querySelectorAll("textarea")].some((node) => node.value === "另一則留言"),
    );
    await f.fill("編輯自己的留言", "修改第二頁留言");
    const readsBeforeSave = reads;
    await f.click("儲存留言");
    assert.equal(writes, 1);
    assert.equal(reads, readsBeforeSave);
    assert.match(document.body.textContent!, /伺服器確認的修改/);
    assert.match(document.body.textContent!, /原留言/);
  } finally {
    await f.dispose();
  }
});

test("a comments page already in flight cannot overwrite a successful edit", async () => {
  let updated = false,
    firstPageReads = 0;
  let finishPage!: (response: Response) => void;
  const stalePage = new Promise<Response>((resolve) => {
    finishPage = resolve;
  });
  const edited = comment({ body: "已更新的留言", version: 2 });
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      updated = true;
      return Response.json(edited);
    }
    const url = new URL(request.url);
    if (!url.pathname.endsWith("/comments")) return;
    if (url.searchParams.has("cursor")) return stalePage;
    firstPageReads++;
    return Response.json({ items: [updated ? edited : comment()], nextCursor: "page2" });
  });
  try {
    await f.click("討論");
    await f.click("#1 測試項目");
    await f.click("編輯留言");
    await f.fill("編輯自己的留言", "修改");
    await f.click("載入更多留言");
    const before = firstPageReads;
    await f.click("儲存留言");
    assert.equal(firstPageReads, before + 1);
    await act(async () => {
      finishPage(Response.json({ items: [comment({ body: "過期的留言" })], nextCursor: "" }));
      await flush();
    });
    assert.match(document.body.textContent!, /已更新的留言/);
    assert.doesNotMatch(document.body.textContent!, /過期的留言/);
  } finally {
    await f.dispose();
  }
});

test("unconfirmed comment update stays locked across unrelated pages and resolves only when its target is read", async () => {
  let recovering = false,
    reads = 0;
  const f = await fixture(async (request) => {
    if (request.method === "PATCH") {
      recovering = true;
      throw new Error("update outcome unknown");
    }
    if (!new URL(request.url).pathname.endsWith("/comments")) return;
    reads++;
    if (!recovering) return Response.json({ items: [comment()], nextCursor: "page2" });
    const cursor = new URL(request.url).searchParams.get("cursor");
    return cursor === "target"
      ? Response.json({
          items: [comment({ body: "伺服器確認的內容", version: 2 })],
          nextCursor: "",
        })
      : Response.json({
          items: [comment({ id: "d".repeat(32), body: "其他頁的留言" })],
          nextCursor: "target",
        });
  });
  try {
    await f.click("討論");
    await f.click("#1 測試項目");
    await f.click("編輯留言");
    await f.fill("編輯自己的留言", "可能已提交的修改");
    await f.click("儲存留言");
    const tab = () => document.querySelector<HTMLButtonElement>('[aria-label="問題"]')!;
    assert.equal(tab().getAttribute("aria-disabled") === "true", true);
    await f.click("載入更多留言");
    assert.equal(tab().getAttribute("aria-disabled") === "true", true);
    assert.ok(
      [...document.querySelectorAll("textarea")].some((node) => node.value === "可能已提交的修改"),
    );
    await f.click("重新載入留言");
    assert.equal(tab().getAttribute("aria-disabled") === "true", true);
    assert.equal(document.querySelector("[role=alertdialog]"), null);
    await f.click("載入更多留言");
    assert.equal(tab().getAttribute("aria-disabled") === "true", false);
    assert.ok(
      [...document.querySelectorAll("textarea")].some((node) => node.value === "伺服器確認的內容"),
    );
    assert.equal(reads, 4);
  } finally {
    await f.dispose();
  }
});

test("Wiki creation retries the same request and conflicting edits preserve the draft", async () => {
  const attempts: string[] = [],
    versions: number[] = [];
  const response = (version: number) =>
    Response.json({
      id,
      title: "巡檢",
      body: "原文",
      version,
      author: { handle: "alice", displayName: "Alice" },
      updatedAt: "2026-11-19T00:00:00Z",
    });
  const f = await fixture(async (req) => {
    if (!req.url.includes("/wiki-pages")) return;
    if (req.method === "POST") {
      attempts.push(req.headers.get("Idempotency-Key") + " " + (await req.text()));
      if (attempts.length === 1) throw new Error("network lost");
      return response(1);
    }
    if (req.method === "PATCH") {
      versions.push((await req.json()).expectedVersion);
      if (versions.length === 1)
        return Response.json(
          { error: { code: "conflict", message: "版本已更新" } },
          { status: 409 },
        );
      if (versions.length === 2)
        return Response.json(
          { error: { code: "unavailable", retrySameRequest: true, message: "結果待確認" } },
          { status: 503 },
        );
      return response(3);
    }
    if (req.url.endsWith(id)) return response(versions.length ? 2 : 1);
    return Response.json({ items: [], nextCursor: "" });
  });
  try {
    await f.click("Wiki");
    await f.click("建立頁面");
    await f.fill("標題", "巡檢");
    await f.fill("Markdown 內容", "原文");
    await f.click("儲存");
    await f.click("重試原建立請求");
    assert.equal(attempts.length, 2);
    assert.equal(attempts[0], attempts[1]);
    const permanent = [...document.querySelectorAll("a")].find(
      (a) => a.textContent === "此頁永久連結",
    );
    assert.equal(new URL(permanent!.href).searchParams.get("wiki"), id);
    await f.click("編輯");
    await f.fill("Markdown 內容", "我的修訂");
    const comparison = () =>
      [...document.querySelectorAll<HTMLButtonElement>("button")].find((button) =>
        button.textContent?.startsWith("對照第"),
      )!;
    assert.equal(comparison().type, "button");
    assert.equal(
      comparison().getAttribute("aria-expanded"),
      "false",
      "comparison starts collapsed",
    );
    comparison().focus();
    await f.click("對照第 1 版 · 巡檢");
    assert.equal(comparison().getAttribute("aria-expanded"), "true");
    assert.match(
      document.getElementById(comparison().getAttribute("aria-controls")!)!.textContent!,
      /原文/,
    );
    assert.equal(document.activeElement, comparison(), "toggle retains keyboard focus");
    await f.click("對照第 1 版 · 巡檢");
    assert.equal(comparison().getAttribute("aria-expanded"), "false");
    assert.equal(
      document.querySelector("textarea")?.value,
      "我的修訂",
      "collapse cannot discard the editor draft",
    );
    assert.equal(attempts.length, 2);
    assert.deepEqual(versions, [], "comparison toggles must not submit the form");
    await f.click("對照第 1 版 · 巡檢");
    await f.click("儲存");
    await f.click("讀取目前版本以比對");
    assert.equal(document.querySelector("textarea")?.value, "我的修訂");
    assert.match(comparison().textContent!, /對照第 2 版/);
    assert.equal(
      comparison().getAttribute("aria-expanded"),
      "false",
      "a fresh server version resets comparison state",
    );
    await f.click("儲存");
    assert.deepEqual(versions, [1, 2]);
    assert.equal(document.querySelector("textarea")?.disabled, true);
    await f.click("讀取目前版本以比對");
    assert.equal(document.querySelector("textarea")?.value, "我的修訂");
    assert.equal(document.querySelector("textarea")?.disabled, false);
    await f.click("儲存");
    assert.deepEqual(versions, [1, 2, 2]);
  } finally {
    await f.dispose();
  }
});

test("issue editing follows the response capability even when the displayed creator matches", async () => {
  const f = await fixture(async (request) => {
    if (new URL(request.url).pathname.endsWith("/issues")) {
      return Response.json({ items: [item({ canEdit: false })], nextCursor: "" });
    }
  });
  try {
    await f.click("問題");
    assert.match(document.body.textContent!, /測試項目/);
    assert.equal(document.querySelector('[aria-label="編輯問題：測試項目"]'), null);
  } finally {
    await f.dispose();
  }
});

test("an interrupted label rename keeps its original target through a later denial", async () => {
  const bodies: unknown[] = [];
  const f = await fixture(async (request) => {
    if (request.method === "GET" && request.url.endsWith("/labels"))
      return Response.json({ items: [{ id, name: "原名稱" }], nextCursor: "" });
    if (request.method !== "PATCH") return;
    bodies.push(await request.json());
    if (bodies.length === 1) throw new Error("connection lost");
    if (bodies.length === 2)
      return Response.json(
        { error: { code: "forbidden", message: "權限已變更", retrySameRequest: false } },
        { status: 403 },
      );
    return Response.json({ id, name: "新名稱" });
  });
  try {
    await f.click("標籤");
    await f.click("改名");
    await f.fill("標籤名稱", "新名稱");
    await f.click("儲存新名稱");
    await f.click("重試改名");
    assert.equal(
      document
        .querySelector<HTMLButtonElement>('[aria-label="物件"]')!
        .getAttribute("aria-disabled") === "true",
      true,
    );
    await f.click("重試改名");
    assert.deepEqual(bodies, Array(3).fill({ name: "新名稱", expectedName: "原名稱" }));
  } finally {
    await f.dispose();
  }
});

test("issue assignment controls follow triage independently of authorship", async () => {
  for (const canTriage of [false, true]) {
    const one = "11111111-1111-4111-8111-111111111111";
    const two = "22222222-2222-4222-8222-222222222222";
    let assigneeIds: string[] = [];
    let version = 1;
    const f = await fixture(
      async (request) => {
        if (!new URL(request.url).pathname.endsWith("/issues/" + id)) return;
        if (request.method === "PATCH") {
          const body = await request.json();
          assert.equal(body.expectedVersion, version);
          assert.ok(Array.isArray(body.assigneeIds));
          assigneeIds = body.assigneeIds;
          version++;
        }
        return Response.json(
          item({ canEdit: false, assigneeIds: canTriage ? assigneeIds : undefined, version }),
        );
      },
      false,
      canTriage,
    );
    try {
      await f.click("問題");
      for (const target of [[two, one], [two], []]) {
        await f.click("#1 測試項目");
        const editor = document.querySelector('[aria-label="問題編輯"]')!;
        assert.equal(!!editor.querySelector('textarea[placeholder*="解除所有指派"]'), canTriage);
        if (!canTriage) {
          assert.equal(editor.querySelector('[aria-label="分類標籤"]'), null);
          assert.doesNotMatch(editor.textContent!, /所屬里程碑/);
          assert.doesNotMatch(editor.textContent!, /儲存變更/);
          break;
        }
        await f.fill("負責人", target.join("\n"));
        await f.click("儲存變更");
        assert.deepEqual(assigneeIds, [...target].sort());
      }
    } finally {
      await f.dispose();
    }
  }
});

test("issue assignment omits unchanged sets, rejects invalid sets and compares a conflict before resubmission", async () => {
  const first = "11111111-1111-4111-8111-111111111111",
    second = "22222222-2222-4222-8222-222222222222";
  let latest = [first, second];
  let version = 1;
  const writes: Array<{ assigneeIds?: string[]; expectedVersion: number }> = [];
  const f = await fixture(
    async (r) => {
      if (!new URL(r.url).pathname.endsWith("/issues/" + id)) return;
      if (r.method === "PATCH") {
        const body = await r.json();
        writes.push(body);
        if (writes.length === 2) {
          latest = [second];
          version++;
          return Response.json(
            { error: { code: "conflict", message: "版本已變更" } },
            { status: 409 },
          );
        }
        version++;
        if (body.assigneeIds) latest = body.assigneeIds;
      }
      return Response.json(item({ version, assigneeIds: latest }));
    },
    false,
    true,
  );
  try {
    await f.click("問題");
    await f.click("#1 測試項目");
    for (const invalid of [
      first + "\n" + first,
      "not-an-account",
      Array.from({ length: 11 }, () => crypto.randomUUID()).join("\n"),
    ]) {
      await f.fill("負責人", invalid);
      await f.click("儲存內容");
      assert.equal(writes.length, 0);
      assert.match(document.body.textContent!, /不重複的站內使用者 ID/);
    }
    await f.fill("負責人", second + "\n" + first);
    await f.fill("標題", "更新標題");
    await f.click("儲存內容");
    assert.equal(Object.hasOwn(writes[0], "assigneeIds"), false);
    await f.click("#1 測試項目");
    await f.fill("負責人", first);
    await f.click("儲存內容");
    await f.click("重新讀取問題");
    await f.click("放棄修改");
    assert.match(document.body.textContent!, new RegExp("待新增：" + first));
    assert.match(document.body.textContent!, new RegExp("待移除：" + second));
    assert.equal(writes.length, 2);
    await f.fill("負責人", first);
    await f.click("儲存內容");
    assert.deepEqual(
      writes.map((w) => w.expectedVersion),
      [1, 2, 3],
    );
    assert.deepEqual(latest, [first]);
  } finally {
    await f.dispose();
  }
});

test("issue lifecycle follows current author or triage authority", async () => {
  for (const [author, triage] of [
    [false, false],
    [true, false],
    [false, true],
  ]) {
    let state = "open",
      reason = "",
      version = 1;
    const f = await fixture(
      async (request) => {
        if (!new URL(request.url).pathname.endsWith("/issues/" + id)) return;
        if (request.method === "PATCH") {
          const body = await request.json();
          assert.equal(body.expectedVersion, version);
          state = body.state;
          reason = body.closeReason ?? "";
          version++;
        }
        return Response.json(item({ canEdit: author, state, closeReason: reason, version }));
      },
      false,
      triage,
    );
    try {
      await f.click("問題");
      for (const [action, expectedState, expectedReason] of [
        ["以已完成結案", "closed", "completed"],
        ["改為不計畫處理結案", "closed", "not_planned"],
        ["重新開啟", "open", ""],
      ]) {
        await f.click("#1 測試項目");
        if (!author && !triage) {
          assert.doesNotMatch(
            document.querySelector('[aria-label="問題編輯"]')!.textContent!,
            /以已完成結案|重新開啟|改為不計畫處理結案/,
          );
          break;
        }
        await f.click(action);
        assert.deepEqual([state, reason], [expectedState, expectedReason]);
      }
    } finally {
      await f.dispose();
    }
  }
});

test("Wiki readers can open a listed page and its history without edit controls", async () => {
  const page = item({ title: "讀取測試", body: "可見正文" });
  const handle = async (req: Request) => {
    const path = new URL(req.url).pathname;
    if (!path.includes("/wiki-pages")) return;
    assert.equal(req.method, "GET");
    if (path.endsWith("/revisions")) return Response.json({ items: [page], nextCursor: "" });
    if (path.endsWith(id)) return Response.json(page);
    return Response.json({ items: [page], nextCursor: "" });
  };
  const list = await fixture(handle, false, false, false);
  let href: string;
  try {
    await list.click("Wiki");
    const link = [...document.querySelectorAll("a")].find((a) => a.textContent === page.title);
    assert.ok(link);
    href = link.href;
    assert.doesNotMatch(document.body.textContent!, /建立頁面/);
  } finally {
    await list.dispose();
  }
  const detail = await fixture(handle, false, false, false, href);
  try {
    assert.match(document.body.textContent!, /可見正文/);
    assert.ok(![...document.querySelectorAll("button")].some((b) => b.textContent === "編輯"));
    await detail.click("版本歷史");
    assert.match(document.body.textContent!, /第 2 版 · 讀取測試/);
  } finally {
    await detail.dispose();
  }
});

test("issue classifications follow triage across add, replace and remove", async () => {
  const label = "c".repeat(32),
    first = "d".repeat(32),
    second = "e".repeat(32);
  let labelIds: string[] = [],
    milestoneId: string | null = null,
    version = 1;
  const f = await fixture(
    async (request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/labels"))
        return Response.json({ items: [{ id: label, name: "驗收" }], nextCursor: "" });
      if (path.endsWith("/milestones"))
        return Response.json({
          items: [
            { id: first, title: "一期" },
            { id: second, title: "二期" },
          ],
          nextCursor: "",
        });
      if (!path.endsWith("/issues/" + id)) return;
      if (request.method === "PATCH") {
        const body = await request.json();
        assert.equal(body.expectedVersion, version++);
        labelIds = body.labelIds;
        milestoneId = body.milestoneId;
      }
      return Response.json(item({ canEdit: false, labelIds, milestoneId, version }));
    },
    false,
    true,
  );
  try {
    await f.click("問題");
    for (const [index, target] of [first, second, ""].entries()) {
      await f.click("#1 測試項目");
      await act(async () => {
        const editor = document.querySelector('[aria-label="問題編輯"]')!;
        const select = [...editor.querySelectorAll("select")].find((s) =>
          s.querySelector('option[value="' + first + '"]'),
        )!;
        select.value = target;
        select.dispatchEvent(new Event("change", { bubbles: true }));
        if (index !== 1) editor.querySelector<HTMLElement>('[role="checkbox"]')!.click();
        await flush();
      });
      await f.click("儲存變更");
      assert.equal(milestoneId, target || null);
      assert.deepEqual(labelIds, index === 2 ? [] : [label]);
    }
  } finally {
    await f.dispose();
  }
});

test("label and milestone controls follow repository moderation access", async () => {
  for (const moderate of [false, true]) {
    let state = "open",
      version = 1;
    const f = await fixture(
      async (req) => {
        const path = new URL(req.url).pathname;
        if (path.endsWith("/labels"))
          return Response.json({ items: [{ id, name: "風險" }], nextCursor: "" });
        const row = () => item({ canEdit: moderate, state, version });
        if (path.endsWith("/milestones")) return Response.json({ items: [row()], nextCursor: "" });
        if (path.endsWith("/milestones/" + id)) {
          if (req.method === "PATCH") {
            assert.ok(moderate);
            const change = await req.json();
            assert.equal(change.expectedVersion, version++);
            state = change.state;
          }
          return Response.json(row());
        }
      },
      false,
      false,
      false,
      undefined,
      moderate,
    );
    try {
      await f.click("標籤");
      assert.match(document.body.textContent!, /風險/);
      const button = (text: string) =>
        [...document.querySelectorAll("button")].find((b) => b.textContent === text);
      assert.equal(Boolean(button("建立標籤")), moderate);
      assert.equal(button("改名")?.disabled, !moderate);
      await f.click("里程碑");
      assert.equal(Boolean(button("新增里程碑")), moderate);
      for (const [label, next] of [
        ["標記完成", "completed"],
        ["重新開啟", "open"],
      ]) {
        await f.click("測試項目");
        assert.equal(Boolean(button("儲存內容")), moderate);
        assert.equal(Boolean(button(label)), moderate);
        if (!moderate) break;
        await f.click(label);
        assert.equal(state, next);
      }
    } finally {
      await f.dispose();
    }
  }
});

test("published statistics remain readable when the server omits the linked project count", async () => {
  const f = await workflowFixture(
    <RepositoryInsightsView repositoryId={rid} />,
    "",
    async (request, next) => {
      if (!new URL(request.url).pathname.endsWith("/statistics")) return next(request);
      return Response.json({
        repositoryId: rid,
        openIssues: 5,
        closedIssues: 0,
        discussions: 0,
        milestones: 0,

        observedAt: "2026-12-01T01:00:00Z",
      });
    },
  );
  try {
    const stats = document.querySelector('[aria-label="儲存庫統計"]');
    assert.ok(stats?.querySelector('[aria-label="所有開啟問題：5"]'));
    assert.ok(stats?.querySelector('[aria-label="連結專案：未提供"]'));
    assert.ok(stats?.querySelector('[aria-label="已關閉問題：0"]'));
  } finally {
    await f.dispose();
  }
});

for (const visible of [true, false]) {
  test(`repository statistics follow the selected repository and access: ${visible}`, async () => {
    const requests: string[] = [];
    const f = await workflowFixture(
      <RepositoryInsightsView repositoryId={rid} />,
      "",
      async (request, next) => {
        const path = new URL(request.url).pathname;
        if (!path.endsWith("/statistics")) return next(request);
        requests.push(path);
        return visible
          ? Response.json({
              openIssues: 7,
              linkedProjects: 1,
              closedIssues: 0,
              discussions: 0,
              milestones: 0,

              observedAt: "2026-12-01T01:00:00Z",
            })
          : Response.json(
              { error: { code: "not_found", message: "找不到儲存庫" } },
              { status: 404 },
            );
      },
    );
    try {
      const stats = document.querySelector('[aria-label="儲存庫統計"]');
      assert.equal(Boolean(stats), visible);
      assert.deepEqual(requests, [`/api/v1/repositories/${rid}/statistics`]);
      if (visible) {
        assert.ok(stats?.querySelector('[aria-label="所有開啟問題：7"]'));
      } else {
        assert.match(document.body.textContent!, /找不到儲存庫/);
        const retry = [...document.querySelectorAll("button")].find(
          (button) => button.textContent === "重試讀取",
        );
        assert.ok(retry);
        await act(async () => {
          pressButton(retry);
          await flushWorkflow();
        });
        assert.equal(requests.length, 2);
        assert.equal(document.querySelector('[aria-label="儲存庫統計"]'), null);
      }
    } finally {
      await f.dispose();
    }
  });
}

for (const ownerType of ["USER", "ORGANIZATION"] as const) {
  test(`repository creation preserves the target and owner across an uncertain retry: ${ownerType}`, async () => {
    const actor = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
    const organization = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
    const opened: string[] = [],
      writes: { path: string; body: unknown }[] = [];
    const f = await workflowFixture(
      <CreateRepository actor={actor} open={(id) => opened.push(id)} />,
      "",
      async (request, next) => {
        if (request.method !== "PUT") return next(request);
        writes.push({ path: new URL(request.url).pathname, body: await request.json() });
        if (writes.length === 1) throw new Error("response lost");
        if (writes.length === 2)
          return Response.json(
            { error: { code: "not_found", message: "目前無權建立" } },
            { status: 404 },
          );
        return new Response(null, { status: 204 });
      },
    );
    try {
      const form = document.querySelector("form")!;
      await act(async () => {
        form.querySelector<HTMLInputElement>('input[name="name"]')!.value = "工程庫";
        form.querySelector<HTMLInputElement>('input[name="slug"]')!.value = "project-files";
        if (ownerType === "ORGANIZATION") {
          const select = form.querySelector<HTMLSelectElement>('select[name="owner"]')!;
          select.value = "organization";
          select.dispatchEvent(new window.Event("change", { bubbles: true }));
        }
        await flushWorkflow();
      });
      if (ownerType === "ORGANIZATION")
        form.querySelector<HTMLInputElement>('input[name="organizationId"]')!.value = organization;
      const submit = async () => {
        await act(async () => {
          pressButton(form.querySelector("button")!);
          await flushWorkflow();
        });
      };
      await submit();
      assert.equal(writes.length, 1);
      assert.deepEqual(writes[0].body, {
        name: "工程庫",
        slug: "project-files",
        ownerType,
        ownerId: ownerType === "USER" ? actor : organization,
      });
      assert.match(writes[0].path, /^\/api\/v1\/repositories\/[a-f0-9]{32}$/);
      await submit();
      assert.deepEqual(writes[1], writes[0]);
      assert.match(form.textContent!, /目前無權建立/);
      assert.deepEqual(opened, []);
      await submit();
      assert.deepEqual(writes[2], writes[0]);
      assert.deepEqual(opened, [writes[0].path.split("/").at(-1)]);
    } finally {
      await f.dispose();
    }
  });
}

test("repository creation lets the owner edit a rejected slug", async () => {
  const writes: string[] = [];
  const opened: string[] = [];
  const f = await workflowFixture(
    <CreateRepository
      actor="aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
      open={(id) => opened.push(id)}
    />,
    "",
    async (request, next) => {
      if (request.method !== "PUT") return next(request);
      const { slug } = (await request.json()) as { slug: string };
      writes.push(slug);
      if (slug === "already-used")
        return Response.json(
          {
            error: {
              code: "repository_slug_taken",
              message: "此擁有者已使用這個網址名稱。",
              retrySameRequest: false,
            },
          },
          { status: 409 },
        );
      return new Response(null, { status: 204 });
    },
  );
  try {
    const form = document.querySelector("form")!;
    const slug = form.querySelector<HTMLInputElement>('input[name="slug"]')!;
    form.querySelector<HTMLInputElement>('input[name="name"]')!.value = "工程庫";
    await act(async () => {
      slug.value = "already-used";
      pressButton(form.querySelector("button")!);
      await flushWorkflow();
    });
    assert.match(form.textContent!, /已使用這個網址名稱/);
    assert.deepEqual(opened, []);
    assert.equal(slug.matches(":disabled"), false);
    await act(async () => {
      slug.value = "another-name";
      pressButton(form.querySelector("button")!);
      await flushWorkflow();
    });
    assert.deepEqual(writes, ["already-used", "another-name"]);
    assert.equal(opened.length, 1);
  } finally {
    await f.dispose();
  }
});

test("numbered repository resolution cannot replace the URL after logout", async () => {
  const owner = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa";
  const oldLocation = `/u/${owner}/former-name/issues/1`;
  const canonicalUrl = `/u/${owner}/current-name/issues/1`;
  let respond!: (value: Response) => void;
  const pending = new Promise<Response>((resolve) => {
    respond = resolve;
  });
  const lookup = `/api/v1/owners/user/${owner}/repositories/former-name/issues/1`;
  function Probe() {
    const repository = useRepositories();
    return <output id="location-id">{repository.resourceLocation?.id}</output>;
  }
  const f = await workflowFixture(
    <RepositoryProvider workflow="repositories">
      <Probe />
    </RepositoryProvider>,
    "?liff.state=" + encodeURIComponent(oldLocation),
    async (request, next) => (new URL(request.url).pathname === lookup ? pending : next(request)),
  );
  try {
    assert.ok(f.requests.some((request) => new URL(request.url).pathname === lookup));
    const original = window.location.href;
    await f.click("logout");
    await act(async () => {
      respond(Response.json({ id, repositoryId: rid, canonicalUrl }));
      await flushWorkflow();
    });
    assert.equal(window.location.href, original);
    assert.equal(f.node("location-id").textContent, "");
    assert.equal(
      f.requests.some((request) => new URL(request.url).pathname === `/api/v1/repositories/${rid}`),
      false,
    );
  } finally {
    await f.dispose();
  }
});

for (const action of ["author", "triage", "reader"] as const) {
  test(`discussion edit capabilities keep content and classification separate: ${action}`, async () => {
    const labelId = "c".repeat(32);
    const patches: Record<string, unknown>[] = [];
    const original = item({ canEdit: action === "author", labelIds: [], version: 2 });
    const f = await fixture(
      async (request) => {
        const path = new URL(request.url).pathname;
        if (path.endsWith("/labels"))
          return Response.json({ items: [{ id: labelId, name: "現場" }], nextCursor: "" });
        if (!path.endsWith("/discussions/" + id)) return;
        if (request.method === "PATCH") {
          patches.push(await request.json());
          return Response.json({ ...original, ...patches[0], version: 3 });
        }
        return Response.json(original);
      },
      false,
      action === "triage",
    );
    try {
      await f.click("討論");
      await f.click("#1 測試項目");
      const title = [...document.querySelectorAll("label")]
        .find((label) => label.textContent?.trim() === "標題")
        ?.querySelector("input");
      assert.ok(title);
      assert.equal(title.matches(":disabled"), action !== "author");
      if (action === "author") {
        await f.fill("內容", "作者更新的內容");
        await f.click("儲存內容");
        assert.deepEqual(patches, [
          { title: "測試項目", body: "作者更新的內容", expectedVersion: 2 },
        ]);
      } else if (action === "triage") {
        await act(async () => {
          const label = document.querySelector<HTMLElement>('[role="checkbox"]');
          assert.ok(label);
          label.click();
          await flush();
        });
        await f.click("儲存分類");
        assert.deepEqual(patches, [
          { title: "測試項目", body: "原內容", labelIds: [labelId], expectedVersion: 2 },
        ]);
      } else {
        assert.ok(
          [...document.querySelectorAll("button")].every(
            (button) => !["儲存內容", "儲存分類"].includes(button.textContent?.trim() ?? ""),
          ),
        );
        assert.deepEqual(patches, []);
      }
    } finally {
      await f.dispose();
    }
  });
}

test("organization owner filters repository collaborators and clears stale results", async () => {
  const member = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
  const guest = "cccccccc-cccc-4ccc-8ccc-cccccccccccc";
  const f = await fixture(
    async (req) => {
      const url = new URL(req.url);
      const row = (userId: string) => ({ userId, role: "write", version: "a".repeat(64) });
      if (url.pathname.endsWith("/collaborations"))
        return Response.json({ items: [row(member), row(guest)] });
      if (url.pathname === `/api/v1/repositories/${rid}/invitations`) {
        assert.equal(req.method, "POST");
        assert.match(req.headers.get("Idempotency-Key") ?? "", /^[0-9a-f-]{36}$/);
        assert.deepEqual(await req.json(), { handle: "external-engineer", role: "read" });
        return Response.json({ code: "x".repeat(43) });
      }
      if (url.pathname === `/api/v1/organizations/${rid}/outside-collaborators`) {
        assert.equal(url.searchParams.get("repositoryId"), rid);
        return Response.json({ items: [row(guest)] });
      }
    },
    false,
    false,
    false,
    undefined,
    false,
    true,
  );
  try {
    await f.click("管理協作者");
    assert.match(document.body.textContent!, new RegExp(member));
    await act(async () => {
      const select = [...document.querySelectorAll("select")].find((el) =>
        [...el.options].some((o) => o.value === "outside"),
      )!;
      select.value = "outside";
      select.dispatchEvent(new Event("change", { bubbles: true }));
      await flush();
    });
    assert.doesNotMatch(document.body.textContent!, new RegExp(member));
    assert.match(document.body.textContent!, new RegExp(guest));
    await f.fill("受邀者公開帳號名稱", "external-engineer");
    await f.click("建立具名邀請");
    assert.match(document.body.textContent!, /邀請碼 x{43}/);
    assert.doesNotMatch(document.body.textContent!, new RegExp(member));
  } finally {
    await f.dispose();
  }
});

test("repository collaboration overview lists, grants, changes and revokes through the generated client", async () => {
  const userId = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb";
  const paths = `/api/v1/repositories/${rid}/collaborations`;
  let row: { userId: string; role: string; version: string } | null = null;
  const grants: { userId: string; role: string; requestId: string }[] = [];
  let reads = 0;
  const f = await fixture(
    async (req) => {
      const path = new URL(req.url).pathname;
      if (path === paths && req.method === "GET") {
        reads++;
        return Response.json({ items: row ? [row] : [] });
      }
      if (path === paths && req.method === "POST") {
        assert.equal(req.headers.get("x-csrf-token"), "c".repeat(43));
        const body = await req.json();
        grants.push(body);
        assert.equal(body.userId, userId);
        assert.equal(body.role, "read");
        row = { userId, role: "read", version: "a".repeat(64) };
        if (grants.length === 1) throw new Error("response lost after commit");
        return new Response(null, { status: 204 });
      }
      if (path === `${paths}/${userId}` && req.method === "PATCH") {
        const body = await req.json();
        assert.equal(body.expectedVersion, "a".repeat(64));
        assert.equal(body.role, "admin");
        row = { userId, role: "admin", version: "b".repeat(64) };
        return new Response(null, { status: 204 });
      }
      if (path === `${paths}/${userId}/revoke` && req.method === "POST") {
        const body = await req.json();
        assert.equal(body.expectedVersion, "b".repeat(64));
        row = null;
        return new Response(null, { status: 204 });
      }
    },
    false,
    false,
    false,
    undefined,
    false,
    true,
  );
  try {
    assert.equal(reads, 0);
    await f.click("管理協作者");
    assert.match(document.body.textContent!, /目前沒有協作者/);
    await f.fill("協作者帳號 ID", userId);
    await f.click("授予協作權");
    assert.match(document.body.textContent!, /結果待確認/);
    await f.click("重試原操作");
    assert.equal(grants.length, 2);
    assert.deepEqual(grants[0], grants[1]);
    assert.match(grants[0].requestId, /^[a-f0-9-]{36}$/);
    assert.match(document.body.textContent!, new RegExp(userId));
    await f.click("變更角色");
    const role = document.querySelector<HTMLSelectElement>("li select[name=role]")!;
    assert.deepEqual(
      [...role.options].map((option) => option.value),
      ["read", "triage", "moderate", "write", "maintain", "admin"],
    );
    await act(async () => {
      role.value = "admin";
      role.form!.requestSubmit();
      await flush();
    });
    assert.match(document.body.textContent!, /已變更協作角色/);
    await f.click("撤回");
    await act(async () => {
      const confirm = document.querySelector<HTMLInputElement>("li input[type=checkbox]")!;
      confirm.click();
      confirm.form!.requestSubmit();
      await flush();
    });
    assert.match(document.body.textContent!, /已撤回協作/);
    assert.doesNotMatch(document.body.textContent!, new RegExp(userId));
    assert.ok(reads >= 4);
  } finally {
    await f.dispose();
  }
});

test("repository collaboration withholds management and clears a previously loaded roster after denial", async () => {
  const userId = "cccccccc-cccc-4ccc-8ccc-cccccccccccc";
  let reads = 0;
  const handle = async (req: Request) => {
    if (!new URL(req.url).pathname.endsWith("/collaborations")) return;
    if (++reads === 1)
      return Response.json({ items: [{ userId, role: "admin", version: "a".repeat(64) }] });
    return Response.json(
      { error: { code: "not_found", message: "找不到此空間。" } },
      { status: 404 },
    );
  };
  const withoutAccess = await fixture(handle);
  try {
    await withoutAccess.click("管理協作者");
    assert.doesNotMatch(document.body.textContent!, /授予協作權/);
    assert.match(document.body.textContent!, /目前無法管理/);
    assert.equal(reads, 0);
  } finally {
    await withoutAccess.dispose();
  }

  const owner = await fixture(handle, false, false, false, undefined, false, true);
  try {
    await owner.click("管理協作者");
    assert.match(document.body.textContent!, new RegExp(userId));
    await owner.click("重新整理協作者");
    assert.match(document.body.textContent!, /目前無法管理/);
    assert.doesNotMatch(document.body.textContent!, new RegExp(userId));
    assert.doesNotMatch(document.body.textContent!, /授予協作權/);
  } finally {
    await owner.dispose();
  }
});
