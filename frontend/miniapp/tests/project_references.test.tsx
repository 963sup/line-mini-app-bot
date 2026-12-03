import React, { act } from "react";

import test from "node:test";
import assert from "node:assert/strict";
import "./sidebar_dom";

import {
  sa,
  sb,
  rid,
  pid,
  project,
  repository,
  flush,
  fixture,
  normal,
  sourceId,
  parentId,
  reference,
  objectSource,
  sourceCatalog,
} from "./project_fixture";
test("Project reference list shows current four typed sources without mixed progress aggregation", async () => {
  const refs = [
    reference({
      sourceType: "object",
      sourceTitle: "最新物件",
      quantity: "10",
      unit: "SET",
      completedQuantity: "3",
      type: "work",
      sourceState: "in_progress",
    }),
    reference({
      id: "2".repeat(32),
      sourceType: "object",
      sourceTitle: "最新子工序",
      quantity: "20",
      unit: "M2",
      type: "non_work",
    }),
    reference({ id: "3".repeat(32), sourceState: "closed" }),
    reference({
      id: "4".repeat(32),
      sourceType: "discussion",
      sourceTitle: "最新討論",
      sourceState: "",
    }),
  ];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) =>
      new URL(request.url).pathname.endsWith("/items")
        ? Response.json({ items: refs, nextCursor: "" })
        : sourceCatalog(request),
  );
  try {
    for (const title of ["最新物件", "最新子工序", "最新問題", "最新討論"])
      assert.ok(document.body.textContent!.includes(title));
    assert.match(document.body.textContent!, /進度：3\/10 SET/);
    assert.match(document.body.textContent!, /來源狀態：已關閉/);
    assert.match(document.body.textContent!, /來源狀態：進行中/);
    assert.match(document.body.textContent!, /進度：不適用/);
    assert.match(document.body.textContent!, /不會修改來源/);
    assert.ok(![...document.querySelectorAll("p")].some((node) => node.textContent === "狀態："));
    assert.equal(
      f.requests.filter((request) => request.method !== "GET").length,
      1,
      "only session creation writes",
    );
  } finally {
    await f.dispose();
  }
});

