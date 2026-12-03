import React from "react";

import { act, StrictMode, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { SessionProvider, useSession } from "../src/identity/Session";
import { SessionControls } from "./session_controls";
export const launch = "b".repeat(64),
  requestID = "a".repeat(64);
export const record = {
  RecordID: "r1",
  GroupID: "g1",
  ClockInAt: "2026-11-01T01:00:00Z",
  ClockOutAt: "2026-11-01T02:00:00Z",
  Revision: 1,
  EventSequence: 2,
  Breaks: [],
  RestConfirmed: true,
};
export const flush = async () => {
  for (let i = 0; i < 8; i++) await new Promise<void>((resolve) => setImmediate(resolve));
};
function Epoch({ children }: { children: ReactNode }) {
  const { epoch } = useSession();
  return <div key={epoch}>{children}</div>;
}
export async function fixture(
  view: ReactNode,
  search = "",
  override?: (request: Request, next: (r: Request) => Promise<Response>) => Promise<Response>,
  client = true,
) {
  window.history.replaceState(null, "", "/miniapp" + search);
  document.body.innerHTML = '<div id="root"></div>';
  let init = 0,
    close = 0,
    logout = 0;
  const sdkEvents: string[] = [];
  const requests: Request[] = [],
    watchers: {
      ok: PositionCallback;
      fail: PositionErrorCallback | null;
      cleared: boolean;
    }[] = [];
  const sdk = {
    init: async () => {
      init++;
    },
    isLoggedIn: () => true,
    isInClient: () => client,
    getDecodedIDToken: () => ({ sub: "U" + "a".repeat(32) }),
    getProfile: async () => ({
      userId: "U" + "a".repeat(32),
      pictureUrl: "https://profile.line-scdn.net/test-avatar",
    }),
    getIDToken: () => "token",
    login: () => {
      sdkEvents.push("login");
    },
    logout: () => {
      logout++;
      sdkEvents.push("logout");
    },
    closeWindow: () => {
      close++;
    },
  };
  const loader = async () => sdk;
  Object.defineProperty(navigator, "geolocation", {
    configurable: true,
    value: {
      watchPosition(ok: PositionCallback, fail: PositionErrorCallback | null) {
        watchers.push({ ok, fail, cleared: false });
        return watchers.length;
      },
      clearWatch(id: number) {
        watchers[id - 1].cleared = true;
      },
    },
  });
  let handler: (r: Request) => Promise<Response> = async (r) => {
    const path = new URL(r.url).pathname;
    if (path.endsWith("/config")) return Response.json({ liffId: "test" });
    if (path.endsWith("/session/refresh"))
      return Response.json({
        user: { userId: "u1", displayName: "Tester" },
        csrfToken: "c".repeat(43),
        expiresAt: new Date(Date.now() + 1800000).toISOString(),
      });
    if (path.endsWith("/session")) {
      if (r.method === "DELETE") return new Response(null, { status: 204 });
      return Response.json({
        user: { userId: "u1", displayName: "Tester" },
        csrfToken: "c".repeat(43),
        expiresAt: new Date(Date.now() + 1800000).toISOString(),
      });
    }
    if (path.endsWith("/launch")) return Response.json({ requestId: requestID });
    if (path.endsWith("/punches/preflight"))
      return Response.json({ code: "needs_position", accepted: false, message: "需要位置" });
    if (path.endsWith("/punches"))
      return Response.json({ code: "clocked_in", accepted: true, message: "success" });
    if (path.endsWith("/attendance/groups"))
      return Response.json({
        items: [{ id: "g1", name: "Group" }],
        nextCursor: "",
      });
    if (path.endsWith("/records/r1")) return Response.json(record);
    if (path.endsWith("/records")) return Response.json({ items: [record], nextCursor: "" });
    if (path.endsWith("/summary"))
      return Response.json({
        Calculation: { Minutes: 60, Pending: 0 },
        count: 1,
      });
    if (path.endsWith("/review"))
      return Response.json({
        reason: "reason",
        start: record.ClockInAt,
        end: record.ClockOutAt,
        breaks: [],
        restConfirmed: true,
      });
    return Response.json({ id: "c1", status: "accepted" });
  };
  if (override) {
    const next = handler;
    handler = (r) => override(r, next);
  }
  const originalFetch = globalThis.fetch;
  globalThis.fetch = async (input, init) => {
    const r =
      input instanceof Request
        ? input
        : new Request(typeof input === "string" ? new URL(input, location.origin) : input, init);
    requests.push(r.clone());
    return handler(r);
  };
  const root = createRoot(document.getElementById("root")!);
  await act(async () => {
    root.render(
      <StrictMode>
        <SessionProvider sdkLoader={loader}>
          <SessionControls />
          <Epoch>{view}</Epoch>
        </SessionProvider>
      </StrictMode>,
    );
    await flush();
  });
  const node = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;
  const click = async (id: string) => {
    await act(async () => {
      node(id).click();
      await flush();
    });
  };
  const input = async (id: string, value: string) => {
    await act(async () => {
      const n = node<HTMLInputElement>(id);
      const prototype =
        n.tagName === "TEXTAREA"
          ? window.HTMLTextAreaElement.prototype
          : window.HTMLInputElement.prototype;
      Object.getOwnPropertyDescriptor(prototype, "value")!.set!.call(n, value);
      n.dispatchEvent(new Event("input", { bubbles: true }));
      await flush();
    });
  };
  return {
    node,
    click,
    input,
    requests,
    sdkEvents,
    watchers,
    get init() {
      return init;
    },
    get close() {
      return close;
    },
    get logout() {
      return logout;
    },
    setHandler(fn: typeof handler) {
      const previous = handler;
      handler = fn;
      return previous;
    },
    async dispose() {
      await act(async () => {
        root.unmount();
        await flush();
      });
      globalThis.fetch = originalFetch;
    },
  };
}
export const position = {
  coords: { latitude: 25, longitude: 121, accuracy: 5 },
  timestamp: Date.now(),
} as GeolocationPosition;
