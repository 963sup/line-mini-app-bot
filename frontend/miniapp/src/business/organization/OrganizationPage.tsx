import { ManageInvitations } from "./Invitations";
import { AuditLog } from "@/business/audit/AuditLog";
import { noContent } from "@/shared/http/noContent";
import { AuditTab, AuditPanel } from "@/shared/AuditTab";
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";

import { PagePanel } from "@/shared/PagePanel";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { Alert, AlertDescription } from "@/shared/ui/alert";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/shared/ui/alert_dialog";
import { Badge } from "@/shared/ui/badge";
import { Button } from "@/shared/ui/button";
import { Item, ItemActions, ItemContent, ItemGroup, ItemTitle } from "@/shared/ui/item";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";

const memberLabel = (id: string) => `成員 ${id.slice(0, 12)}`;

function ConfirmAction({
  trigger,
  title,
  description,
  action,
  onConfirm,
}: {
  trigger: ReactNode;
  title: string;
  description: string;
  action: string;
  onConfirm: () => void;
}) {
  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>{trigger}</AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle className="[overflow-wrap:anywhere]">{title}</AlertDialogTitle>
          <AlertDialogDescription className="[overflow-wrap:anywhere]">
            {description}
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>取消</AlertDialogCancel>
          <AlertDialogAction variant="destructive" onClick={onConfirm}>
            {action}
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}

const basePermissionLabels = {
  none: "無",
  read: "讀取",
  write: "寫入",
  admin: "管理",
} satisfies Record<components["schemas"]["OrganizationBaseRole"], string>;