for (const kind of ["object", "subobject", "issue", "discussion"])
  test(`Project adds ${kind} by source catalog with exact typed identity`, async () => {
    const bodies: Record<string, unknown>[] = [];
    const f = await fixture(
      `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
      async (request) => {
        if (request.method === "POST" && new URL(request.url).pathname.endsWith("/items")) {
          bodies.push(await request.json());
          return Response.json({ ...project, version: 4 });
        }
        return sourceCatalog(request);
      },
    );
    try {
      await f.chooseKind(kind);
      if (kind === "subobject") {
        assert.ok(
          !f.requests.some((request) => new URL(request.url).pathname.endsWith("/subobjects")),
        );
        await f.select("父物件", parentId);
      }
      await f.select("選擇既有", kind === "object" ? parentId : sourceId);
      await f.click("加入專案");
      assert.deepEqual(bodies, [
        {
          sourceRepositoryId: rid,
          sourceType: kind === "subobject" ? "object" : kind,
          sourceId: kind === "object" ? parentId : sourceId,
          expectedVersion: 3,
        },
      ]);
    } finally {
      await f.dispose();
    }
  });

test("unknown reference add retains body after forbidden retry and blocks metadata/Project/Group navigation", async () => {
  const attempts: unknown[] = [];
  let metadataWrites = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (request.method === "POST" && path.endsWith("/items")) {
        attempts.push(await request.json());
        assert.equal(request.headers.get("Idempotency-Key"), null);
        if (attempts.length === 1) throw new Error("unknown");
        if (attempts.length === 2)
          return Response.json(
            { error: { code: "forbidden", message: "forbidden" } },
            { status: 403 },
          );
        return Response.json({ ...project, version: 4 });
      }
      if (request.method === "PATCH") metadataWrites++;
      return sourceCatalog(request);
    },
  );
  try {
    await f.select("選擇既有", sourceId);
    await f.click("加入專案");
    assert.equal(
      [...document.querySelectorAll("button")].some((node) => node.textContent === "重新載入專案"),
      false,
    );
    for (const label of ["Group B", "新增專案"])
      assert.equal(
        [...document.querySelectorAll<HTMLButtonElement>("button")].find(
          (node) => node.textContent === label,
        )!.disabled,
        true,
      );
    await f.click("Group B");
    assert.equal(new URLSearchParams(location.search).get("owner"), sa);
    await act(async () => {
      document
        .querySelector("form")!
        .dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
      await flush();
    });
    assert.equal(metadataWrites, 0);
    await f.click("重試原引用操作");
    assert.equal(
      [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (node) => node.textContent === "Group B",
      )!.disabled,
      true,
    );
    await f.click("重試原引用操作");
    assert.equal(attempts.length, 3);
    assert.deepEqual(attempts[0], attempts[1]);
    assert.deepEqual(attempts[0], attempts[2]);
  } finally {
    await f.dispose();
  }
});

test("unavailable source strips all old display payload but owner can remove reference with frozen retry", async () => {
  const deletes: string[] = [];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/projects/" + pid))
        return Response.json({ ...project, sourceAvailable: false });
      if (request.method === "DELETE") {
        deletes.push(request.url);
        if (deletes.length === 1) throw new Error("unknown");
        return Response.json({ ...project, sourceAvailable: false, version: 4 });
      }
      if (path.endsWith("/items"))
        return Response.json({
          items: [
            reference({
              sourceType: "object",
              sourceUnavailable: true,
              sourceTitle: "不得顯示的舊秘密",
              quantity: "999999",
              unit: "秘密單位",
              completedQuantity: "999",
            }),
          ],
          nextCursor: "",
        });
      return normal(request);
    },
  );
  try {
    assert.ok(!document.body.textContent!.includes("不得顯示的舊秘密"));
    assert.ok(!document.body.textContent!.includes("秘密單位"));
    assert.ok(
      ![...document.querySelectorAll("label")].some((node) =>
        node.textContent?.startsWith("選擇既有"),
      ),
    );
    await f.click("移出專案：不可讀取的物件");
    await f.click("重試原引用操作");
    assert.equal(deletes.length, 2);
    assert.equal(deletes[0], deletes[1]);
    assert.equal(new URL(deletes[0]).searchParams.get("expectedVersion"), "3");
  } finally {
    await f.dispose();
  }
});

test("reference source-kind change synchronously invalidates old selected source", async () => {
  let posts = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      if (request.method === "POST" && new URL(request.url).pathname.endsWith("/items")) posts++;
      return sourceCatalog(request);
    },
  );
  try {
    await f.select("選擇既有", sourceId);
    const add = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
      (node) => node.textContent === "加入專案",
    )!;
    await act(async () => {
      document.querySelector<HTMLButtonElement>('[role="radio"][value="discussion"]')!.click();
      add.click();
      await flush();
    });
    assert.equal(posts, 0);
    assert.equal(
      [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (node) => node.textContent === "加入專案",
      )!.disabled,
      true,
    );
  } finally {
    await f.dispose();
  }
});

test("member reads references while only Project creator receives source selection and removal controls", async () => {
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/projects/" + pid))
        return Response.json({ ...project, canEdit: false, creatorId: "B" });
      if (path.endsWith("/items")) return Response.json({ items: [reference()], nextCursor: "" });
      return normal(request);
    },
  );
  try {
    assert.match(document.body.textContent!, /最新問題/);
    assert.ok(
      ![...document.querySelectorAll("label")].some((node) =>
        node.textContent?.startsWith("選擇既有"),
      ),
    );
    assert.ok(
      ![...document.querySelectorAll("button")].some((node) =>
        node.textContent?.startsWith("移出專案"),
      ),
    );
  } finally {
    await f.dispose();
  }
});

for (const first of ["reference", "metadata"])
  test(`Project metadata and reference write handshake is synchronous (${first} first)`, async () => {
    let references = 0,
      metadata = 0;
    const f = await fixture(
      `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
      async (request) => {
        if (request.method === "POST" && new URL(request.url).pathname.endsWith("/items")) {
          references++;
          throw new Error("unknown reference");
        }
        if (request.method === "PATCH") {
          metadata++;
          throw new Error("unknown metadata");
        }
        return sourceCatalog(request);
      },
    );
    try {
      await f.select("選擇既有", sourceId);
      const add = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (node) => node.textContent === "加入專案",
      )!;
      const form = document.querySelector("form")!;
      await act(async () => {
        if (first === "reference") {
          add.click();
          form.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
        } else {
          form.dispatchEvent(new window.Event("submit", { bubbles: true, cancelable: true }));
          add.click();
        }
        await flush();
      });
      assert.equal(references, first === "reference" ? 1 : 0);
      assert.equal(metadata, first === "metadata" ? 1 : 0);
    } finally {
      await f.dispose();
    }
  });

