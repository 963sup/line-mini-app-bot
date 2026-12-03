import { useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { FormField } from "@/shared/FormField";
import { PagePanel } from "@/shared/PagePanel";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { ResourceAction } from "@/shared/ResourceAction";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { noContent } from "@/shared/http/noContent";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

type Settings = components["schemas"]["ProjectAccessSettings"];
type Grant = components["schemas"]["ProjectGrant"];
type Path = { ownerType: "user" | "organization"; ownerId: string; id: string };
const grants = "/api/v1/owners/{ownerType}/{ownerId}/projects/{id}/grants" as const;
const grant =
  "/api/v1/owners/{ownerType}/{ownerId}/projects/{id}/grants/{subjectType}/{subjectId}" as const;
const access = "/api/v1/owners/{ownerType}/{ownerId}/projects/{id}/access" as const;

export function ProjectAccessEditor({ path, onChanged }: { path: Path; onChanged: () => void }) {
  const { request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [settings, setSettings] = useState<Settings>();
  const [message, setMessage] = useState("");
  const [attempt, retry] = useState(0);
  const { ownerType, ownerId, id } = path;
  useEffect(() => {
    setSettings(undefined);
    setMessage("");
    void run(
      (signal) =>
        request(
          (api, s) => api.GET(grants, { params: { path: { ownerType, ownerId, id } }, signal: s }),
          { signal },
        ),
      setSettings,
      (err) => setMessage(errorMessage(err)),
    );
    return cancel;
  }, [ownerType, ownerId, id, request, run, cancel, attempt]);
  return (
    <PagePanel heading="專案存取權">
      <ReadFeedback
        busy={!settings && !message}
        label="正在讀取權限…"
        message={message}
        onRetry={() => retry((v) => v + 1)}
      />
      {settings && (
        <>
          <ResourceAction
            label="儲存存取設定"
            onChanged={onChanged}
            execute={(form, signal) =>
              request(
                async (api, s) =>
                  noContent(
                    await api.PUT(access, {
                      params: { path },
                      signal: s,
                      body: {
                        expectedVersion: settings.version,
                        visibility: form.get("visibility") as Settings["visibility"],
                        baseRole: (form.get("baseRole") || "none") as Settings["baseRole"],
                      },
                    }),
                  ),
                { signal },
              )
            }
          >
            <FormField>
              專案可見性
              <NativeSelect name="visibility" defaultValue={settings.visibility}>
                <NativeSelectOption value="private">私人</NativeSelectOption>
                <NativeSelectOption value="public">公開</NativeSelectOption>
              </NativeSelect>
            </FormField>
            {ownerType === "organization" && (
              <FormField>
                組織成員的基本權限
                <NativeSelect name="baseRole" defaultValue={settings.baseRole}>
                  <NativeSelectOption value="none">無</NativeSelectOption>
                  <NativeSelectOption value="read">閱讀</NativeSelectOption>
                  <NativeSelectOption value="write">編輯</NativeSelectOption>
                </NativeSelect>
              </FormField>
            )}
          </ResourceAction>
          {settings.grants.length > 0 && (
            <ul aria-label="已授權的協作者">
              {settings.grants.map((g) => (
                <li key={g.subjectType + g.subjectId}>
                  {g.subjectType === "user" ? "個人" : "團隊"} · {g.subjectId} · {g.role}
                  <ResourceAction
                    children={null}
                    label="撤除授權"
                    onChanged={onChanged}
                    execute={(_, signal) =>
                      request(
                        async (api, s) =>
                          noContent(
                            await api.DELETE(grant, {
                              params: {
                                path: {
                                  ...path,
                                  subjectType: g.subjectType,
                                  subjectId: g.subjectId,
                                },
                                query: { expectedVersion: settings.version },
                              },
                              signal: s,
                            }),
                          ),
                        { signal },
                      )
                    }
                  />
                </li>
              ))}
            </ul>
          )}
          <ResourceAction
            label="設定協作者角色"
            onChanged={onChanged}
            execute={(form, signal) =>
              request(
                async (api, s) =>
                  noContent(
                    await api.PUT(grant, {
                      params: {
                        path: {
                          ...path,
                          subjectType: form.get("subjectType") as Grant["subjectType"],
                          subjectId: String(form.get("subjectId")).trim(),
                        },
                      },
                      signal: s,
                      body: {
                        expectedVersion: settings.version,
                        role: form.get("role") as Grant["role"],
                      },
                    }),
                  ),
                { signal },
              )
            }
          >
            <FormField>
              協作者類型
              <NativeSelect name="subjectType">
                <NativeSelectOption value="user">個人</NativeSelectOption>
                {ownerType === "organization" && (
                  <NativeSelectOption value="team">同組織團隊</NativeSelectOption>
                )}
              </NativeSelect>
            </FormField>
            <FormField>
              帳戶或團隊 ID
              <Input required name="subjectId" />
            </FormField>
            <FormField>
              專案角色
              <NativeSelect name="role">
                <NativeSelectOption value="read">閱讀</NativeSelectOption>
                <NativeSelectOption value="write">編輯</NativeSelectOption>
                <NativeSelectOption value="admin">管理</NativeSelectOption>
              </NativeSelect>
            </FormField>
          </ResourceAction>
        </>
      )}
    </PagePanel>
  );
}
