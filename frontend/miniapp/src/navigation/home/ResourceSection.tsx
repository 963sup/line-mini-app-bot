import { CreateOrganization } from "@/business/organization/CreateOrganization";
import { AccountSettings } from "@/identity/AccountSettings";
import { PublicProfile } from "@/identity/PublicProfile";
import { GroupBindingRequest } from "./GroupBindingRequest";
import { useEffect, useState } from "react";
import { useRouter } from "next/router";
import Link from "next/link";
import { useSession } from "@/identity/Session";
import { useOrganizationSelection } from "@/business/organization/OrganizationSelection";
import { CreateRepository } from "@/business/repository/Governance";
import { FormField } from "@/shared/FormField";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";
import { PagePanel } from "@/shared/PagePanel";

import { useLatestRequest, errorMessage } from "@/shared/http/lifecycle";
function GroupTeam({ group }: { group: string }) {
  const { request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [team, setTeam] = useState<{
    teamId: string;
    name: string;
    managementScope: string;
    managementId: string;
  } | null>(null);
  const [message, setMessage] = useState("");
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/groups/{groupId}/team", {
              params: { path: { groupId: group } },
              signal: s,
            }),
          { signal },
        ),
      (value) => {
        setTeam(value);
        setMessage("");
        setLoading(false);
      },
      (reason) => {
        setLoading(false);
        setTeam(null);
        setMessage(
          (reason as { httpStatus?: number })?.httpStatus === 404 ? "" : errorMessage(reason),
        );
      },
    );
    return cancel;
  }, [request, group, run, cancel, attempt]);
  if (loading) return <p role="status">正在查詢本群組團隊……</p>;
  return team ? (
    <Link
      href={{
        pathname: "/miniapp",
        query: { [team.managementScope]: team.managementId, teams: "1", setupGroup: group },
      }}
    >
      本群組團隊：{team.name || team.teamId}
    </Link>
  ) : message ? (
    <p role="status">
      {message}{" "}
      <Button
        onClick={() => {
          setLoading(true);
          setAttempt((v) => v + 1);
        }}
      >
        重試讀取團隊
      </Button>
    </p>
  ) : (
    <p role="status">目前沒有你可開啟的本群組團隊。</p>
  );
}
function GroupRepository({ group }: { group: string }) {
  const { request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [id, setId] = useState("");
  const [message, setMessage] = useState("");
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/groups/{groupId}/repository", {
              params: { path: { groupId: group } },
              signal: s,
            }),
          { signal },
        ),
      (value) => {
        setId(value.repositoryId);
        setMessage("");
        setLoading(false);
      },
      (reason) => {
        setLoading(false);
        setId("");
        setMessage(
          (reason as { httpStatus?: number })?.httpStatus === 404 ? "" : errorMessage(reason),
        );
      },
    );
    return cancel;
  }, [request, group, run, cancel, attempt]);
  if (loading) return <p role="status">正在查詢本群組儲存庫……</p>;
  return id ? (
    <Link href={{ pathname: "/miniapp/repositories", query: { id, setupGroup: group } }}>
      開啟本群組儲存庫
    </Link>
  ) : message ? (
    <p role="status">
      {message}{" "}
      <Button
        onClick={() => {
          setLoading(true);
          setAttempt((v) => v + 1);
        }}
      >
        重試讀取儲存庫
      </Button>
    </p>
  ) : (
    <p role="status">目前沒有你可開啟的本群組儲存庫。</p>
  );
}