for (const scope of ["group", "identity"])
  test(`Project reference private payload clears after ${scope} switch and late response`, async () => {
    let release: ((value: Response) => void) | undefined;
    let aborted = false;
    const f = await fixture(
      `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
      async (request, actor) => {
        if (new URL(request.url).pathname.endsWith("/items")) {
          if (actor !== "A") return Response.json({ items: [], nextCursor: "" });
          request.signal.addEventListener("abort", () => {
            aborted = true;
          });
          return new Promise<Response>((resolve) => {
            release = resolve;
          });
        }
        return sourceCatalog(request);
      },
    );
    try {
      if (scope === "group") await f.click("Group B");
      else await f.verifyAs("B");
      assert.equal(aborted, true);
      await act(async () => {
        release?.(
          Response.json({ items: [reference({ sourceTitle: "舊引用秘密" })], nextCursor: "" }),
        );
        await flush();
      });
      assert.ok(!document.body.textContent!.includes("舊引用秘密"));
    } finally {
      await f.dispose();
    }
  });

test("Project reference parent change rejects stale selected child in the same batch", async () => {
  let posts = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (request.method === "POST" && path.endsWith("/items")) posts++;
      if (path.endsWith("/objects") && !new URL(request.url).searchParams.has("parentId"))
        return Response.json({
          items: [objectSource, { ...objectSource, id: "2".repeat(32), name: "另一父物件" }],
          nextCursor: "",
        });
      return sourceCatalog(request);
    },
  );
  try {
    await f.chooseKind("subobject");
    await f.select("父物件", parentId);
    await f.select("選擇既有", sourceId);
    const add = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
      (node) => node.textContent === "加入專案",
    )!;
    await act(async () => {
      const select = [...document.querySelectorAll("label")]
        .find((node) => node.textContent?.startsWith("父物件"))!
        .querySelector("select")!;
      select.value = "2".repeat(32);
      select.dispatchEvent(new window.Event("change", { bubbles: true }));
      add.click();
      await flush();
    });
    assert.equal(posts, 0);
  } finally {
    await f.dispose();
  }
});

test("Project unknown update retains reload control after a failed detail read", async () => {
  let reads = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      if (request.method === "PATCH") throw new Error("unknown update");
      if (new URL(request.url).pathname.endsWith("/projects/" + pid)) {
        reads++;
        if (reads === 2)
          return Response.json(
            { error: { code: "unavailable", message: "暫時讀取失敗" } },
            { status: 503 },
          );
        return Response.json(project);
      }
      return normal(request);
    },
  );
  try {
    await f.click("儲存內容");
    await f.click("重新讀取專案");
    assert.match(document.body.textContent!, /暫時讀取失敗/);
    await f.click("重新讀取專案");
    assert.equal(reads, 3);
    assert.ok(
      [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (button) => button.textContent === "儲存內容",
      )?.disabled === false,
    );
  } finally {
    await f.dispose();
  }
});

test("unknown committed reference can be reconciled after source permission loss and then removed", async () => {
  let present = false,
    posts = 0,
    deletes = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/items") && request.method === "POST") {
        posts++;
        if (posts === 1) {
          present = true;
          throw new Error("committed reply lost");
        }
        return Response.json(
          { error: { code: "forbidden", message: "來源無法存取" } },
          { status: 403 },
        );
      }
      if (path.endsWith("/reference-state")) {
        const query = new URL(request.url).searchParams;
        assert.equal(query.get("sourceId"), sourceId);
        assert.equal(query.get("desiredPresent"), "true");
        return Response.json({ present, matches: present });
      }
      if (request.method === "DELETE") {
        deletes++;
        present = false;
        return Response.json({ ...project, version: 5, sourceAvailable: false });
      }
      if (path.endsWith("/projects/" + pid) && posts)
        return Response.json({ ...project, version: 4, sourceAvailable: false });
      if (path.endsWith("/items"))
        return Response.json({
          items: present
            ? [reference({ sourceUnavailable: true, sourceTitle: "不應顯示的來源" })]
            : [],
          nextCursor: "",
        });
      return sourceCatalog(request);
    },
  );
  try {
    await f.select("選擇既有", sourceId);
    await f.click("加入專案");
    await f.click("重試原引用操作");
    await f.click("核對引用結果");
    assert.equal(posts, 2);
    assert.ok(!document.body.textContent!.includes("不應顯示的來源"));
    await f.click("移出專案：不可讀取的問題");
    assert.equal(deletes, 1);
    assert.equal(present, false);
    assert.equal(
      [...document.querySelectorAll<HTMLButtonElement>("button")].find(
        (button) => button.textContent === "Group B",
      )!.disabled,
      false,
    );
  } finally {
    await f.dispose();
  }
});

test("creator links a repository from a second group before adding its issue", async () => {
  const second = "2".repeat(32);
  const writes: Record<string, unknown>[] = [];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (path === "/api/v1/repositories")
        return Response.json({
          items: [repository, { ...repository, id: second, ownerId: sb, name: "Source B" }],
          nextCursor: "",
        });
      if (request.method === "PATCH" || (request.method === "POST" && path.endsWith("/items"))) {
        writes.push(await request.json());
        return Response.json({
          ...project,
          linkedRepositoryIds: [rid, second],
          version: 3 + writes.length,
        });
      }
      return sourceCatalog(request);
    },
  );
  try {
    await f.select("來源儲存庫", second);
    await f.click("連結此儲存庫");
    assert.equal(writes[0]?.linkRepositoryId, second);
    await f.select("來源儲存庫", second);
    await f.select("選擇既有", sourceId);
    await f.click("加入專案");
    assert.equal(writes[1]?.sourceRepositoryId, second);
    assert.equal(writes[1]?.expectedVersion, 4);
  } finally {
    await f.dispose();
  }
});

for (const action of ["unlink", "progress", "archive"] as const) {
  test(`project ${action} patches only the project and refreshes its references`, async () => {
    const writes: unknown[] = [];
    let refreshed = false;
    const item = reference({ itemStatus: "todo", sourceState: "open" });
    const f = await fixture(
      `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
      async (request) => {
        if (request.method === "PATCH") {
          assert.equal(
            new URL(request.url).pathname,
            `/api/v1/owners/organization/${sa}/projects/${pid}`,
          );
          writes.push(await request.json());
          refreshed = true;
          return Response.json({
            ...project,
            linkedRepositoryIds: action === "unlink" ? [] : [rid],
            version: project.version + 1,
          });
        }
        if (new URL(request.url).pathname.endsWith("/items")) {
          return Response.json({
            items: [
              {
                ...item,
                archived: refreshed && action === "archive",
                itemStatus: refreshed && action === "progress" ? "done" : "todo",
                sourceUnavailable: refreshed && action === "unlink",
              },
            ],
            nextCursor: "",
          });
        }
        return sourceCatalog(request);
      },
    );
    try {
      if (action === "unlink") {
        await f.select("來源儲存庫", rid);
        await f.click("解除儲存庫連結");
      } else if (action === "archive") await f.click("歸檔項目");
      else await f.select("本專案進度", "done");
      assert.deepEqual(writes, [
        {
          title: project.title,
          body: project.body,
          expectedVersion: project.version,
          ...(action === "unlink"
            ? { unlinkRepositoryId: rid }
            : action === "archive"
              ? { itemProgress: { itemId: item.id, status: "todo", archived: true } }
              : { itemProgress: { itemId: item.id, status: "done" } }),
        },
      ]);
      if (action === "unlink") assert.match(document.body.textContent!, /來源目前不可讀取/);
      else {
        const progress = [...document.querySelectorAll("label")]
          .find((label) => label.textContent?.startsWith("本專案進度"))
          ?.querySelector("select");
        assert.equal(progress?.value, action === "archive" ? "todo" : "done");
        if (action === "archive") assert.match(document.body.textContent!, /還原項目/);
        assert.match(document.body.textContent!, /來源狀態：開啟/);
      }
    } finally {
      await f.dispose();
    }
  });
}

