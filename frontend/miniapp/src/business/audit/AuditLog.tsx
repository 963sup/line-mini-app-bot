import { useCallback, useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { PagePanel } from "@/shared/PagePanel";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { TabsContent } from "@/shared/ui/tabs";

type Scope = { kind: "organization" | "enterprise"; id: string };

export function AuditLog({ kind, id }: Scope) {
  const { epoch } = useSession();
  return (
    <TabsContent value="audit">
      <AuditResults key={JSON.stringify([epoch, kind, id])} kind={kind} id={id} />
    </TabsContent>
  );
}

function AuditResults({ kind, id }: Scope) {
  const { request } = useSession();
  const { run } = useLatestRequest();
  const { run: runExport } = useLatestRequest();
  const [exporting, setExporting] = useState(false);
  const [action, setAction] = useState("");
  const [requestId, setRequestId] = useState("");
  const [from, setFrom] = useState("");
  const [until, setUntil] = useState("");
  const [filter, setFilter] = useState({ action: "", requestId: "", from: "", until: "" });
  const [page, setPage] = useState<components["schemas"]["AuditPage"]>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(
    (cursor?: string) => {
      setError("");
      setBusy(true);
      if (!cursor) setPage(undefined);
      const query = {
        action: filter.action || undefined,
        requestId: filter.requestId || undefined,
        from: filter.from || undefined,
        until: filter.until || undefined,
        cursor,
      };
      return run(
        (signal) =>
          request(
            (api, s) =>
              kind === "organization"
                ? api.GET("/api/v1/organizations/{organizationId}/audit-log", {
                    params: { path: { organizationId: id }, query },
                    signal: s,
                  })
                : api.GET("/api/v1/enterprises/{enterpriseId}/audit-log", {
                    params: { path: { enterpriseId: id }, query },
                    signal: s,
                  }),
            { signal },
          ),
        (next) => {
          setPage((previous) => ({
            ...next,
            events: cursor && previous ? [...previous.events, ...next.events] : next.events,
          }));
          setBusy(false);
        },
        (cause) => {
          setPage(undefined);
          setError(errorMessage(cause));
          setBusy(false);
        },
      );
    },
    [filter, id, kind, request, run],
  );
  useEffect(() => {
    void load();
  }, [load]);
  function download() {
    if (!from || !until) return;
    const exportId = crypto.randomUUID();
    const body = {
      from: new Date(from).toISOString(),
      until: new Date(until).toISOString(),
      action: action.trim() || undefined,
      requestId: requestId.trim() || undefined,
    };
    setExporting(true);
    setError("");
    void runExport(
      async (signal) => {
        await request(
          (api, s) =>
            kind === "organization"
              ? api.PUT("/api/v1/organizations/{organizationId}/audit-exports/{exportId}", {
                  params: { path: { organizationId: id, exportId } },
                  body,
                  signal: s,
                })
              : api.PUT("/api/v1/enterprises/{enterpriseId}/audit-exports/{exportId}", {
                  params: { path: { enterpriseId: id, exportId } },
                  body,
                  signal: s,
                }),
          { signal },
        );
        return request(
          (api, s) =>
            kind === "organization"
              ? api.GET("/api/v1/organizations/{organizationId}/audit-exports/{exportId}", {
                  params: { path: { organizationId: id, exportId } },
                  signal: s,
                })
              : api.GET("/api/v1/enterprises/{enterpriseId}/audit-exports/{exportId}", {
                  params: { path: { enterpriseId: id, exportId } },
                  signal: s,
                }),
          { signal },
        );
      },
      (result) => {
        const url = URL.createObjectURL(
          new Blob([JSON.stringify(result)], { type: "application/json" }),
        );
        const link = document.createElement("a");
        link.href = url;
        link.download = "audit-export.json";
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 0);
        setExporting(false);
      },
      (cause) => {
        setError(errorMessage(cause));
        setExporting(false);
      },
    );
  }
  return (
    <PagePanel heading="治理稽核">
      <form
        className="flex flex-wrap items-end gap-3"
        onSubmit={(e) => {
          e.preventDefault();
          setFilter({
            action: action.trim(),
            requestId: requestId.trim(),
            from: from && new Date(from).toISOString(),
            until: until && new Date(until).toISOString(),
          });
        }}
      >
        <label>
          操作
          <Input value={action} maxLength={128} onChange={(e) => setAction(e.target.value)} />
        </label>
        <label>
          請求識別碼
          <Input value={requestId} maxLength={128} onChange={(e) => setRequestId(e.target.value)} />
        </label>
        <label>
          起始時間
          <Input
            type="datetime-local"
            step="0.001"
            value={from}
            max={until || undefined}
            onChange={(e) => setFrom(e.target.value)}
          />
        </label>
        <label>
          結束時間（不含）
          <Input
            type="datetime-local"
            step="0.001"
            value={until}
            min={from || undefined}
            onChange={(e) => setUntil(e.target.value)}
          />
        </label>
        <Button type="submit" disabled={busy}>
          查詢
        </Button>
        <Button type="button" disabled={busy || exporting || !from || !until} onClick={download}>
          匯出 JSON
        </Button>
      </form>
      {error && <p role="alert">{error}</p>}
      {busy && <p role="status">載入中…</p>}
      {page &&
        (page.events.length ? (
          <ol className="divide-y">
            {page.events.map((e) => (
              <li key={e.id} className="grid gap-1 py-2">
                <strong>{e.action}</strong>
                <time dateTime={e.at}>{new Date(e.at).toLocaleString()}</time>
                <span>
                  操作者 {e.actor} · 資源 {e.resource} · {e.result}
                </span>
                {e.requestId && <span>請求 {e.requestId}</span>}
                {e.revision !== undefined && <span>治理版次 {e.revision}</span>}
                {e.role && (
                  <span>
                    角色 {e.previousRole && e.previousRole + " → "}
                    {e.role}
                  </span>
                )}
                {e.status && (
                  <span>
                    儲存庫狀態 {e.previousStatus && e.previousStatus + " → "}
                    {e.status}
                  </span>
                )}
                {e.visibility && (
                  <span>
                    可見性 {e.previousVisibility && e.previousVisibility + " → "}
                    {e.visibility}
                  </span>
                )}
              </li>
            ))}
          </ol>
        ) : (
          <p>查詢期間內沒有符合條件的紀錄。</p>
        ))}
      {page?.nextCursor && (
        <Button disabled={busy} onClick={() => void load(page.nextCursor)}>
          載入更多
        </Button>
      )}
    </PagePanel>
  );
}
