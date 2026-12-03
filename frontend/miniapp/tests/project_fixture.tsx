import React, { act } from "react";
import { createRoot } from "react-dom/client";

import assert from "node:assert/strict";
import "./sidebar_dom";
import { Shell } from "./shell_fixture";
import { Workspace } from "../src/business/project/Workspace";

export const sa = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa",
  sb = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb",
  rid = "c".repeat(32),
  pid = "d".repeat(32);
export const organizationContext = {
  groups: [
    {
      label: "Organizations",
      organizations: [
        { organizationId: sa, name: "Group A" },
        { organizationId: sb, name: "Group B" },
      ],
    },
  ],
  selected: null,
  enterprises: [],
};
export const project = {
  id: pid,
  ownerId: sa,
  defaultRepositoryId: rid,
  title: "Project A",
  body: "Project body",
  canEdit: true,
  creatorId: "A",
  version: 3,
  issueCount: 0,
  completedIssueCount: 0,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
};
export const repository = {
  ownerType: "ORGANIZATION",
  id: rid,
  ownerId: sa,
  name: "Source A",
  status: "ACTIVE",
  version: 1,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
};
export const flush = async () => {
  for (let i = 0; i < 10; i++) await new Promise<void>((resolve) => setImmediate(resolve));
};

export async function fixture(
  path: string,
  handle: (request: Request, actor: string) => Promise<Response>,
) {
  window.history.replaceState(null, "", path);
  document.body.innerHTML = '<div id="root"></div>';
  let actor = "A";
  const oldFetch = globalThis.fetch,
    oldSDK = window.liff,
    requests: Request[] = [];
  window.liff = {
    init: async () => {},
    isLoggedIn: () => true,
    isInClient: () => false,
    getIDToken: () => "token",
    getProfile: async () => ({ userId: actor, displayName: actor }),
    login() {},
    logout() {},
    closeWindow() {},
  };
  globalThis.fetch = async (input, init) => {
    const request =
      input instanceof Request ? input : new Request(new URL(String(input), location.origin), init);
    requests.push(request.clone());
    const path = new URL(request.url).pathname;
    if (path.endsWith("/config")) return Response.json({ liffId: "projects-test" });
    if (path.endsWith("/session"))
      return Response.json({
        user: { userId: actor, displayName: actor },
        csrfToken: "c".repeat(43),
        expiresAt: new Date(Date.now() + 1800000).toISOString(),
      });
    return handle(request, actor);
  };
  const root = createRoot(document.getElementById("root")!);
  await act(async () => {
    root.render(
      <Shell title="專案" workflow="projects">
        <Workspace />
      </Shell>,
    );
    await flush();
  });
  return {
    requests,
    async click(text: string) {
      await act(async () => {
        const button = [...document.querySelectorAll("button")].find(
          (node) => node.textContent === text || node.getAttribute("aria-label") === text,
        );
        assert.ok(button, `missing ${text}`);
        button.click();
        await flush();
      });
    },
    async chooseKind(value: string) {
      await act(async () => {
        document
          .querySelector<HTMLButtonElement>(
            `[role="radiogroup"][aria-label="來源種類"] [value="${value}"]`,
          )!
          .click();
        await flush();
      });
    },
    async select(label: string, value: string) {
      await act(async () => {
        const select = [...document.querySelectorAll("label")]
          .find((node) => node.textContent?.startsWith(label))
          ?.querySelector<HTMLSelectElement>("select");
        assert.ok(select, `missing ${label}`);
        select.value = value;
        select.dispatchEvent(new window.Event("change", { bubbles: true }));
        await flush();
      });
    },
    async verifyAs(value: string) {
      actor = value;
      await act(async () => {
        document
          .querySelector<HTMLElement>('[aria-label="身分選單"]')!
          .dispatchEvent(new window.KeyboardEvent("keydown", { key: "Enter", bubbles: true }));
        await flush();
      });
      await act(async () => {
        document.getElementById("verify")!.click();
        await flush();
      });
    },
    async route(value: string) {
      await act(async () => {
        window.history.replaceState(null, "", value);
        window.dispatchEvent(new window.PopStateEvent("popstate"));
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

export async function normal(request: Request): Promise<Response> {
  const path = new URL(request.url).pathname;
  if (path === "/api/v1/me/organization-context") return Response.json(organizationContext);
  if (path.endsWith("/projects"))
    return Response.json({ items: path.includes(sa) ? [project] : [], nextCursor: "" });
  if (path.endsWith("/projects/" + pid)) return Response.json(project);
  if (path.endsWith("/references") || path.endsWith("/items") || path.endsWith("/issues"))
    return Response.json({ items: [], nextCursor: "" });
  if (path === "/api/v1/repositories")
    return Response.json({ items: [repository], nextCursor: "" });
  if (path === "/api/v1/repositories/" + rid) return Response.json(repository);
  throw new Error("unexpected " + path);
}

export const sourceId = "e".repeat(32),
  parentId = "f".repeat(32),
  refId = "1".repeat(32);
export const reference = (overrides = {}) => ({
  id: refId,
  sourceType: "issue",
  sourceId,
  sourceRepositoryId: rid,
  sourceUnavailable: false,
  itemStatus: "todo",
  sourceTitle: "最新問題",
  sourceState: "open",
  ...overrides,
});
export const objectSource = {
  id: parentId,
  name: "父物件",
  quantity: "10",
  unit: "SET",
  completedQuantity: "3",
  type: "work",
  status: "in_progress",
};
export const sourceCatalog = async (request: Request) => {
  const path = new URL(request.url).pathname;
  if (path.endsWith("/objects"))
    return Response.json({
      items: new URL(request.url).searchParams.has("parentId")
        ? [{ ...objectSource, id: sourceId, parentId, name: "子工序", quantity: "20", unit: "M2" }]
        : [objectSource],
      nextCursor: "",
    });
  if (path.endsWith("/issues"))
    return Response.json({
      items: [{ id: sourceId, title: "可選問題", number: 12 }],
      nextCursor: "",
    });
  if (path.endsWith("/discussions"))
    return Response.json({ items: [{ id: sourceId, title: "可選討論" }], nextCursor: "" });
  return normal(request);
};