test("inspection on a SubObject submits once and reads the saved pending result", async () => {
  const saved = {
    id: "submission",
    note: "配線完成",
    status: "pending",
    submittedBy: "A",
    submittedAt: "2026-11-01T00:00:00Z",
    sourceId,
    sourceRepositoryId: rid,
    sourceVersion: 7,
    sourceType: "object",
  };
  let writes = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (req) => {
      const path = new URL(req.url).pathname;
      if (path.endsWith("/items"))
        return Response.json({
          items: [reference({ sourceType: "object", inspectionMode: "submit_if_empty" })],
          nextCursor: "",
        });
      if (path.endsWith("/inspection-submissions")) {
        if (req.method === "POST") {
          assert.deepEqual(await req.json(), { note: saved.note });
          writes++;
          return Response.json(saved);
        }
        return Response.json(writes ? [saved] : []);
      }
      return sourceCatalog(req);
    },
  );
  try {
    await f.click("查看驗收紀錄");
    const field = [...document.querySelectorAll("label")]
      .find((node) => node.textContent?.startsWith("檢查說明"))!
      .querySelector("textarea")!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(window.HTMLTextAreaElement.prototype, "value")!.set!.call(
        field,
        saved.note,
      );
      field.dispatchEvent(new window.Event("input", { bubbles: true }));
      await flush();
    });
    await f.click("查看驗收紀錄");
    assert.equal(field.value, saved.note);
    await f.click("提交驗收");
    assert.equal(writes, 1);
    await f.click("查看驗收紀錄");
    assert.match(document.body.textContent!, /配線完成.*待審/);
  } finally {
    await f.dispose();
  }
});
