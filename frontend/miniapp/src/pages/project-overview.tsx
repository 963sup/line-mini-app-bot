import { createAPIClient, type components } from "@repo/api-client";
import { useEffect, useState } from "react";

type Project = components["schemas"]["Project"];
type References = components["schemas"]["ProjectReferencePage"];

export default function ProjectOverview() {
  const [pages, setPages] = useState([""]);
  const [data, setData] = useState<{ project: Project; references: References }>();
  const [message, setMessage] = useState("正在讀取專案……");
  const cursor = pages[pages.length - 1] ?? "";
  useEffect(() => {
    const query = new URLSearchParams(window.location.search);
    const ownerType = query.get("ownerType");
    const ownerId = query.get("ownerId") ?? "";
    const id = query.get("id") ?? "";
    if ((ownerType !== "organization" && ownerType !== "user") || !ownerId || !id) {
      setMessage("找不到此專案。");
      return;
    }
    const path = { ownerType, ownerId, id } as const;
    const api = createAPIClient(window.location.origin);
    let pending: AbortController | undefined;
    function clear() {
      pending?.abort();
      setData(undefined);
      setMessage("正在讀取專案……");
    }
    async function load() {
      clear();
      const request = new AbortController();
      pending = request;
      try {
        const [project, references] = await Promise.all([
          api.GET("/api/v1/owners/{ownerType}/{ownerId}/projects/{id}", {
            params: { path },
            signal: request.signal,
          }),
          api.GET("/api/v1/owners/{ownerType}/{ownerId}/projects/{id}/references", {
            params: { path, query: { cursor: cursor || undefined } },
            signal: request.signal,
          }),
        ]);
        if (request.signal.aborted) return;
        if (project.data && references.data) {
          setData({ project: project.data, references: references.data });
        } else {
          setMessage("無法讀取專案，請確認網址及目前的存取權限。");
        }
      } catch {
        if (!request.signal.aborted) setMessage("讀取專案失敗，請重新整理。");
      }
    }
    const restore = (event: PageTransitionEvent) => {
      if (event.persisted) void load();
    };
    void load();
    window.addEventListener("pagehide", clear);
    window.addEventListener("pageshow", restore);
    return () => {
      pending?.abort();
      window.removeEventListener("pagehide", clear);
      window.removeEventListener("pageshow", restore);
    };
  }, [cursor]);

  if (!data)
    return (
      <main className="mx-auto max-w-3xl p-6">
        <p role="status">{message}</p>
      </main>
    );
  const { project, references } = data;
  return (
    <main className="mx-auto grid max-w-3xl gap-6 p-6">
      <h1 className="text-2xl font-semibold">{project.title}</h1>
      {project.body && <p className="whitespace-pre-wrap">{project.body}</p>}
      {project.settings?.views.length ? (
        <section>
          <h2 className="font-semibold">檢視</h2>
          <ul>
            {project.settings.views.map((view) => (
              <li key={view.id}>{view.name}</li>
            ))}
          </ul>
        </section>
      ) : null}
      <section>
        <h2 className="font-semibold">專案引用</h2>
        {references.items.length ? (
          <ul>
            {references.items.map((ref) => (
              <li key={ref.id}>{ref.sourceTitle}</li>
            ))}
          </ul>
        ) : (
          <p>目前沒有可讀取的引用。</p>
        )}
      </section>
      {(pages.length > 1 || references.nextCursor) && (
        <nav aria-label="專案引用分頁" className="flex gap-4">
          {pages.length > 1 && (
            <button
              onClick={() => {
                setData(undefined);
                setPages(pages.slice(0, -1));
              }}
            >
              上一頁
            </button>
          )}
          {references.nextCursor && (
            <button
              onClick={() => {
                setData(undefined);
                setPages([...pages, references.nextCursor]);
              }}
            >
              下一頁
            </button>
          )}
        </nav>
      )}
    </main>
  );
}
