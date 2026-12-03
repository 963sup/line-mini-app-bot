import { useCallback, useEffect, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { ResourceAction } from "@/shared/ResourceAction";
import { noContent } from "@/shared/http/noContent";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { Button } from "@/shared/ui/button";

type Item = components["schemas"]["TeamRepositoryAccess"];

export function TeamRepositories({ teamId }: { teamId: string }) {
  const { user, request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [items, setItems] = useState<Item[]>([]);
  const [cursor, setCursor] = useState("");
  const [busy, setBusy] = useState(true);
  const [message, setMessage] = useState("");
  const load = useCallback(
    (after = "") => {
      if (!user) return;
      setBusy(true);
      setMessage("");
      if (!after) {
        setItems([]);
        setCursor("");
      }
      void run(
        (signal) =>
          request(
            (api, s) =>
              api.GET("/api/v1/teams/{teamId}/repositories", {
                params: { path: { teamId }, query: { cursor: after || undefined } },
                signal: s,
              }),
            { signal },
          ),
        (page) => {
          setItems((previous) => (after ? [...previous, ...page.items] : page.items));
          setCursor(page.nextCursor);
          setBusy(false);
        },
        (error) => {
          setItems([]);
          setCursor("");
          setMessage(errorMessage(error) || "無法讀取團隊儲存庫。");
          setBusy(false);
        },
      );
    },
    [request, run, teamId, user],
  );
  useEffect(() => {
    load();
    return cancel;
  }, [load, cancel]);

  return (
    <div className="grid gap-3">
      <ReadFeedback busy={busy} label="載入儲存庫中…" message={message} onRetry={() => load()} />
      {!busy && !message && !items.length && !cursor && <p>尚無可用的儲存庫。</p>}
      {items.map((item) => (
        <section key={item.id} className="grid gap-2 border-b py-2">
          <a href={`/miniapp/repositories?id=${item.id}`} className="font-medium underline">
            {item.name}
          </a>
          <ul className="grid gap-1 text-sm">
            {item.sources.map((source) => (
              <li key={source.teamId}>
                {source.inherited ? `繼承自 ${source.teamId}` : "本隊直接授權"} · {source.role}
              </li>
            ))}
          </ul>
          {item.canRemove && (
            <ResourceAction
              label="撤除本隊直接授權"
              onChanged={() => load()}
              execute={(data, signal) => {
                if (!data.has("key")) data.set("key", crypto.randomUUID());
                return request(
                  (api, s) =>
                    api
                      .DELETE("/api/v1/repositories/{id}/team-grants/{teamId}", {
                        params: {
                          path: { id: item.id, teamId },
                          header: { "Idempotency-Key": String(data.get("key")) },
                        },
                        signal: s,
                      })
                      .then(noContent),
                  { signal },
                );
              }}
            >
              <p className="text-sm">其他團隊或繼承來源仍依原設定生效。</p>
            </ResourceAction>
          )}
        </section>
      ))}
      {cursor && (
        <Button variant="outline" disabled={busy} onClick={() => load(cursor)}>
          載入更多
        </Button>
      )}
    </div>
  );
}