function BasePermissionSettings({ organizationId }: { organizationId: string }) {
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

export function OrganizationPage({
  organizationId,
  children,
  onChanged,
  onLeave,
}: {
  organizationId: string;
  children: ReactNode;
  onChanged: () => void;
  onLeave: () => void;
}) {
  const { epoch, user, request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [snapshot, setSnapshot] = useState<{
    epoch: number;
    roster: components["schemas"]["OrganizationMembers"];
  }>();
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const keys = useRef(new Map<string, string>());
  const roster = user && snapshot?.epoch === epoch ? snapshot.roster : undefined;

  const load = useCallback(
    (clearOnFailure: boolean) =>
      run(
        (signal) =>
          request(
            (api, s) =>
              api.GET("/api/v1/organizations/{organizationId}/members", {
                signal: s,
                params: { path: { organizationId } },
              }),
            { signal },
          ),
        (roster) => setSnapshot({ epoch, roster }),
        (cause) => {
          if (clearOnFailure) setSnapshot(undefined);
          setError(errorMessage(cause));
        },
      ),
    [epoch, organizationId, request, run],
  );

  useEffect(() => {
    keys.current.clear();
    setBusy(false);
    setError("");
    if (user) void load(true);
    return cancel;
  }, [cancel, load, user]);

  const { run: readGovernance, cancel: cancelGovernance } = useLatestRequest();
  const [governance, setGovernance] = useState<{
    epoch: number;
    organizationId: string;
    state: components["schemas"]["OrganizationOwners"];
  }>();
  const ownerState =
    roster?.isOwner && governance?.epoch === epoch && governance.organizationId === organizationId
      ? governance.state
      : undefined;

  useEffect(() => {
    setGovernance(undefined);
    if (!roster?.isOwner) return;
    void readGovernance(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/organizations/{organizationId}/owners", {
              signal: s,
              params: { path: { organizationId } },
            }),
          { signal },
        ),
      (state) => {
        if (state && Array.isArray(state.owners) && Number.isSafeInteger(state.revision)) {
          setGovernance({ epoch, organizationId, state });
        }
      },
      () => setGovernance(undefined),
    );
    return cancelGovernance;
  }, [epoch, roster, request, organizationId, readGovernance, cancelGovernance]);

  function changeOwner(memberId: string, promote: boolean) {
    if (busy || !ownerState) return;
    const params = {
      path: { organizationId, memberId },
      query: { expectedRevision: ownerState.revision },
    };
    setBusy(true);
    setError("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            (promote
              ? api.PUT("/api/v1/organizations/{organizationId}/owners/{memberId}", {
                  params,
                  signal: s,
                })
              : api.DELETE("/api/v1/organizations/{organizationId}/owners/{memberId}", {
                  params,
                  signal: s,
                })
            ).then(noContent),
          { signal },
        ),
      () => {
        onChanged();
        void load(true).finally(() => setBusy(false));
      },
      (cause) => {
        setError(errorMessage(cause));
        void load(true).finally(() => setBusy(false));
      },
    );
  }

  function depart(memberId?: string) {
    if (busy || !roster) return;
    const target = memberId ?? "";
    const key = keys.current.get(target) ?? crypto.randomUUID();
    keys.current.set(target, key);
    setBusy(true);
    setError("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            (memberId
              ? api.DELETE("/api/v1/organizations/{organizationId}/members/{memberId}", {
                  signal: s,
                  params: {
                    path: { organizationId, memberId },
                    header: { "Idempotency-Key": key },
                  },
                })
              : api.DELETE("/api/v1/organizations/{organizationId}/membership", {
                  signal: s,
                  params: { path: { organizationId }, header: { "Idempotency-Key": key } },
                })
            ).then(noContent),
          { signal },
        ),
      () => {
        keys.current.delete(target);
        onChanged();
        if (memberId) void load(true).finally(() => setBusy(false));
        else {
          setBusy(false);
          setSnapshot(undefined);
          onLeave();
        }
      },
      (cause) => {
        setError(errorMessage(cause));
        void load(true).finally(() => setBusy(false));
      },
    );
  }

  if (!user) return null;

  return (
    <>
      {error && (
        <Alert variant="destructive" role="alert">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}
      {!roster ? (
        <ReadFeedback
          busy={!error}
          label="載入組織中…"
          onRetry={
            error
              ? () => {
                  setError("");
                  void load(true);
                }
              : undefined
          }
        />
      ) : (
        <>
          <header className="flex min-w-0 flex-wrap items-center gap-2">
            <h2 className="min-w-0 break-words text-2xl font-semibold tracking-tight">
              {roster.organizationName}
            </h2>
            <Badge variant="secondary">{roster.isOwner ? "擁有者" : "成員"}</Badge>
          </header>
          <Tabs
            key={organizationId}
            defaultValue={
              typeof window !== "undefined" &&
              new URLSearchParams(window.location.search).get("teams") === "1"
                ? "teams"
                : "members"
            }
          >
            <TabsList aria-label="組織功能" className="h-auto w-full flex-wrap">
              <TabsTrigger value="members">成員</TabsTrigger>
              {roster.isOwner && <TabsTrigger value="invitations">邀請</TabsTrigger>}
              <TabsTrigger value="teams">團隊</TabsTrigger>
              <TabsTrigger value="management">管理</TabsTrigger>
              <AuditTab />
            </TabsList>
            {roster.isOwner && (
              <TabsContent value="invitations">
                <ManageInvitations
                  key={epoch + "-" + organizationId}
                  organizationId={organizationId}
                />
              </TabsContent>
            )}
            <TabsContent value="members">
              <PagePanel heading="成員">
                <ItemGroup className="divide-y">
                  {roster.members.map((member) => (
                    <Item key={member.memberId} role="listitem" size="sm">
                      <ItemContent className="min-w-0">
                        <ItemTitle className="block max-w-full break-words">
                          {memberLabel(member.memberId)}
                          {member.self ? "（你）" : ""}
                        </ItemTitle>
                      </ItemContent>
                      {member.owner && !member.self && <Badge variant="secondary">擁有者</Badge>}
                      {ownerState && !member.self && (
                        <ItemActions>
                          <ConfirmAction
                            title={
                              ownerState.owners.includes(member.memberId)
                                ? "撤銷擁有者角色？"
                                : "提升為組織擁有者？"
                            }
                            description={`請核對成員代碼：${member.memberId}。`}
                            action={
                              ownerState.owners.includes(member.memberId)
                                ? "撤銷擁有者角色"
                                : "提升為擁有者"
                            }
                            onConfirm={() =>
                              changeOwner(
                                member.memberId,
                                !ownerState.owners.includes(member.memberId),
                              )
                            }
                            trigger={
                              <Button type="button" variant="outline" disabled={busy}>
                                {ownerState.owners.includes(member.memberId)
                                  ? "撤銷擁有者角色"
                                  : "提升為擁有者"}
                              </Button>
                            }
                          />
                        </ItemActions>
                      )}

                      {member.canRemove && (
                        <ItemActions>
                          <ConfirmAction
                            title={`從「${roster.organizationName}」移除成員？`}
                            description={`請核對成員代碼：${member.memberId}。移除後，該成員將失去組織成員資格。`}
                            action="移除成員"
                            onConfirm={() => depart(member.memberId)}
                            trigger={
                              <Button
                                type="button"
                                variant="outline"
                                disabled={busy}
                                aria-label={`移除${memberLabel(member.memberId)}`}
                              >
                                移除
                              </Button>
                            }
                          />
                        </ItemActions>
                      )}
                    </Item>
                  ))}
                </ItemGroup>
                <p className="mt-3 text-sm text-muted-foreground">成員可分享自己的代碼供核對。</p>
                {roster.isOwner && (
                  <p className="text-sm text-muted-foreground">請透過 LINE 官方帳號邀請新成員。</p>
                )}
              </PagePanel>
            </TabsContent>
            <TabsContent value="teams">{children}</TabsContent>
            <TabsContent value="management">
              <PagePanel heading="管理">
                <div className="grid gap-4">
                  {roster.isOwner && (
                    <BasePermissionSettings
                      key={`${epoch}:${organizationId}`}
                      organizationId={organizationId}
                    />
                  )}
                  {ownerState?.owners.length === 1 && (
                    <p className="text-sm text-muted-foreground">
                      建議在成員頁提升另一位擁有者，避免組織失去管理資格。
                    </p>
                  )}
                  {roster.canLeave ? (
                    <ConfirmAction
                      title={`退出「${roster.organizationName}」？`}
                      description="退出後，你將失去這個組織的成員資格。"
                      action="退出組織"
                      onConfirm={() => depart()}
                      trigger={
                        <Button
                          type="button"
                          variant="destructive"
                          className="justify-self-start"
                          disabled={busy}
                        >
                          退出組織
                        </Button>
                      }
                    />
                  ) : ownerState?.owners.length === 1 ? (
                    <p className="text-sm text-muted-foreground">
                      請先提升另一位擁有者，再退出組織。
                    </p>
                  ) : null}
                </div>
              </PagePanel>
            </TabsContent>
            {roster.auditHistoryStatus === "available" ? (
              <AuditLog kind="organization" id={organizationId} />
            ) : (
              <AuditPanel scope={roster.organizationName} />
            )}
          </Tabs>
        </>
      )}
    </>
  );
}
