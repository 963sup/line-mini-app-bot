import { useEffect, useState } from "react";
import { useSession } from "@/identity/Session";
import { FormField } from "@/shared/FormField";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { ResourceAction } from "@/shared/ResourceAction";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { noContent } from "@/shared/http/noContent";
import { NativeSelect, NativeSelectOption } from "@/shared/ui/native_select";

export function TeamHierarchy({
  teamId,
  candidates,
  canEdit,
}: {
  teamId: string;
  candidates: { teamId: string; name?: string }[];
  canEdit: boolean;
}) {
  const { request, user } = useSession();
  const { run, cancel } = useLatestRequest();
  const [ancestors, setAncestors] = useState<string[] | null>(null);
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!user) return;
    setAncestors(null);
    setError("");
    void run(
      (signal) =>
        request(
          (api, requestSignal) =>
            api.GET("/api/v1/teams/{teamId}/ancestors", {
              params: { path: { teamId } },
              signal: requestSignal,
            }),
          { signal },
        ),
      (result) => setAncestors(result.teamIds),
      (cause) => setError(errorMessage(cause) || "無法讀取團隊階層。"),
    );
    return cancel;
  }, [user, request, teamId, attempt, run, cancel]);

  const reload = () => setAttempt((value) => value + 1);
  return (
    <div className="grid gap-3">
      <ReadFeedback
        busy={ancestors === null && !error}
        label="載入團隊階層中…"
        message={error}
        onRetry={error ? reload : undefined}
      />
      {ancestors && (
        <p className="break-words text-sm">
          {ancestors.length
            ? ancestors
                .map((id) => candidates.find((team) => team.teamId === id)?.name || id)
                .join(" → ")
            : "此團隊位於最上層。"}
        </p>
      )}
      {canEdit && ancestors && (
        <ResourceAction
          label="儲存上層團隊"
          onChanged={reload}
          onDenied={reload}
          execute={(data, signal) => {
            const parentTeamId = String(data.get("parentTeamId") ?? "");
            return request(
              async (api, requestSignal) => {
                const options = { params: { path: { teamId } }, signal: requestSignal };
                const result = parentTeamId
                  ? await api.PUT("/api/v1/teams/{teamId}/parent", {
                      ...options,
                      body: { parentTeamId },
                    })
                  : await api.DELETE("/api/v1/teams/{teamId}/parent", options);
                return noContent(result);
              },
              { signal },
            );
          }}
        >
          <FormField>
            上層團隊
            <NativeSelect key={ancestors[0]} name="parentTeamId" defaultValue={ancestors[0] ?? ""}>
              <NativeSelectOption value="">無（移至最上層）</NativeSelectOption>
              {candidates
                .filter((team) => team.teamId !== teamId)
                .map((team) => (
                  <NativeSelectOption key={team.teamId} value={team.teamId}>
                    {team.name || team.teamId}
                  </NativeSelectOption>
                ))}
            </NativeSelect>
          </FormField>
        </ResourceAction>
      )}
    </div>
  );
}
