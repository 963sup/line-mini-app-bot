import { publicAuthorName } from "@/shared/CommentByline";
import { PublicResourceChanges } from "@/business/change/ResourceChanges";
import { createAPIClient, type components } from "@repo/api-client";
import { useEffect, useState } from "react";

const collections = {
  issues: "議題",
  discussions: "討論",
  milestones: "里程碑",
  "wiki-pages": "Wiki",
};
type Collection = keyof typeof collections;

const endpoints = {
  issues: {
    list: "/api/v1/repositories/{repositoryId}/issues",
    detail: "/api/v1/repositories/{repositoryId}/issues/{id}",
  },
  discussions: {
    list: "/api/v1/repositories/{repositoryId}/discussions",
    detail: "/api/v1/repositories/{repositoryId}/discussions/{id}",
  },
  milestones: {
    list: "/api/v1/repositories/{repositoryId}/milestones",
    detail: "/api/v1/repositories/{repositoryId}/milestones/{id}",
  },
  "wiki-pages": {
    list: "/api/v1/repositories/{repositoryId}/wiki-pages",
    detail: "/api/v1/repositories/{repositoryId}/wiki-pages/{id}",
  },
} as const;

type Attribution = components["schemas"]["PublicAttribution"];
type Content = { author?: Attribution; id: string; title: string; body?: string; version?: number };
type Result = {
  children?: { author?: Attribution; key: string; title: string; body: string }[];
  items: Content[];
  nextCursor?: string | null;
};

export function PublicCollaboration({
  repositoryId,
  target,
}: {
  repositoryId: string;
  target?: { collection: Collection; item: string };
}) {
  const [result, setResult] = useState<Result>();
  const [message, setMessage] = useState("");
  const [collection, setCollection] = useState<Collection>();
  const [selected, setSelected] = useState("");

  useEffect(() => {
    const query = new URLSearchParams(window.location.search);
    const kind = target?.collection ?? query.get("collection");
    setResult(undefined);
    setMessage("");
    if (!kind || !Object.hasOwn(collections, kind)) return;
    const resource = kind as Collection;
    const id = target?.item ?? query.get("item") ?? "";
    const cursor = query.get("cursor") ?? undefined;
    setCollection(resource);
    setSelected(id);
    const request = new AbortController();
    const client = createAPIClient(window.location.origin);
    async function load() {
      if (id) {
        const { data } = await client.GET(endpoints[resource].detail, {
          params: { path: { repositoryId, id } },
          signal: request.signal,
        });
        if (!data) throw new Error();
        const options = {
          params: { path: { repositoryId, id }, query: { cursor } },
          signal: request.signal,
        };
        if (resource === "discussions" || resource === "issues") {
          const { data: comments } =
            resource === "issues"
              ? await client.GET(
                  "/api/v1/repositories/{repositoryId}/issues/{id}/comments",
                  options,
                )
              : await client.GET(
                  "/api/v1/repositories/{repositoryId}/discussions/{id}/comments",
                  options,
                );
          if (!comments) throw new Error();
          return {
            items: [data],
            children: comments.items.map((c) => ({
              key: c.id,
              title: "留言",
              body: c.body,
              author: c.author,
            })),
            nextCursor: comments.nextCursor,
          };
        }
        if (resource === "wiki-pages") {
          const { data: revisions } = await client.GET(
            "/api/v1/repositories/{repositoryId}/wiki-pages/{id}/revisions",
            options,
          );
          if (!revisions) throw new Error();
          return {
            items: [data],
            children: revisions.items.map((r) => ({
              key: String(r.version),
              title: "第 " + r.version + " 版 · " + r.title,
              body: r.body,
            })),
            nextCursor: revisions.nextCursor,
          };
        }
        return { items: [data] };
      }
      const { data } = await client.GET(endpoints[resource].list, {
        params: { path: { repositoryId }, query: { cursor } },
        signal: request.signal,
      });
      if (!data) throw new Error();
      return data;
    }
    void load().then(
      (data) => {
        if (!request.signal.aborted) setResult(data);
      },
      () => {
        if (!request.signal.aborted) setMessage("無法讀取此內容，請重新確認存取權限。");
      },
    );
    return () => request.abort();
  }, [repositoryId, target]);

  function locationFor(kind: string, extra: Record<string, string> = {}) {
    return (
      "/repository-overview?" +
      new URLSearchParams({ id: repositoryId, collection: kind, ...extra })
    );
  }
  return (
    <section>
      <nav aria-label="協作內容" className="flex flex-wrap gap-4">
        {Object.entries(collections).map(([kind, label]) => (
          <a key={kind} href={locationFor(kind)} className="underline">
            {label}
          </a>
        ))}
      </nav>
      {collection && (
        <>
          <h2 className="my-3 text-lg font-semibold">{collections[collection]}</h2>
          {!result ? (
            <p role="status">{message || "載入中……"}</p>
          ) : (
            <>
              {result.items.length === 0 && <p>此頁沒有項目。</p>}
              {result.items.map((item) =>
                selected ? (
                  <article key={item.id}>
                    <h3>{item.title}</h3>
                    {item.author && <p>{publicAuthorName(item.author)}</p>}
                    <p className="whitespace-pre-wrap break-words">{item.body}</p>
                    {item.version && (collection === "wiki-pages" || collection === "issues") && (
                      <PublicResourceChanges
                        key={item.id + ":" + item.version}
                        kind={collection === "issues" ? "issue" : "wiki"}
                        repositoryId={repositoryId}
                        id={item.id}
                        version={item.version}
                      />
                    )}
                  </article>
                ) : (
                  <p key={item.id}>
                    <a className="underline" href={locationFor(collection, { item: item.id })}>
                      {item.title}
                    </a>
                  </p>
                ),
              )}
              {result.children?.map((child) => (
                <article key={child.key}>
                  <h4>{child.title}</h4>
                  {child.author && <p>{publicAuthorName(child.author)}</p>}
                  <p className="whitespace-pre-wrap break-words">{child.body}</p>
                </article>
              ))}
              {result.nextCursor && (
                <a
                  className="underline"
                  href={locationFor(collection, {
                    ...(selected ? { item: selected } : {}),
                    cursor: result.nextCursor,
                  })}
                >
                  下一頁
                </a>
              )}
            </>
          )}
        </>
      )}
    </section>
  );
}
