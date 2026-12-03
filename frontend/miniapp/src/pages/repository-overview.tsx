import {
  replaceRepositoryLocation,
  repositoryLocation,
} from "@/business/repository/repositoryLocation";
import { PublicCollaboration } from "@/business/repository/PublicCollaboration";
import { useEffect, useState } from "react";
import { createAPIClient, type components } from "@repo/api-client";

type Overview = components["schemas"]["RepositoryOverview"];
type Label = components["schemas"]["Label"];

export default function RepositoryOverviewPage() {
  const [overview, setOverview] = useState<Overview>();
  const [target, setTarget] = useState<{ collection: "issues" | "discussions"; item: string }>();
  const [labels, setLabels] = useState<Label[]>([]);
  const [message, setMessage] = useState("正在讀取儲存庫……");

  useEffect(() => {
    const id = new URLSearchParams(window.location.search).get("id") ?? "";
    const location = repositoryLocation(window.location.pathname);
    if (!location?.source && !/^[0-9a-f]{32}$/.test(id)) {
      setMessage("找不到此儲存庫。");
      return;
    }
    const client = createAPIClient(window.location.origin);
    let pending: AbortController | undefined;
    const show = async () => {
      pending?.abort();
      const request = new AbortController();
      pending = request;
      try {
        let repositoryId = id;
        if (location?.source) {
          const { source, ...owner } = location;
          const { data } = await client.GET(
            "/api/v1/owners/{ownerType}/{ownerKey}/repositories/{slug}/{kind}/{number}",
            {
              params: { path: { ...owner, ...source } },
              signal: request.signal,
            },
          );
          if (request.signal.aborted) return;
          if (!data) {
            setMessage("找不到此資源，或您目前沒有讀取權限。");
            return;
          }
          repositoryId = data.repositoryId;
          replaceRepositoryLocation(location, data.canonicalUrl);
          setTarget({ collection: source.kind, item: data.id });
        }
        const [{ data, response }, catalog] = await Promise.all([
          client.GET("/api/v1/repositories/{id}/overview", {
            params: { path: { id: repositoryId } },
            signal: request.signal,
          }),
          client.GET("/api/v1/repositories/{repositoryId}/labels", {
            params: { path: { repositoryId } },
            signal: request.signal,
          }),
        ]);
        if (request.signal.aborted) return;
        if (data && catalog.data) {
          setOverview(data);
          setLabels(catalog.data.items);
        } else if (response.status === 404 || catalog.response.status === 404) {
          setMessage("找不到此儲存庫，或您目前沒有讀取權限。");
        } else {
          setMessage("目前無法讀取儲存庫，請重新整理頁面。");
        }
      } catch {
        if (!request.signal.aborted) setMessage("目前無法讀取儲存庫，請重新整理頁面。");
      }
    };
    const hide = () => {
      pending?.abort();
      setOverview(undefined);
      setLabels([]);
      setMessage("正在讀取儲存庫……");
    };
    const restore = (event: PageTransitionEvent) => {
      if (event.persisted) show();
    };
    show();
    window.addEventListener("pagehide", hide);
    window.addEventListener("pageshow", restore);
    return () => {
      pending?.abort();
      window.removeEventListener("pagehide", hide);
      window.removeEventListener("pageshow", restore);
    };
  }, []);

  return (
    <main className="mx-auto grid max-w-3xl gap-4 px-4 py-8">
      {overview ? (
        <>
          <h1 className="break-words text-2xl font-semibold">{overview.name}</h1>
          <p className="break-words text-sm text-muted-foreground">{overview.slug}</p>
          {labels.length > 0 && (
            <ul aria-label="標籤" className="flex flex-wrap gap-2">
              {labels.map((label) => (
                <li key={label.id} className="rounded-md border px-2 py-1 text-sm">
                  {label.name}
                </li>
              ))}
            </ul>
          )}
          <PublicCollaboration repositoryId={overview.id} target={target} />
          <a
            href={`/miniapp/repositories?${new URLSearchParams({ id: overview.id })}`}
            className="justify-self-start underline"
          >
            開啟工作區
          </a>
        </>
      ) : (
        <p role="status">{message}</p>
      )}
    </main>
  );
}
