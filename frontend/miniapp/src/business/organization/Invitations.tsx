import type { components } from "@repo/api-client";
import { useCallback, useEffect, useRef, useState } from "react";
import { useSession } from "@/identity/Session";
import { PagePanel } from "@/shared/PagePanel";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { noContent } from "@/shared/http/noContent";
import { useOrganizationSelection } from "./OrganizationSelection";

export function ManageInvitations({ organizationId }: { organizationId: string }) {
  const { request } = useSession();
  const { run: read, cancel } = useLatestRequest();
  const { run: write } = useLatestRequest();
  const [items, setItems] = useState<components["schemas"]["PendingInvitation"][]>();
  const [handle, setHandle] = useState("");
  const [secret, setSecret] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const key = useRef("");
  const load = useCallback(
    () =>
      read(
        (signal) =>
          request(
            (api, s) =>
              api.GET("/api/v1/organizations/{organizationId}/invitations", {
                params: { path: { organizationId } },
                signal: s,
              }),
            { signal },
          ),
        (data) => setItems(data.invitations),
        (cause) => {
          setItems(undefined);
          setSecret("");
          setError(errorMessage(cause));
        },
      ),
    [read, request, organizationId],
  );
  useEffect(() => {
    void load();
    return cancel;
  }, [load, cancel]);
  function issue() {
    if (busy || !handle.trim()) return;
    setBusy(true);
    setError("");
    setSecret("");
    const id = (key.current ||= crypto.randomUUID());
    void write(
      (signal) =>
        request(
          (api, s) =>
            api.POST("/api/v1/organizations/{organizationId}/invitations", {
              params: { path: { organizationId }, header: { "Idempotency-Key": id } },
              body: { handle: handle.trim() },
              signal: s,
            }),
          { signal },
        ),
      (data) => {
        key.current = "";
        setBusy(false);
        setHandle("");
        setSecret(data.code);
        void load();
      },
      (cause) => {
        setBusy(false);
        setError(errorMessage(cause));
      },
    );
  }
  function revoke(invitationId: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    setSecret("");
    void write(
      (signal) =>
        request(
          (api, s) =>
            api
              .DELETE("/api/v1/organizations/{organizationId}/invitations/{invitationId}", {
                params: { path: { organizationId, invitationId } },
                signal: s,
              })
              .then(noContent),
          { signal },
        ),
      () => {
        setBusy(false);
        void load();
      },
      (cause) => {
        setBusy(false);
        setError(errorMessage(cause));
        void load();
      },
    );
  }
  return (
    <PagePanel heading="待處理邀請">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          issue();
        }}
      >
        <label>
          受邀帳戶名稱
          <Input
            value={handle}
            disabled={busy}
            onChange={(e) => {
              key.current = "";
              setHandle(e.target.value);
              setSecret("");
            }}
            required
          />
        </label>
        <Button disabled={busy || !handle.trim()} type="submit">
          建立邀請
        </Button>
      </form>
      {secret && (
        <p role="status">
          將邀請碼私下交給指定帳戶：<code className="select-all break-all">{secret}</code>
        </p>
      )}
      {error && <p role="alert">{error}</p>}
      {items?.length === 0 && <p>目前沒有待處理邀請。</p>}
      {items && (
        <ul>
          {items.map((i) => (
            <li key={i.id}>
              成員代碼 {i.target.slice(0, 12)} · {new Date(i.expiresAt).toLocaleDateString()} 到期{" "}
              <Button disabled={busy} onClick={() => revoke(i.id)}>
                取消邀請
              </Button>
            </li>
          ))}
        </ul>
      )}
    </PagePanel>
  );
}

export function InvitationResponse() {
  const { request } = useSession();
  const { refresh } = useOrganizationSelection();
  const { run } = useLatestRequest();
  const [code, setCode] = useState("");
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const key = useRef("");
  function respond(accept: boolean) {
    if (busy || !code.trim()) return;
    const id = (key.current ||= crypto.randomUUID());
    const body = { code: code.trim() };
    setBusy(true);
    setStatus("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            (accept
              ? api.POST("/api/v1/invitations/accept", {
                  params: { header: { "Idempotency-Key": id } },
                  body,
                  signal: s,
                })
              : api.POST("/api/v1/invitations/decline", { body, signal: s })
            ).then(noContent),
          { signal },
        ),
      () => {
        key.current = "";
        setCode("");
        setBusy(false);
        setStatus(accept ? "已接受邀請。" : "已拒絕邀請。");
        if (accept) refresh();
      },
      (cause) => {
        setBusy(false);
        setStatus(errorMessage(cause));
      },
    );
  }
  return (
    <PagePanel heading="回覆邀請">
      <label>
        邀請碼
        <Input
          type="password"
          autoComplete="off"
          value={code}
          disabled={busy}
          onChange={(e) => {
            key.current = "";
            setCode(e.target.value);
            setStatus("");
          }}
        />
      </label>
      <Button disabled={busy || !code.trim()} onClick={() => respond(true)}>
        接受邀請
      </Button>
      <Button disabled={busy || !code.trim()} variant="outline" onClick={() => respond(false)}>
        拒絕邀請
      </Button>
      {status && <p role="status">{status}</p>}
    </PagePanel>
  );
}
