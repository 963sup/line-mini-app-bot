import Link from "next/link";
import { AuditLog } from "@/business/audit/AuditLog";
import { noContent } from "@/shared/http/noContent";
import { OrganizationAffiliation } from "./OrganizationAffiliation";
import { TeamSummary } from "../team/TeamSummary";
import { AuditTab, AuditPanel } from "@/shared/AuditTab";
import { EnterpriseTeamAssignment, TeamManagement } from "@/business/team/TeamActions";
import { useEffect, useRef, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { useLatestRequest, errorMessage, rejectedAttempt } from "@/shared/http/lifecycle";
import { Input } from "@/shared/ui/input";
import { Button } from "@/shared/ui/button";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/shared/ui/tabs";
import { PagePanel } from "@/shared/PagePanel";

type EnterpriseAction = "create" | "membership";
type RoleChange = components["schemas"]["EnterpriseRoleChange"];

export function Enterprise({
  id,
  canCreate,
  eligibilityError,
  onSaved,
}: {
  id: string;
  canCreate?: boolean;
  eligibilityError?: string;
  onSaved: (enterpriseId: string) => void;
}) {
  const { request, user } = useSession(),
    { run, cancel } = useLatestRequest();
  const write = useLatestRequest();
  const [governance, setGovernance] = useState<{ enterprise: string; version: number }>();
  const membershipVersion = governance?.enterprise === id ? governance.version : undefined;
  const [view, setView] = useState<components["schemas"]["Enterprise"]>(),
    [busy, setBusy] = useState(false),
    [pending, setPending] = useState<{
      kind: EnterpriseAction;
      value: string;
      change?: RoleChange;
    }>(),
    [revision, setRevision] = useState(0),
    [readFailed, setReadFailed] = useState(false),
    [message, setMessage] = useState("");
  const [checkingTeamAccess, setCheckingTeamAccess] = useState(false);
  const writing = useRef(false);
  const create = id === "new";
  const eligibilityMessage =
    create &&
    (canCreate === undefined ? eligibilityError : !canCreate && "帳號尚無可用的企業開通資格。");
  useEffect(() => {
    setGovernance(undefined);
    if (!user || create) return;
    setReadFailed(false);
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/enterprises/{enterpriseId}", {
              params: { path: { enterpriseId: id } },
              signal: s,
            }),
          { signal },
        ),
      (value) => {
        setView(value);
        setCheckingTeamAccess(false);
      },
      (e) => {
        setView(undefined);
        setReadFailed(true);
        setMessage(errorMessage(e));
      },
    );
    return cancel;
  }, [id, create, user, request, run, cancel, revision]);
  const refreshTeams = () => setRevision((value) => value + 1);
  const teamDenied = (error: unknown) => {
    setMessage(errorMessage(error));
    setCheckingTeamAccess(true);
    refreshTeams();
  };
  function form(kind: EnterpriseAction, label: string, action: string) {
    const retry = pending?.kind === kind;
    const blocked = busy || (!!pending && !retry);
    return (
      <form
        onSubmit={(event) => {
          event.preventDefault();
          if (writing.current || blocked) return;
          const value =
            pending?.value ?? String(new FormData(event.currentTarget).get("value") ?? "").trim();
          if (!value) return;
          const change =
            pending?.change ??
            (kind === "membership" && membershipVersion !== undefined
              ? {
                  userId: value,
                  role: String(new FormData(event.currentTarget).get("role")) as RoleChange["role"],
                  expectedVersion: membershipVersion,
                  requestId: crypto.randomUUID(),
                }
              : undefined);
          if (kind === "membership" && !change) return;
          writing.current = true;
          setBusy(true);
          setMessage("");
          const params = { path: { enterpriseId: id } };
          void write.run(
            async (signal) => {
              if (change) {
                await request(
                  (api, s) =>
                    api
                      .PUT("/api/v1/enterprises/{enterpriseId}/membership", {
                        params,
                        body: change,
                        signal: s,
                      })
                      .then(noContent),
                  { signal },
                );
                return { id };
              }
              return request(
                (api, s) =>
                  api.POST("/api/v1/enterprises", {
                    body: { name: value },
                    signal: s,
                  }),
                { signal },
              );
            },
            (v) => {
              setPending(undefined);
              writing.current = false;
              setBusy(false);
              if (kind === "membership") {
                setView(undefined);
                refreshTeams();
                setMessage("已更新企業資格。");
              } else {
                onSaved(v.id);
              }
            },
            (e) => {
              writing.current = false;
              setBusy(false);
              const unknown =
                (retry && kind !== "membership") ||
                !rejectedAttempt(e, ["conflict", "not_configured"]);
              if (unknown) setPending({ kind, value, change });
              if (kind === "membership" && !unknown) {
                setPending(undefined);
                refreshTeams();
              }
              const status = (e as { httpStatus?: number })?.httpStatus;
              if (kind !== "create" && (status === 401 || status === 403 || status === 404)) {
                setView(undefined);
                setRevision((previous) => previous + 1);
              }
              setMessage(errorMessage(e) + (unknown ? " 結果待確認，請沿用原資料重試。" : ""));
            },
          );
        }}
        className="flex flex-wrap items-end gap-2"
      >
        <label>
          {label}
          <Input
            name="value"
            required
            defaultValue={retry ? pending?.value : undefined}
            readOnly={retry}
            disabled={blocked}
          />
        </label>
        {kind === "membership" && (
          <label>
            目標角色
            <select
              name="role"
              defaultValue={pending?.change?.role ?? "member"}
              disabled={blocked || retry}
            >
              <option value="member">成員</option>
              <option value="manager">團隊管理者</option>
              <option value="owner">企業 Owner</option>
              <option value="removed">撤銷資格</option>
            </select>
          </label>
        )}
        <Button disabled={blocked}>
          {retry ? (kind === "create" ? "重試原企業名稱" : "重試原操作") : action}
        </Button>
      </form>
    );
  }
  if (!user) return null;
  return (
    <section className="grid gap-4">
      {(message || eligibilityMessage) && <p role="status">{message || eligibilityMessage}</p>}
      {readFailed && (
        <Button
          onClick={() => {
            setMessage("");
            setRevision((previous) => previous + 1);
          }}
        >
          重新讀取企業
        </Button>
      )}
      {create && canCreate && form("create", "企業名稱", "建立企業")}
      {view && (
        <>
          <h2>{view.name}</h2>
          <Tabs
            key={`${id}:${view.canManage}`}
            defaultValue={
              typeof window !== "undefined" &&
              new URLSearchParams(window.location.search).get("teams") === "1"
                ? "teams"
                : "organizations"
            }
          >
            <TabsList aria-label="企業功能" className="h-auto w-full flex-wrap">
              <TabsTrigger value="organizations">旗下組織</TabsTrigger>
              <TabsTrigger value="teams">企業團隊</TabsTrigger>
              {view.canManage && <TabsTrigger value="management">企業管理</TabsTrigger>}
              <AuditTab />
            </TabsList>
            <TabsContent value="organizations">
              <PagePanel heading="旗下組織">
                {view.organizations.length ? (
                  <ul>
                    {view.organizations.map((o) => (
                      <li key={o.id}>
                        <Link href={"/miniapp?" + new URLSearchParams({ organization: o.id })}>
                          {o.name}
                        </Link>
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="text-sm text-muted-foreground">尚無可見的旗下組織。</p>
                )}
              </PagePanel>
            </TabsContent>
            <TabsContent value="teams">
              <PagePanel heading="企業團隊">
                {view.teams.length ? (
                  <ul>
                    {view.teams.map((t) => (
                      <li key={t.id}>
                        <TeamSummary
                          teamId={t.id}
                          name={t.name || t.id}
                          management="企業團隊"
                          auditStatus={t.auditHistoryStatus}
                        />
                      </li>
                    ))}
                  </ul>
                ) : (
                  <p className="text-sm text-muted-foreground">尚無可見的企業團隊。</p>
                )}
                {view.canManageTeams && !checkingTeamAccess && (
                  <>
                    <TeamManagement
                      scope="enterprise"
                      managementId={id}
                      onChanged={refreshTeams}
                      onDenied={teamDenied}
                    />
                    <EnterpriseTeamAssignment
                      enterprise={view}
                      onChanged={refreshTeams}
                      onDenied={teamDenied}
                    />
                  </>
                )}
              </PagePanel>
            </TabsContent>
            {view.canManage && (
              <TabsContent value="management">
                <PagePanel heading="企業管理">
                  <OrganizationAffiliation
                    key={id}
                    enterpriseId={id}
                    disabled={busy || !!pending}
                    onChanged={refreshTeams}
                  />
                  {membershipVersion !== undefined ? (
                    form("membership", "平台使用者 ID", "更新企業資格")
                  ) : (
                    <>
                      <Button
                        disabled={busy || !!pending}
                        onClick={() => {
                          void write.run(
                            (signal) =>
                              request(
                                (api, s) =>
                                  api.GET("/api/v1/enterprises/{enterpriseId}/membership", {
                                    params: { path: { enterpriseId: id } },
                                    signal: s,
                                  }),
                                { signal },
                              ),
                            (state) => setGovernance({ enterprise: id, version: state.version }),
                            (e) => setMessage(errorMessage(e)),
                          );
                        }}
                      >
                        管理正式成員角色
                      </Button>
                    </>
                  )}
                </PagePanel>
              </TabsContent>
            )}
            {view.auditHistoryStatus === "available" ? (
              <AuditLog kind="enterprise" id={id} />
            ) : (
              <AuditPanel scope={view.name} />
            )}
          </Tabs>
        </>
      )}
    </section>
  );
}
