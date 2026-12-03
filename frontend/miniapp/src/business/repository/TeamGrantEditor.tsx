import { useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { FormField } from "@/shared/FormField";
import { PagePanel } from "@/shared/PagePanel";
import { ResourceAction } from "@/shared/ResourceAction";
import { noContent } from "@/shared/http/noContent";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

type Team = components["schemas"]["RepositoryTeamGrantOption"];
type Role = components["schemas"]["RepositoryTeamGrantChange"]["role"];
const roles: Role[] = ["read", "triage", "moderate", "write", "maintain", "admin"];

export function TeamGrantEditor({ id }: { id: string }) {
  const { request, user } = useSession();
  const { run, cancel } = useLatestRequest();
  const [teams, setTeams] = useState<Team[] | null>(null);
  const [message, setMessage] = useState("");
  const [selected, setSelected] = useState("");
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    setTeams(null);
    setMessage("");
    if (!user) return;
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/repositories/{id}/team-grants", {
              params: { path: { id } },
              signal: s,
            }),
          { signal },
        ),
      (value) => {
        setTeams(value.items);
        setSelected((current) =>
          value.items.some((team) => team.teamId === current)
            ? current
            : value.items[0]?.teamId || "",
        );
      },
      (error) => setMessage(errorMessage(error) || "無法讀取組織團隊。"),
    );
    return cancel;
  }, [id, request, run, cancel, attempt, user]);
  const currentRole = teams?.find((team) => team.teamId === selected)?.role;
  const reload = () => setAttempt((value) => value + 1);
  return (
    <PagePanel heading="團隊授權">
      <ReadFeedback
        busy={!teams && !message}
        label="載入團隊中…"
        message={message}
        onRetry={reload}
      />
      {teams?.length === 0 && <p>目前沒有可選的組織團隊。</p>}
      {teams && teams.length > 0 && (
        <ResourceAction
          label="套用團隊直接授權"
          onChanged={reload}
          execute={(data, signal) => {
            if (!data.has("key")) data.set("key", crypto.randomUUID());
            const teamId = String(data.get("teamId"));
            const role = data.get("role") as Role | "";
            return request(
              async (api, s) => {
                const options = {
                  params: {
                    path: { id, teamId },
                    header: { "Idempotency-Key": String(data.get("key")) },
                  },
                  signal: s,
                };
                return noContent(
                  role
                    ? await api.PUT("/api/v1/repositories/{id}/team-grants/{teamId}", {
                        ...options,
                        body: { role },
                      })
                    : await api.DELETE("/api/v1/repositories/{id}/team-grants/{teamId}", options),
                );
              },
              { signal },
            );
          }}
        >
          <FormField>
            團隊
            <NativeSelect
              name="teamId"
              value={selected}
              onChange={(event) => setSelected(event.target.value)}
              required
            >
              {teams.map((team) => (
                <NativeSelectOption key={team.teamId} value={team.teamId}>
                  {team.name || team.teamId}
                  {team.role ? ` · ${team.role}` : ""}
                </NativeSelectOption>
              ))}
            </NativeSelect>
          </FormField>
          <FormField>
            角色
            <NativeSelect key={selected} name="role" defaultValue={currentRole ?? "read"}>
              {roles.map((role) => (
                <NativeSelectOption key={role} value={role}>
                  {role}
                </NativeSelectOption>
              ))}
              <NativeSelectOption value="">撤除直接授權</NativeSelectOption>
            </NativeSelect>
          </FormField>
        </ResourceAction>
      )}
    </PagePanel>
  );
}
