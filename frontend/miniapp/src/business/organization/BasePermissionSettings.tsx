import { useCallback, useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { Alert, AlertDescription } from "@/shared/ui/alert";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { Button } from "@/shared/ui/button";
import { ConfirmAction } from "./ConfirmAction";

const basePermissionLabels = {
  none: "無",
  read: "讀取",
  write: "寫入",
  admin: "管理",
} satisfies Record<components["schemas"]["OrganizationBaseRole"], string>;

export function BasePermissionSettings({ organizationId }: { organizationId: string }) {
  const { request } = useSession();
  const { run } = useLatestRequest();
  const [state, setState] = useState<components["schemas"]["OrganizationBasePermission"]>();
  const [selection, setSelection] = useState<components["schemas"]["OrganizationBaseRole"]>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    () =>
      run(
        (signal) =>
          request(
            (api, s) =>
              api.GET("/api/v1/organizations/{organizationId}/base-permission", {
                params: { path: { organizationId } },
                signal: s,
              }),
            { signal },
          ),
        setState,
        (cause) => setError(errorMessage(cause)),
      ),
    [organizationId, request, run],
  );

  useEffect(() => {
    void load();
  }, [load]);

  function save() {
    if (!state || !selection || busy || selection === state.role) return;
    setBusy(true);
    setError("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.PUT("/api/v1/organizations/{organizationId}/base-permission", {
              params: { path: { organizationId } },
              signal: s,
              body: { role: selection, expectedVersion: state.version },
            }),
          { signal },
        ),
      (saved) => {
        setState(saved);
        setSelection(undefined);
      },
      (cause) => {
        setError(errorMessage(cause));
        const status = (cause as { httpStatus?: number } | null)?.httpStatus;
        if (status === 409) {
          setState(undefined);
          void load();
        } else if (status === 401 || status === 403 || status === 404) {
          setState(undefined);
          setSelection(undefined);
        }
      },
    ).finally(() => setBusy(false));
  }

  return (
    <section className="grid gap-2">
      <h3 className="font-medium">儲存庫基礎權限</h3>
      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {state ? (
        <>
          <p className="text-sm text-muted-foreground">
            現行設定為「{basePermissionLabels[state.role]}」。適用於本組織現在及未來的有效成員。
          </p>
          <label className="flex flex-wrap items-center gap-2 text-sm">
            基礎角色
            <select
              className="rounded-md border bg-background px-2 py-1"
              value={selection ?? state.role}
              disabled={busy}
              onChange={(event) => setSelection(event.currentTarget.value as typeof state.role)}
            >
              {Object.entries(basePermissionLabels).map(([role, label]) => (
                <option key={role} value={role}>
                  {label}
                </option>
              ))}
            </select>
          </label>
          <ConfirmAction
            trigger={
              <Button className="w-fit" disabled={busy || !selection || selection === state.role}>
                儲存基礎權限
              </Button>
            }
            title="變更儲存庫基礎權限？"
            description={`所有現在及未來的有效組織成員都將取得「${basePermissionLabels[selection ?? state.role]}」基礎權限。個別授權仍依各儲存庫的設定判定。`}
            action="確認變更"
            onConfirm={save}
          />
        </>
      ) : (
        <ReadFeedback
          busy={!error}
          label="載入儲存庫基礎權限…"
          onRetry={
            error
              ? () => {
                  setError("");
                  void load();
                }
              : undefined
          }
        />
      )}
    </section>
  );
}
