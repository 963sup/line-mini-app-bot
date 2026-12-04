import { useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "@/identity/Session";
import { PagePanel } from "@/shared/PagePanel";
import { ResourceAction } from "@/shared/ResourceAction";
import { FormField } from "@/shared/FormField";
import { Button } from "@/shared/ui/button";
import { Input } from "@/shared/ui/input";
import { errorMessage, useLatestRequest } from "@/shared/http/lifecycle";
import { noContent } from "@/shared/http/noContent";
type Repository = components["schemas"]["Repository"];
type Deleted = components["schemas"]["DeletedRepository"];

export function DeleteRepository({
  repository,
  onDeleted,
}: {
  repository: Repository;
  onDeleted: () => void;
}) {
  const { request } = useSession();
  return (
    <PagePanel heading="刪除儲存庫">
      <p>刪除會撤銷協作者、團隊授權與 LINE 綁定。您有 90 日可還原為私人儲存庫。</p>
      <ResourceAction
        label="刪除儲存庫"
        onChanged={onDeleted}
        execute={(data, signal) =>
          request(
            async (api, signal) =>
              noContent(
                await api.DELETE("/api/v1/repositories/{id}", {
                  params: { path: { id: repository.id } },
                  body: {
                    expectedVersion: repository.version,
                    fullName: String(data.get("fullName")),
                  },
                  signal,
                }),
              ),
            { signal },
          )
        }
      >
        <FormField>
          輸入 {repository.ownerId}/{repository.slug} 確認刪除
          <Input name="fullName" required autoComplete="off" />
        </FormField>
      </ResourceAction>
    </PagePanel>
  );
}

export function RepositoryRecovery({ actor, open }: { actor: string; open: (id: string) => void }) {
  const { request } = useSession();
  const { run, cancel } = useLatestRequest();
  const [organization, setOrganization] = useState("");
  const [page, setPage] = useState<Deleted[]>();
  const [cursor, setCursor] = useState<string>();
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  function load(after?: string) {
    setMessage("");
    setBusy(true);
    if (!after) {
      setPage(undefined);
      setCursor(undefined);
    }
    void run(
      (signal) =>
        request(
          (api, signal) =>
            api.GET("/api/v1/owners/{ownerType}/{ownerId}/deleted-repositories", {
              params: {
                path: {
                  ownerType: organization ? "ORGANIZATION" : "USER",
                  ownerId: organization || actor,
                },
                query: { cursor: after },
              },
              signal,
            }),
          { signal },
        ),
      (result) => {
        setPage((old) => (after ? [...(old ?? []), ...result.items] : result.items));
        setCursor(result.nextCursor);
        setBusy(false);
      },
      (err) => {
        setBusy(false);
        setPage(undefined);
        setCursor(undefined);
        setMessage(errorMessage(err));
      },
    );
  }
  return (
    <details>
      <summary>還原已刪除的儲存庫</summary>
      <form
        className="grid gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          load();
        }}
      >
        <FormField>
          組織 ID（留空查詢個人儲存庫）
          <Input
            value={organization}
            onChange={(e) => {
              cancel();
              setOrganization(e.target.value.trim());
              setPage(undefined);
              setCursor(undefined);
              setBusy(false);
              setMessage("");
            }}
          />
        </FormField>
        <Button type="submit" disabled={busy}>
          查詢可還原的儲存庫
        </Button>
      </form>
      {message && <p role="status">{message}</p>}
      {page?.length === 0 && <p>目前沒有可還原的儲存庫。</p>}
      <ul>
        {page?.map((item) => (
          <li key={item.id}>
            <strong>{item.name}</strong>
            <p>
              還原期限{" "}
              <time dateTime={item.restoreUntil}>
                {new Date(item.restoreUntil).toLocaleString()}
              </time>
            </p>
            <ResourceAction
              label="還原儲存庫"
              onChanged={() => open(item.id)}
              execute={(data, signal) =>
                request(
                  async (api, signal) =>
                    noContent(
                      await api.POST("/api/v1/repositories/{id}/restore", {
                        params: { path: { id: item.id } },
                        body: { expectedVersion: item.version, slug: String(data.get("slug")) },
                        signal,
                      }),
                    ),
                  { signal },
                )
              }
            >
              <FormField>
                還原後的網址名稱
                <Input name="slug" defaultValue={item.slug} required maxLength={63} />
              </FormField>
            </ResourceAction>
          </li>
        ))}
      </ul>
      {cursor && (
        <Button disabled={busy} onClick={() => load(cursor)}>
          載入更多已刪除的儲存庫
        </Button>
      )}
    </details>
  );
}
