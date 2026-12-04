import React, { act } from "react";

import { createRoot } from "react-dom/client";

import assert from "node:assert/strict";
import { pressButton } from "./sidebar_dom";
import { Shell } from "./shell_fixture";
import { DocumentRecognition } from "../src/business/document-recognition/DocumentRecognition";
import { ObjectView as Objects } from "../src/business/object/ObjectView";
import { RepositoryView } from "../src/business/repository/RepositoryView";

export const rid = "a".repeat(32),
  other = "b".repeat(32),
  oid = "c".repeat(32);
export const resource = (overrides = {}) => ({
  id: oid,
  repositoryId: rid,
  name: "測試物件",
  description: "完整工作說明",
  type: "work",
  completedQuantity: "0",
  quantity: "11",
  unit: "SET",
  status: "not_started",
  sourceDocument: "sample-contract",
  sourceRevision: "v0",
  sourceItemNo: "40",
  sourcePages: "2-3",
  materialCode: "sample",
  canEdit: true,
  creatorId: "A",
  version: 1,
  createdAt: "2026-11-01T00:00:00Z",
  updatedAt: "2026-11-01T00:00:00Z",
  ...overrides,
});
export const flush = async () => {
  for (let i = 0; i < 10; i++) await new Promise<void>((resolve) => setImmediate(resolve));
};
export async function fixture(
  handle: (request: Request, actor: string) => Promise<Response>,
  integrated = false,
  documentRecognition = false,
  initialObjectId?: string,
) {
  document.body.innerHTML = '<div id="root"></div>';
  window.history.replaceState(
    null,
    "",
    integrated ? `/miniapp/repositories?selected=${rid}` : "/miniapp/projects",
  );
  let actor = "A",
    repository = rid;
  const oldFetch = globalThis.fetch,
    oldSDK = window.liff;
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
    const path = new URL(request.url).pathname;
    if (path.endsWith("/config")) return Response.json({ liffId: "object-test" });
    if (path.endsWith("/session"))
      return Response.json({
        user: { userId: actor, displayName: actor },
        csrfToken: "c".repeat(43),
        expiresAt: new Date(Date.now() + 1800000).toISOString(),
      });
    if (path === `/api/v1/repositories/${rid}`)
      return Response.json({
        id: rid,
        ownerId: "C" + rid,
        name: "測試儲存庫",
        canWriteContent: true,
        status: "ACTIVE",
        version: 1,
        createdAt: "2026-11-01T00:00:00Z",
        updatedAt: "2026-11-01T00:00:00Z",
      });
    if (path === "/api/v1/repositories") return Response.json({ items: [], nextCursor: "" });
    if (path.endsWith("/statistics")) return Response.json({});
    return handle(request, actor);
  };
  const root = createRoot(document.getElementById("root")!);
  const render = async () => {
    await act(async () => {
      root.render(
        <Shell title="測試" workflow={integrated ? "repositories" : "projects"}>
          {integrated ? (
            <RepositoryView />
          ) : documentRecognition ? (
            <DocumentRecognition repositoryId={repository} />
          ) : (
            <Objects canWriteContent repositoryId={repository} initialObjectId={initialObjectId} />
          )}
        </Shell>,
      );
      await flush();
    });
  };
  await render();
  return {
    async click(text: string) {
      await act(async () => {
        const node = [...document.querySelectorAll<HTMLButtonElement>("button")].find(
          (node) => (node.getAttribute("aria-label") ?? node.textContent) === text,
        );
        assert.ok(node, `missing ${text}`);
        pressButton(node);
        await flush();
      });
    },
    async fill(label: string, value: string) {
      await act(async () => {
        const node = [...document.querySelectorAll("label")]
          .find((node) => node.textContent === label)
          ?.querySelector<HTMLInputElement>("input,textarea");
        assert.ok(node, `missing field ${label}`);
        const proto =
          node.tagName === "TEXTAREA"
            ? window.HTMLTextAreaElement.prototype
            : window.HTMLInputElement.prototype;
        Object.getOwnPropertyDescriptor(proto, "value")!.set!.call(node, value);
        node.dispatchEvent(new window.Event("input", { bubbles: true }));
        await flush();
      });
    },
    async selectType(value: string) {
      await act(async () => {
        const node = document.querySelector<HTMLSelectElement>("fieldset select")!;
        node.value = value;
        node.dispatchEvent(new window.Event("change", { bubbles: true }));
        await flush();
      });
    },
    async switchRepository() {
      repository = other;
      await render();
    },
    async verifyAs(value: string) {
      actor = value;
      await act(async () => {
        document
          .querySelector<HTMLElement>('[aria-label="身分選單"]')!
          .dispatchEvent(new window.KeyboardEvent("keydown", { key: "ArrowDown", bubbles: true }));
        await flush();
      });
      await act(async () => {
        document.getElementById("verify")!.click();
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