export function ResourceSection({ section, group }: { section: string; group: string }) {
  const { user, verify, logout, busy } = useSession();
  const { context, error } = useOrganizationSelection();
  const router = useRouter();
  const [kind, setKind] = useState("repository");
  if (!user) return null;
  if (section === "account" && typeof router.query.handle === "string")
    return <PublicProfile key={user.userId + router.query.handle} handle={router.query.handle} />;
  if (section === "account")
    return (
      <PagePanel heading="個人設定">
        <p>{user.displayName}</p>
        <AccountSettings key={user.userId} />
        <div>
          <p>帳號 ID</p>
          <p className="select-all break-all">{user.userId}</p>
        </div>
        <Button disabled={busy} onClick={verify}>
          重新驗證身分
        </Button>
        <Button disabled={busy} onClick={logout}>
          登出
        </Button>
      </PagePanel>
    );
  if (section === "group-setup") {
    if (!/^C[0-9a-f]{32}$/.test(group))
      return <p>聊天室識別無效。請從 LINE 群組輸入「功能」重新開啟。</p>;
    const open = (id: string) =>
      void router.push({ pathname: "/miniapp/repositories", query: { id, setupGroup: group } });
    return (
      <PagePanel heading="設定群組連結">
        <p>聊天室 {group}</p>
        <GroupRepository key={"repo" + user.userId + group} group={group} />
        <GroupTeam key={user.userId + group} group={group} />
        <p>
          資源管理者也是聊天室設定人時可直接連結；分人處理時請先取得聊天室核准。解除只需要資源管理權。
        </p>
        <GroupBindingRequest key={user.userId + group} group={group} />
        <form
          onSubmit={(e) => {
            e.preventDefault();
            const id = String(new FormData(e.currentTarget).get("resource")).trim();
            if (kind === "repository") open(id);
            else
              void router.push({
                pathname: "/miniapp",
                query: { [kind]: id, setupGroup: group, teams: "1" },
              });
          }}
        >
          <FormField>
            設定目標
            <NativeSelect value={kind} onChange={(e) => setKind(e.target.value)}>
              <NativeSelectOption value="repository">既有儲存庫</NativeSelectOption>
              <NativeSelectOption value="organization">組織管理的團隊</NativeSelectOption>
              <NativeSelectOption value="enterprise">企業管理的團隊</NativeSelectOption>
            </NativeSelect>
          </FormField>
          <FormField>
            {kind === "repository"
              ? "儲存庫 ID"
              : kind === "organization"
                ? "管理組織 ID"
                : "管理企業 ID"}
            <Input
              required
              name="resource"
              pattern={kind === "repository" ? "[a-f0-9]{32}" : "[a-f0-9-]{36}"}
            />
          </FormField>
          <Button type="submit">開啟資源</Button>
        </form>
        <details>
          <summary>建立新儲存庫</summary>
          <p>先建立儲存庫，再確認聊天室連結。若第二步失敗，可從既有儲存庫繼續。</p>
          <CreateRepository actor={user.userId} open={open} />
        </details>
      </PagePanel>
    );
  }
  const enterprise = section === "enterprises",
    teams = section === "teams";
  const heading = enterprise ? "企業" : teams ? "團隊" : "組織";
  const entries = enterprise
    ? context?.enterprises.map((e) => ({ id: e.id, name: e.name }))
    : context?.groups.flatMap((g) =>
        g.organizations.map((o) => ({ id: o.organizationId, name: o.name })),
      );
  return (
    <PagePanel heading={heading}>
      {error && <p role="alert">{error}</p>}
      {entries?.length === 0 && <p>目前沒有可存取的{heading}。</p>}
      <ul>
        {entries?.map((e) => (
          <li key={e.id}>
            <Link
              href={{
                pathname: "/miniapp",
                query: {
                  [enterprise ? "enterprise" : "organization"]: e.id,
                  ...(teams ? { teams: "1" } : {}),
                },
              }}
            >
              {e.name}
            </Link>
          </li>
        ))}
      </ul>
      {!enterprise && !teams && <CreateOrganization key={user.userId} actor={user.userId} />}
      {enterprise && context?.canCreateEnterprise && (
        <Link href="/miniapp?enterprise=new">建立企業</Link>
      )}
    </PagePanel>
  );
}
