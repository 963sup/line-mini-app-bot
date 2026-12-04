import { noContent } from "@/shared/http/noContent";
import { TeamPeople } from "./TeamPeople";
import { Button } from "@/shared/ui/button";
import { useState } from "react";
import { ResourceAction as TeamAction } from "@/shared/ResourceAction";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { FormField } from "@/shared/FormField";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

async function teamWrite(operation: Promise<{ response: Response; error?: unknown }>) {
  const result = await operation;
  return noContent(result);
}

export function TeamManagement({
  scope,
  managementId,
  onChanged,
  onDenied,
}: {
  scope: "organization" | "enterprise";
  managementId: string;
  onChanged: () => void;
  onDenied?: (error: unknown) => void;
}) {
  const { request } = useSession();
  const [current, setCurrent] = useState("");
  const [peopleTeam, setPeopleTeam] = useState("");
  return (
    <>
      {scope === "organization" ? (
        <TeamAction
          label="建立團隊"
          onChanged={onChanged}
          onDenied={onDenied}
          execute={(data, signal) => {
            if (!data.has("requestId")) data.set("requestId", crypto.randomUUID());
            return request(
              (api, s) =>
                api.POST("/api/v1/organizations/{organizationId}/teams", {
                  params: { path: { organizationId: managementId } },
                  signal: s,
                  body: {
                    name: String(data.get("name")).trim(),
                    initialMaintainerUserId: String(data.get("maintainer")).trim(),
                    requestId: String(data.get("requestId")),
                  },
                }),
              { signal },
            );
          }}
        >
          <FormField>
            團隊名稱
            <Input name="name" required maxLength={120} />
          </FormField>
          <FormField>
            初始維護者的平台使用者 ID
            <Input name="maintainer" required />
          </FormField>
        </TeamAction>
      ) : (
        <TeamAction
          key={`${scope}:${managementId}`}
          label="設定團隊"
          onChanged={onChanged}
          onDenied={onDenied}
          execute={(data, signal) => {
            const groupId = String(data.get("groupId") || "").trim();
            if (!String(data.get("teamId") || "").trim()) data.set("teamId", crypto.randomUUID());
            return request(
              (api, s) =>
                teamWrite(
                  api.PUT("/api/v1/teams/{teamId}/management", {
                    params: { path: { teamId: String(data.get("teamId")).trim() } },
                    body: {
                      groupId: groupId || undefined,
                      managementScope: scope,
                      managementId,
                      initialMaintainerUserId: String(data.get("maintainer")).trim(),
                    },
                    signal: s,
                  }),
                ),
              { signal },
            );
          }}
        >
          <FormField>
            LINE 群組 ID（選填，連結時須由指定設定人操作）
            <Input
              defaultValue={
                typeof window !== "undefined"
                  ? new URLSearchParams(window.location.search).get("setupGroup") || ""
                  : ""
              }
              name="groupId"
              pattern="C[0-9a-f]{32}"
            />
          </FormField>
          <FormField>
            既有團隊 ID（新建時留空）
            <Input name="teamId" />
          </FormField>
          <FormField>
            初始維護者的平台使用者 ID
            <Input name="maintainer" required />
          </FormField>
        </TeamAction>
      )}
      <TeamAction
        label="查詢團隊連結"
        onChanged={() => {}}
        execute={(data, signal) =>
          request(
            (api, s) =>
              api.GET("/api/v1/teams/{teamId}/line-binding", {
                params: { path: { teamId: String(data.get("lookupTeam")).trim() } },
                signal: s,
              }),
            { signal },
          ).then((value) => setCurrent(value.groupId || "尚未連結"))
        }
      >
        <FormField>
          查詢團隊 ID
          <Input name="lookupTeam" required />
        </FormField>
        {current && <p>{current}</p>}
      </TeamAction>
      <TeamAction
        key={`chat:${scope}:${managementId}`}
        label="更新聊天室連結"
        onChanged={() => {
          setCurrent("");
          onChanged();
        }}
        onDenied={onDenied}
        execute={(data, signal) => {
          if (!data.has("requestId"))
            data.set(
              "requestId",
              (data.get("operation") === "link" && String(data.get("approval") || "").trim()) ||
                crypto.randomUUID(),
            );
          return request(
            (api, s) =>
              teamWrite(
                api.PUT("/api/v1/teams/{teamId}/line-binding", {
                  params: { path: { teamId: String(data.get("bindingTeam")).trim() } },
                  body: {
                    groupId: String(data.get("bindingGroup")).trim(),
                    linked: data.get("operation") === "link",
                    requestId: String(data.get("requestId")),
                  },
                  signal: s,
                }),
              ),
            { signal },
          );
        }}
      >
        <FormField>
          聊天室核准的申請編號（分人連結時填寫）
          <Input name="approval" />
        </FormField>
        <FormField>
          要變更連結的團隊 ID
          <Input name="bindingTeam" required />
        </FormField>
        <FormField>
          要連結或解除的 LINE 群組 ID
          <Input
            defaultValue={
              typeof window !== "undefined"
                ? new URLSearchParams(window.location.search).get("setupGroup") || ""
                : ""
            }
            name="bindingGroup"
            required
            pattern="C[0-9a-f]{32}"
          />
        </FormField>
        <FormField>
          聊天室操作
          <NativeSelect name="operation">
            <NativeSelectOption value="link">連結聊天室</NativeSelectOption>
            <NativeSelectOption value="unlink">解除連結</NativeSelectOption>
          </NativeSelect>
        </FormField>
      </TeamAction>
      <details>
        <summary>依團隊 ID 管理成員</summary>
        <form
          onSubmit={(event) => {
            event.preventDefault();
            setPeopleTeam(String(new FormData(event.currentTarget).get("peopleTeam")).trim());
          }}
        >
          <FormField>
            團隊 ID
            <Input
              name="peopleTeam"
              required
              pattern="[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
            />
          </FormField>
          <Button type="submit">開啟成員名單</Button>
        </form>
        {peopleTeam && <TeamPeople key={peopleTeam} teamId={peopleTeam} />}
      </details>
    </>
  );
}

