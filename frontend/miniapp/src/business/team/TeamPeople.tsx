import { useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { FormField } from "@/shared/FormField";
import { ResourceAction } from "@/shared/ResourceAction";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

export function TeamPeople({ teamId }: { teamId: string }) {
  const { user } = useSession();
  return user ? <TeamRoster key={user.userId + teamId} teamId={teamId} /> : null;
}

function TeamRoster({ teamId }: { teamId: string }) {
  const { request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [roster, setRoster] = useState<components["schemas"]["TeamRoster"]>();
  const [message, setMessage] = useState("");
  const [attempt, refresh] = useState(0);
  const [target, setTarget] = useState("");
  useEffect(() => {
    setRoster(undefined);
    setMessage("");
    void run(
      (signal) =>
        request(
          (api, s) =>
            api.GET("/api/v1/teams/{teamId}/members", { params: { path: { teamId } }, signal: s }),
          { signal },
        ),
      setRoster,
      (error) => setMessage(errorMessage(error)),
    );
    return cancel;
  }, [run, cancel, teamId, request, attempt]);
  if (!roster)
    return (
      <p role="status">
        {message || "載入成員中…"}{" "}
        {message && <Button onClick={() => refresh((v) => v + 1)}>重新讀取</Button>}
      </p>
    );
  const member = roster.members.find((person) => person.userId === target);
  return (
    <>
      <ul>
        {roster.members
          .filter((person) => person.active)
          .map((person) => (
            <li key={person.memberId}>
              {person.userId || person.memberId.slice(0, 12)}（
              {person.role === "member" ? "成員" : "維護者"}）
              {roster.canManageMembers &&
                person.userId &&
                (roster.canManageMaintainers || person.role === "member") && (
                  <Button onClick={() => setTarget(person.userId || "")}>選取成員</Button>
                )}
            </li>
          ))}
      </ul>
      {roster.canManageMembers && (
        <ResourceAction
          label="儲存成員資格"
          onChanged={() => refresh((v) => v + 1)}
          onDenied={() => refresh((v) => v + 1)}
          execute={(data, signal) => {
            if (!data.has("requestId")) data.set("requestId", crypto.randomUUID());
            const role = String(
              data.get("role"),
            ) as components["schemas"]["TeamMemberChange"]["role"];
            return request(
              async (api, s) => {
                const result = await api.PUT("/api/v1/teams/{teamId}/members/{userId}", {
                  params: { path: { teamId, userId: String(data.get("userId")) } },
                  body: {
                    role,
                    expectedVersion: member?.version ?? 0,
                    requestId: String(data.get("requestId")),
                  },
                  signal: s,
                });
                return { ...result, data: result.response.status === 204 ? null : undefined };
              },
              { signal },
            );
          }}
        >
          <FormField>
            成員的平台使用者 ID
            <Input
              name="userId"
              value={target}
              onChange={(e) => setTarget(e.target.value.trim())}
              required
              pattern="[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
            />
          </FormField>
          <FormField>
            資格
            <NativeSelect
              key={target}
              name="role"
              defaultValue={member?.active ? member.role : "member"}
            >
              <NativeSelectOption value="member">成員</NativeSelectOption>
              {roster.canManageMaintainers && (
                <NativeSelectOption value="maintainer">維護者</NativeSelectOption>
              )}
              {member?.active && (roster.canManageMaintainers || member.role === "member") && (
                <NativeSelectOption value="removed">撤銷</NativeSelectOption>
              )}
            </NativeSelect>
          </FormField>
        </ResourceAction>
      )}
      <Button onClick={() => refresh((v) => v + 1)}>重新讀取名單</Button>
    </>
  );
}
