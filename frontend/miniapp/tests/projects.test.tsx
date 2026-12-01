import React, { act } from "react";

import test from "node:test";
import assert from "node:assert/strict";
import "./sidebar_dom";

import {
  sa,
  sb,
  rid,
  pid,
  organizationContext,
  project,
  repository,
  flush,
  fixture,
  normal,
  reference,
  sourceCatalog,
} from "./project_fixture";
test("projects are a sidebar peer and open independently through Group APIs", async () => {
  const f = await fixture("/miniapp/projects", normal);
  try {
    const projectLink = document.querySelector<HTMLAnchorElement>('a[href="/miniapp/projects"]')!;
    const repoLink = Array.from(
      document.querySelectorAll<HTMLButtonElement>("button[aria-expanded]"),
    ).find((button) => button.textContent === "儲存庫")!;
    assert.ok(projectLink);
    assert.ok(repoLink);
    assert.equal(
      projectLink.closest('[data-sidebar="menu-item"]')?.parentElement,
      repoLink.closest('[data-sidebar="menu-item"]')?.parentElement,
    );
    assert.equal(projectLink.getAttribute("aria-current"), "page");
    assert.equal(
      f.requests.filter((request) =>
        new URL(request.url).pathname.startsWith("/api/v1/repositories"),
      ).length,
      0,
      "Project landing must not require repository listing",
    );
    await f.click("Group A");
    assert.ok(
      f.requests.some(
        (request) => new URL(request.url).pathname === `/api/v1/owners/organization/${sa}/projects`,
      ),
    );
    assert.equal(
      f.requests.filter((request) =>
        new URL(request.url).pathname.startsWith("/api/v1/repositories"),
      ).length,
      0,
    );
  } finally {
    await f.dispose();
  }
});

test("Project deep links and popstate reauthorize Group and reset previous Project detail", async () => {
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    normal,
  );
  try {
    assert.ok(document.body.textContent!.includes("Project body"));
    await f.click("Group B");
    assert.equal(new URLSearchParams(location.search).get("owner"), sb);
    assert.ok(!document.body.textContent!.includes("Project body"));
    await f.route(`/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`);
    assert.ok(document.body.textContent!.includes("Project body"));
    assert.equal(
      f.requests.filter(
        (request) =>
          new URL(request.url).pathname === `/api/v1/owners/organization/${sa}/projects/${pid}`,
      ).length,
      2,
    );
  } finally {
    await f.dispose();
  }
});

test("identity changes reject late Group detail even when fetch ignores cancellation", async () => {
  let finish!: (response: Response) => void;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request, actor) => {
      if (new URL(request.url).pathname === "/api/v1/me/organization-context") {
        if (actor === "A")
          return new Promise((resolve) => {
            finish = resolve;
          });
        return Response.json(
          { error: { code: "not_found", message: "群組不可讀取" } },
          { status: 404 },
        );
      }
      return normal(request);
    },
  );
  try {
    await f.verifyAs("B");
    await act(async () => {
      finish(Response.json(organizationContext));
      await flush();
    });
    assert.ok(document.body.textContent!.includes("群組不可讀取"));
    assert.ok(!document.body.textContent!.includes("Project body"));
    assert.ok(
      !f.requests.some(
        (request) =>
          new URL(request.url).pathname === `/api/v1/owners/organization/${sa}/projects/${pid}`,
      ),
    );
  } finally {
    await f.dispose();
  }
});

test("canonical create retries retain source, payload and key after an unknown result", async () => {
  const posts: { key: string | null; body: unknown }[] = [];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&source=${rid}`,
    async (request) => {
      if (request.method === "POST" && new URL(request.url).pathname.endsWith("/projects")) {
        posts.push({ key: request.headers.get("Idempotency-Key"), body: await request.json() });
        return posts.length === 1
          ? Response.json({ error: { code: "unavailable", message: "結果不明" } }, { status: 503 })
          : Response.json(project);
      }
      return normal(request);
    },
  );
  try {
    await f.click("新增專案");
    const input = document.querySelector<HTMLInputElement>('input[maxlength="120"]')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value")!.set!.call(
        input,
        "Same project",
      );
      input.dispatchEvent(new Event("input", { bubbles: true }));
      await flush();
    });
    await f.click("繼續填寫專案");
    assert.equal(input.value, "Same project");
    await f.click("建立專案");
    await f.click("重試原建立請求");
    assert.equal(posts.length, 2);
    assert.deepEqual(posts[0], posts[1]);
    assert.deepEqual(posts[0].body, { title: "Same project", body: "", defaultRepositoryId: rid });
    assert.equal(new URLSearchParams(location.search).get("project"), pid);
  } finally {
    await f.dispose();
  }
});

test("a source deep link from another Group cannot become a creation source", async () => {
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&source=${rid}&project=new`,
    async (request) => {
      const path = new URL(request.url).pathname;
      if (path === "/api/v1/repositories") {
        assert.equal(new URL(request.url).searchParams.get("ownerId"), sa);
        return Response.json({ items: [], nextCursor: "" });
      }
      if (path === "/api/v1/repositories/" + rid)
        return Response.json({ ...repository, ownerId: sb });
      return normal(request);
    },
  );
  try {
    assert.ok(document.body.textContent!.includes("來源擁有者不符"));
    assert.equal(document.querySelector<HTMLSelectElement>("select")!.value, "");
    assert.ok(
      !f.requests.some(
        (request) =>
          request.method === "POST" && new URL(request.url).pathname.endsWith("/projects"),
      ),
    );
  } finally {
    await f.dispose();
  }
});