export function EnterpriseTeamAssignment({
  enterprise,
  onChanged,
  onDenied,
}: {
  enterprise: components["schemas"]["Enterprise"];
  onChanged: () => void;
  onDenied?: (error: unknown) => void;
}) {
  const { request } = useSession();
  if (!enterprise.teams.length || !enterprise.assignableOrganizations?.length) return null;
  return (
    <TeamAction
      key={enterprise.id}
      label="送出指派設定"
      onChanged={onChanged}
      onDenied={onDenied}
      execute={(data, signal) =>
        request(
          (api, s) => {
            const options = {
              params: {
                path: {
                  organizationId: String(data.get("organizationId")),
                  teamId: String(data.get("teamId")),
                },
              },
              signal: s,
            };
            return teamWrite(
              data.get("action") === "remove"
                ? api.DELETE(
                    "/api/v1/organizations/{organizationId}/enterprise-teams/{teamId}",
                    options,
                  )
                : api.PUT(
                    "/api/v1/organizations/{organizationId}/enterprise-teams/{teamId}",
                    options,
                  ),
            );
          },
          { signal },
        )
      }
    >
      <FormField>
        企業團隊
        <NativeSelect name="teamId" required>
          {enterprise.teams.map((team) => (
            <NativeSelectOption key={team.id} value={team.id}>
              {team.name || team.id}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </FormField>
      <FormField>
        旗下組織
        <NativeSelect name="organizationId" required>
          {enterprise.assignableOrganizations.map((org) => (
            <NativeSelectOption key={org.id} value={org.id}>
              {org.name || org.id}
            </NativeSelectOption>
          ))}
        </NativeSelect>
      </FormField>
      <FormField>
        操作
        <NativeSelect name="action">
          <NativeSelectOption value="assign">指派至組織</NativeSelectOption>
          <NativeSelectOption value="remove">移除指派</NativeSelectOption>
        </NativeSelect>
      </FormField>
    </TeamAction>
  );
}
