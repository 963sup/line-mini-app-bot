import type { components } from "@repo/api-client";
import type { Request } from "@/identity/Session";

export type SourceKind = components["schemas"]["ProjectItemAddition"]["sourceType"] | "subobject";
export type SourceOption = { id: string; title: string };

export async function loadSourcePage(
  request: Request,
  signal: AbortSignal,
  repositoryId: string,
  kind: SourceKind,
  cursor: string,
  parentId?: string,
): Promise<{ items: SourceOption[]; nextCursor: string }> {
  const path = { repositoryId };
  const query = { cursor: cursor || undefined };
  if (kind === "object" || kind === "subobject") {
    const page = await request(
      (client, s) =>
        client.GET("/api/v1/repositories/{repositoryId}/objects", {
          signal: s,
          params: { path, query: kind === "subobject" ? { ...query, parentId } : query },
        }),
      { signal },
    );
    return {
      items: page.items.map(({ id, name, quantity, unit }) => ({
        id,
        title: `${name} · ${quantity} ${unit}`,
      })),
      nextCursor: page.nextCursor,
    };
  }
  if (kind === "discussion") {
    const page = await request(
      (client, s) =>
        client.GET("/api/v1/repositories/{repositoryId}/discussions", {
          signal: s,
          params: { path, query },
        }),
      { signal },
    );
    return {
      items: page.items.map(({ id, title }) => ({ id, title })),
      nextCursor: page.nextCursor,
    };
  }
  const page = await request(
    (client, s) =>
      client.GET("/api/v1/repositories/{repositoryId}/issues", {
        signal: s,
        params: { path, query },
      }),
    { signal },
  );
  return {
    items: page.items.map(({ id, number, title }) => ({ id, title: `#${number} ${title}` })),
    nextCursor: page.nextCursor,
  };
}