test("unreadable source preserves Project metadata without inventing progress or fetching source items", async () => {
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      if (new URL(request.url).pathname.endsWith("/projects/" + pid))
        return Response.json({ ...project, sourceAvailable: false });
      return normal(request);
    },
  );
  try {
    assert.ok(document.body.textContent!.includes("來源儲存庫目前不可讀取"));
    assert.ok(document.body.textContent!.includes("Project body"));
    assert.ok(!document.body.textContent!.includes("尚無問題"));
    assert.equal(
      document.querySelector<HTMLInputElement>('input[maxlength="120"]')!.disabled,
      false,
    );
    assert.ok(
      !f.requests.some((request) => /\/(items|issues)$/.test(new URL(request.url).pathname)),
    );
  } finally {
    await f.dispose();
  }
});

test("personal projects use the signed-in owner without looking up a group", async () => {
  const owner = "U" + "1".repeat(32);
  const f = await fixture("/miniapp/projects", normal);
  try {
    await f.verifyAs(owner);
    await f.click("我的");
    const paths = f.requests.map((request) => new URL(request.url).pathname);
    assert.ok(paths.includes(`/api/v1/owners/user/${owner}/projects`));
    assert.ok(!paths.includes(`/api/v1/groups/${owner}`));
  } finally {
    await f.dispose();
  }
});

test("temporary pagination failure preserves references and retries the same cursor", async () => {
  const cursors: (string | null)[] = [];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const url = new URL(request.url);
      if (!url.pathname.endsWith("/references")) return sourceCatalog(request);
      cursors.push(url.searchParams.get("cursor"));
      if (cursors.length === 2) throw new TypeError("network offline");
      if (!url.searchParams.has("cursor"))
        return Response.json({ items: [reference()], nextCursor: "next" });
      return Response.json({
        items: [reference({ id: "2".repeat(32), sourceTitle: "第二頁問題" })],
        nextCursor: "",
      });
    },
  );
  try {
    await f.click("載入更多專案引用");
    assert.match(document.body.textContent!, /最新問題/);
    await f.click("載入更多專案引用");
    assert.deepEqual(cursors, [null, "next", "next"]);
    assert.match(document.body.textContent!, /第二頁問題/);
  } finally {
    await f.dispose();
  }
});

test("copy selects a destination and submits the source project without linking repositories", async () => {
  const posts: unknown[] = [];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      if (request.method === "POST") {
        assert.equal(new URL(request.url).pathname, `/api/v1/owners/organization/${sb}/projects`);
        posts.push(await request.json());
        return Response.json({
          ...project,
          ownerId: sb,
          id: "e".repeat(32),
          defaultRepositoryId: undefined,
        });
      }
      return normal(request);
    },
  );
  try {
    await f.select("複製到另一個擁有者", "organization:" + sb);
    const input = document.querySelector<HTMLInputElement>('input[maxlength="120"]')!;
    await act(async () => {
      Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, "value")!.set!.call(
        input,
        "Audit copy",
      );
      input.dispatchEvent(new Event("input", { bubbles: true }));
      await flush();
    });
    await f.click("建立專案");
    assert.deepEqual(posts, [
      {
        title: "Audit copy",
        body: "",
        copyFrom: { ownerType: "organization", ownerId: sa, projectId: pid },
      },
    ]);
    assert.equal(new URLSearchParams(location.search).get("project"), "e".repeat(32));
  } finally {
    await f.dispose();
  }
});

