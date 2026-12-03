import { useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { FormField } from "@/shared/FormField";
import { PagePanel } from "@/shared/PagePanel";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { ResourceAction } from "@/shared/ResourceAction";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { noContent } from "@/shared/http/noContent";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

type Collaboration = components["schemas"]["RepositoryCollaboration"];
type Role = components["schemas"]["RepositoryCollaborationGrant"]["role"];
const roles: readonly Role[] = ["read", "triage", "moderate", "write", "maintain", "admin"];
const roleLabels: Record<Collaboration["role"], string> = {
  read: "讀取",
  triage: "分類",
  moderate: "管理標籤與里程碑",
  write: "寫入",
  maintain: "維護",
  admin: "管理員",
};
const userIdPattern = "[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}";

function RoleField({ personal, current }: { personal: boolean; current?: Collaboration["role"] }) {
  return (
    <FormField>
      協作角色
      <NativeSelect
        name="role"
        defaultValue={
          current && roles.includes(current as Role) ? current : personal ? "write" : "read"
        }
      >
        {(personal ? (["write"] as const) : roles).map((role) => (
          <NativeSelectOption key={role} value={role}>
            {roleLabels[role]}
          </NativeSelectOption>
        ))}
      </NativeSelect>
    </FormField>
  );
}

export function Collaborations({
  id,
  personal,
  organizationId,
  onDenied,
}: {
  id: string;
  personal: boolean;
  organizationId?: string;
  onDenied: () => void;
}) {
  const { request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [items, setItems] = useState<Collaboration[]>([]);
  const [cursor, setCursor] = useState<string>();
  const [outside, setOutside] = useState(false);
  const [opened, setOpened] = useState(false);
  const [read, setRead] = useState<{ cursor?: string }>({});
  const [busy, setBusy] = useState(true);
  const [loaded, setLoaded] = useState(false);
  const [error, setError] = useState("");
  const [denied, setDenied] = useState(false);
  const [invitationCode, setInvitationCode] = useState("");
  const [notice, setNotice] = useState("");
  const [edit, setEdit] = useState<{ userId: string; revoke: boolean }>();

  function hide() {
    cancel();
    setItems([]);
    setCursor(undefined);
    setDenied(true);
    setInvitationCode("");
    setBusy(false);
    onDenied();
  }

  useEffect(() => {
    if (!opened) return;
    setBusy(true);
    setError("");
    void run(
      (signal) =>
        request(
          (api, signal) =>
            outside && organizationId
              ? api.GET("/api/v1/organizations/{organizationId}/outside-collaborators", {
                  signal,
                  params: {
                    path: { organizationId },
                    query: { repositoryId: id, cursor: read.cursor },
                  },
                })
              : api.GET("/api/v1/repositories/{id}/collaborations", {
                  signal,
                  params: { path: { id }, query: { cursor: read.cursor } },
                }),
          { signal },
        ),
      (page) => {
        if (
          !Array.isArray(page.items) ||
          page.items.some(
            (item) =>
              typeof item?.userId !== "string" ||
              typeof item.version !== "string" ||
              !Object.hasOwn(roleLabels, item.role),
          )
        ) {
          setItems([]);
          setCursor(undefined);
          setLoaded(false);
          setBusy(false);
          setError("伺服器回應無效。");
          return;
        }
        setItems((current) =>
          read.cursor
            ? [
                ...current.filter((item) => !page.items.some((row) => row.userId === item.userId)),
                ...page.items,
              ]
            : page.items,
        );
        setCursor(page.nextCursor);
        setLoaded(true);
        setBusy(false);
      },
      (err) => {
        setBusy(false);
        const status = (err as { httpStatus?: number } | undefined)?.httpStatus;
        if (status === 401 || status === 403 || status === 404) {
          setItems([]);
          setCursor(undefined);
          setDenied(true);
        }
        setError(errorMessage(err));
      },
    );
    return cancel;
  }, [id, organizationId, outside, request, read, run, cancel, opened]);

  function changed(message: string) {
    setEdit(undefined);
    setItems([]);
    setCursor(undefined);
    setNotice(message);
    setRead({});
  }

  function change(target: Collaboration, revoke: boolean, data: FormData, signal: AbortSignal) {
    if (!data.has("requestId")) data.set("requestId", crypto.randomUUID());
    const path = { id, userId: target.userId };
    const body = { requestId: String(data.get("requestId")), expectedVersion: target.version };
    return request(
      (api, signal) =>
        (revoke
          ? api.POST("/api/v1/repositories/{id}/collaborations/{userId}/revoke", {
              signal,
              params: { path },
              body,
            })
          : api.PATCH("/api/v1/repositories/{id}/collaborations/{userId}", {
              signal,
              params: { path },
              body: { ...body, role: data.get("role") as Role },
            })
        ).then(noContent),
      { signal },
    );
  }

  if (!opened)
    return (
      <div>
        <Button type="button" variant="outline" onClick={() => setOpened(true)}>
          管理協作者
        </Button>
      </div>
    );

  return (
    <PagePanel heading="協作者">
      {organizationId && (!denied || outside) && (
        <FormField>
          顯示範圍
          <NativeSelect
            value={outside ? "outside" : "all"}
            onChange={(event) => {
              cancel();
              setItems([]);
              setCursor(undefined);
              setLoaded(false);
              setEdit(undefined);
              setDenied(false);
              setRead({});
              setOutside(event.target.value === "outside");
            }}
          >
            <NativeSelectOption value="all">全部直接協作者</NativeSelectOption>
            <NativeSelectOption value="outside">組織外部協作者</NativeSelectOption>
          </NativeSelect>
        </FormField>
      )}
      <ReadFeedback
        busy={busy}
        message={
          denied
            ? outside
              ? "目前無法查看組織外部協作者。"
              : "目前無法管理此儲存庫的協作者。"
            : error
        }
        label="正在讀取協作者……"
        onRetry={error && !denied ? () => setRead({ ...read }) : undefined}
      />
      {!denied && loaded && (
        <>
          {!error && !busy && items.length === 0 && <p>目前沒有協作者。</p>}
          <ul className="grid gap-3">
            {items.map((item) => (
              <li key={item.userId} className="grid gap-2 rounded-md border p-3">
                <p className="break-all">{item.userId}</p>
                <p>{roleLabels[item.role]}</p>
                {edit && edit.userId === item.userId ? (
                  <ResourceAction
                    key={`${item.version}:${edit.revoke}`}
                    label={edit.revoke ? "確認撤回協作" : "儲存角色"}
                    execute={(data, signal) => change(item, edit.revoke, data, signal)}
                    onDenied={hide}
                    onChanged={() => changed(edit.revoke ? "已撤回協作。" : "已變更協作角色。")}
                  >
                    {edit.revoke ? (
                      <FormField>
                        <Input type="checkbox" required className="size-4" /> 確認撤回此帳號的庫權
                      </FormField>
                    ) : (
                      <RoleField current={item.role} personal={personal} />
                    )}
                  </ResourceAction>
                ) : (
                  <div className="flex flex-wrap gap-2">
                    {!personal && (
                      <Button
                        type="button"
                        variant="outline"
                        onClick={() => setEdit({ userId: item.userId, revoke: false })}
                      >
                        變更角色
                      </Button>
                    )}
                    <Button
                      type="button"
                      variant="outline"
                      onClick={() => setEdit({ userId: item.userId, revoke: true })}
                    >
                      撤回
                    </Button>
                  </div>
                )}
              </li>
            ))}
          </ul>
          <div className="flex flex-wrap gap-2">
            <Button type="button" variant="outline" disabled={busy} onClick={() => setRead({})}>
              重新整理協作者
            </Button>
            {cursor && (
              <Button
                type="button"
                variant="outline"
                disabled={busy}
                onClick={() => setRead({ cursor })}
              >
                載入更多協作者
              </Button>
            )}
          </div>
          {!personal && !outside && (
            <ResourceAction
              label="授予協作權"
              onDenied={hide}
              onChanged={() => changed("已授予協作權。")}
              execute={(data, signal) => {
                if (!data.has("requestId")) data.set("requestId", crypto.randomUUID());
                return request(
                  (api, signal) =>
                    api
                      .POST("/api/v1/repositories/{id}/collaborations", {
                        signal,
                        params: { path: { id } },
                        body: {
                          userId: String(data.get("userId")).trim(),
                          role: data.get("role") as Role,
                          requestId: String(data.get("requestId")),
                        },
                      })
                      .then(noContent),
                  { signal },
                );
              }}
            >
              <FormField>
                協作者帳號 ID
                <Input name="userId" required pattern={userIdPattern} maxLength={36} />
              </FormField>
              <p className="text-sm text-muted-foreground">請向對方索取個人設定中的帳號 ID。</p>
              <RoleField personal={personal} />
            </ResourceAction>
          )}
          <ResourceAction
            label="建立具名邀請"
            onChanged={() => changed("邀請已建立，請將邀請碼交給受邀者。")}
            execute={async (data, signal) => {
              if (!data.has("requestId")) data.set("requestId", crypto.randomUUID());
              const response = await request(
                (api, signal) =>
                  api.POST("/api/v1/repositories/{repositoryId}/invitations", {
                    signal,
                    params: {
                      path: { repositoryId: id },
                      header: { "Idempotency-Key": String(data.get("requestId")) },
                    },
                    body: {
                      handle: String(data.get("handle")).trim(),
                      role: data.get("role") as Role,
                    },
                  }),
                { signal },
              );
              if (!signal.aborted) setInvitationCode(response.code);
            }}
          >
            <FormField>
              受邀者公開帳號名稱
              <Input name="handle" required />
            </FormField>
            <RoleField personal={personal} />
          </ResourceAction>
          {invitationCode && (
            <p className="break-all">
              邀請碼 <code>{invitationCode}</code>
            </p>
          )}
        </>
      )}
      {notice && !denied && <p role="status">{notice}</p>}
    </PagePanel>
  );
}