test("save field options and a view, then edit the copied settings independently", async () => {
  type Settings = import("@repo/api-client").components["schemas"]["ProjectSettings"];
  const copyId = "e".repeat(32);
  const projects = new Map<string, typeof project & { settings?: Settings }>([[pid, project]]);
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      const path = new URL(request.url).pathname;
      const id = path.split("/").at(-1)!;
      if (request.method === "PATCH" && projects.has(id)) {
        const input = await request.json();
        const current = projects.get(id)!;
        assert.equal(input.expectedVersion, current.version);
        const updated = { ...current, settings: input.settings, version: current.version + 1 };
        projects.set(id, updated);
        return Response.json(updated);
      }
      if (request.method === "POST" && path.endsWith("/projects")) {
        const input = await request.json();
        assert.deepEqual(input.copyFrom, {
          ownerType: "organization",
          ownerId: sa,
          projectId: pid,
        });
        const copy = {
          ...structuredClone(projects.get(pid)!),
          ownerId: sb,
          id: copyId,
          title: input.title,
          version: 1,
        };
        projects.set(copyId, copy);
        return Response.json(copy);
      }
      if (projects.has(id)) return Response.json(projects.get(id));
      return normal(request);
    },
  );
  async function fill(label: string, value: string) {
    const element = [...document.querySelectorAll("label")]
      .find((node) => node.textContent?.startsWith(label))
      ?.querySelector("input,textarea");
    assert.ok(element, label);
    await act(async () => {
      Object.getOwnPropertyDescriptor(Object.getPrototypeOf(element), "value")!.set!.call(
        element,
        value,
      );
      element.dispatchEvent(new Event("input", { bubbles: true }));
      await flush();
    });
  }
  try {
    await f.click("新增欄位");
    await fill("欄位名稱", "Priority");
    await fill("選項", "High\nLow");
    await f.click("新增檢視");
    await fill("檢視名稱", "Triage");
    await f.click("儲存內容");
    const settings = projects.get(pid)!.settings!;
    assert.deepEqual(settings.fields[0].options, ["High", "Low"]);
    assert.equal(settings.views[0].fieldId, settings.fields[0].id);
    await f.select("複製到另一個擁有者", "organization:" + sb);
    await fill("標題", "Audit");
    await f.click("建立專案");
    await fill("欄位名稱", "Severity");
    await f.click("儲存內容");
    assert.equal(projects.get(copyId)!.settings!.fields[0].name, "Severity");
    assert.equal(projects.get(pid)!.settings!.fields[0].name, "Priority");
  } finally {
    await f.dispose();
  }
});

test("project list keeps the first page and retries the failed cursor", async () => {
  const cursors: (string | null)[] = [];
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}`,
    async (request) => {
      const url = new URL(request.url);
      if (!url.pathname.endsWith("/projects")) return normal(request);
      cursors.push(url.searchParams.get("cursor"));
      if (cursors.length === 2) throw new TypeError("network offline");
      return Response.json(
        cursors.length === 1
          ? { items: [project], nextCursor: "next" }
          : { items: [{ ...project, id: "2".repeat(32), title: "第二頁專案" }], nextCursor: "" },
      );
    },
  );
  try {
    await f.click("載入更多專案");
    assert.ok(document.body.textContent!.includes(project.title));
    await f.click("重試讀取");
    assert.deepEqual(cursors, [null, "next", "next"]);
    assert.match(document.body.textContent!, /第二頁專案/);
  } finally {
    await f.dispose();
  }
});

test("owner navigation preserves a project draft until discard is confirmed", async () => {
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=new`,
    normal,
  );
  try {
    await f.select("來源儲存庫", rid);
    await f.click("Group B");
    assert.equal(new URLSearchParams(location.search).get("owner"), sa);
    await f.click("繼續編輯");
    assert.equal(document.querySelector<HTMLSelectElement>("form select")!.value, rid);
    await f.click("Group B");
    await f.click("放棄修改");
    assert.equal(new URLSearchParams(location.search).get("owner"), sb);
  } finally {
    await f.dispose();
  }
});

test("clearing a prefilled project source is an edit and restoring it makes the form clean", async () => {
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=new&source=${rid}`,
    normal,
  );
  try {
    assert.equal(document.querySelector<HTMLSelectElement>("form select")!.value, rid);
    await f.select("來源儲存庫", "");
    await f.click("Group B");
    await f.click("繼續編輯");
    assert.equal(document.querySelector<HTMLSelectElement>("form select")!.value, "");
    await f.select("來源儲存庫", rid);
    await f.click("Group B");
    assert.equal(new URLSearchParams(location.search).get("owner"), sb);
  } finally {
    await f.dispose();
  }
});

test("a rejected project update stays editable without rereading the project", async () => {
  let writes = 0;
  const f = await fixture(
    `/miniapp/projects?ownerType=organization&owner=${sa}&project=${pid}`,
    async (request) => {
      if (request.method !== "PATCH") return normal(request);
      writes++;
      return writes === 1
        ? Response.json(
            { error: { code: "invalid_input", message: "欄位無效", retrySameRequest: false } },
            { status: 400 },
          )
        : Response.json(project);
    },
  );
  try {
    await f.click("儲存內容");
    assert.match(document.body.textContent!, /欄位無效/);
    assert.equal(
      document.querySelector<HTMLInputElement>('input[maxlength="120"]')!.matches(":disabled"),
      false,
    );
    await f.click("儲存內容");
    assert.equal(writes, 2);
  } finally {
    await f.dispose();
  }
});
