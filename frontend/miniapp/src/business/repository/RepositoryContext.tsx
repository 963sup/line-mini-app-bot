import React, { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { components } from "@repo/api-client";
import { useSession } from "../../identity/Session";
import { errorMessage, useLatestRequest } from "../../shared/http/lifecycle";

type Repository = components["schemas"]["Repository"];
type LocationKind = "issues" | "discussions";
type RepositoryPath = {
  ownerType: "user" | "organization";
  ownerKey: string;
  slug: string;
  source?: { kind: LocationKind; number: string };
};
type Route = { ready: boolean; scope: string; selected: string; resourcePath?: RepositoryPath };
type ResolvedLocation = {
  repositoryId: string;
  canonicalUrl: string;
  source?: { kind: LocationKind; id: string };
};

function repositoryLocation(path: string): RepositoryPath | undefined {
  const parts =
    /^\/(u|o)\/([a-f0-9-]{36})\/([a-z0-9-]{1,63})(?:\/(issues|discussions)\/([1-9][0-9]{0,15}))?$/.exec(
      path,
    );
  if (!parts) return;
  const [, prefix, ownerKey, slug, kind, number] = parts;
  return {
    ownerType: prefix === "u" ? "user" : "organization",
    ownerKey,
    slug,
    source: kind === "issues" || kind === "discussions" ? { kind, number } : undefined,
  };
}
type Catalog = {
  owner: string;
  items: Repository[];
  cursor: string;
  busy: boolean;
  failed: boolean;
  status: string;
};
type Detail = {
  owner: string;
  id: string;
  item: Repository | null;
  busy: boolean;
  status: string;
  failed: boolean;
};
const emptyCatalog: Catalog = {
  owner: "",
  items: [],
  cursor: "",
  busy: false,
  failed: false,
  status: "",
};
const emptyDetail: Detail = {
  owner: "",
  id: "",
  item: null,
  busy: false,
  status: "",
  failed: false,
};

function repositoryRoute(): Route {
  const params = new URLSearchParams(location.search);
  let resourcePath = repositoryLocation(location.pathname);
  let scope = params.get("id") || "";
  try {
    const nested = params.get("liff.state");
    if (nested) {
      const url = new URL(nested, location.origin);
      if (url.origin === location.origin) {
        resourcePath ||= repositoryLocation(url.pathname);
        scope ||= url.searchParams.get("id") || "";
      }
    }
  } catch {}
  return resourcePath
    ? { ready: false, scope: "", selected: "", resourcePath }
    : { ready: true, scope, selected: scope || params.get("selected") || "" };
}

function useRepositoryState(workflow: string) {
  const { user, epoch, request } = useSession();
  const [input, setRoute] = useState<Route>({ ready: false, scope: "", selected: "" });
  const actor = user ? `${epoch}:${user.userId}` : "";
  const deepLink = input.resourcePath;
  const [resolution, setResolution] = useState<{
    actor: string;
    path: RepositoryPath;
    value?: ResolvedLocation;
    error?: string;
  }>();
  const [retryLocation, setRetryLocation] = useState(0);
  const { run: resolveLocation, cancel: cancelLocation } = useLatestRequest();
  const currentResolution =
    deepLink && resolution?.actor === actor && resolution.path === deepLink
      ? resolution
      : undefined;
  const target = currentResolution?.value;
  const targetId = target?.repositoryId || "";
  const route = useMemo(
    () => (targetId ? { ready: true, scope: targetId, selected: targetId } : input),
    [input, targetId],
  );

  useEffect(() => {
    if (!actor || !deepLink) return;
    setResolution(undefined);
    void resolveLocation(
      async (signal): Promise<ResolvedLocation> => {
        const { source, ...path } = deepLink;
        if (source) {
          const located = await request(
            (client, s) =>
              client.GET(
                "/api/v1/owners/{ownerType}/{ownerKey}/repositories/{slug}/{kind}/{number}",
                { signal: s, params: { path: { ...path, ...source } } },
              ),
            { signal },
          );
          return {
            repositoryId: located.repositoryId,
            canonicalUrl: located.canonicalUrl,
            source: { kind: source.kind, id: located.id },
          };
        }
        const repository = await request(
          (client, s) =>
            client.GET("/api/v1/owners/{ownerType}/{ownerKey}/repositories/{slug}", {
              signal: s,
              params: { path },
            }),
          { signal },
        );
        const prefix = path.ownerType === "user" ? "u" : "o";
        return {
          repositoryId: repository.id,
          canonicalUrl: `/${prefix}/${path.ownerKey}/${repository.slug}`,
        };
      },
      (value) => setResolution({ actor, path: deepLink, value }),
      (error) => setResolution({ actor, path: deepLink, error: errorMessage(error) }),
    );
    return cancelLocation;
  }, [actor, deepLink, request, resolveLocation, cancelLocation, retryLocation]);
  useEffect(() => {
    if (!target || !deepLink) return;
    const canonical = repositoryLocation(target.canonicalUrl);
    if (
      canonical &&
      canonical.ownerType === deepLink.ownerType &&
      canonical.ownerKey === deepLink.ownerKey &&
      canonical.source?.kind === deepLink.source?.kind &&
      canonical.source?.number === deepLink.source?.number
    ) {
      window.history.replaceState(window.history.state, "", target.canonicalUrl);
    }
  }, [target, deepLink]);
  const owner = `${epoch}:${user?.userId || ""}:${route.scope}`;
  const [catalogRequested, setCatalogRequested] = useState(false);
  const [catalog, setCatalog] = useState<Catalog>(emptyCatalog);
  const [detail, setDetail] = useState<Detail>(emptyDetail);
  const { run: listRun, cancel: listCancel } = useLatestRequest();
  const { run: detailRun, cancel: detailCancel } = useLatestRequest();
  useEffect(
    () =>
      setRoute(
        workflow === "repositories" ? repositoryRoute() : { ready: true, scope: "", selected: "" },
      ),
    [workflow],
  );

  const loadPage = useCallback(
    (cursor = "") => {
      if (!user || !route.ready || route.scope) return;
      setCatalog((previous) => ({
        ...emptyCatalog,
        owner,
        busy: true,
        status: "正在讀取空間……",
        items: cursor && previous.owner === owner ? previous.items : [],
      }));
      void listRun(
        (signal) =>
          request(
            (client, s) =>
              client.GET("/api/v1/repositories", {
                signal: s,
                params: { query: { cursor } },
              }),
            { signal },
          ),
        (page) =>
          setCatalog((previous) => {
            const values = [
              ...(cursor && previous.owner === owner ? previous.items : []),
              ...page.items,
            ];
            const items = [...new Map(values.map((item) => [item.id, item])).values()];
            return {
              owner,
              items,
              cursor: page.nextCursor,
              busy: false,
              failed: false,
              status: items.length
                ? ""
                : page.nextCursor
                  ? "本頁沒有可開啟的空間，可繼續載入。"
                  : "目前沒有可開啟的空間。",
            };
          }),
        (error) =>
          setCatalog({ ...emptyCatalog, owner, failed: true, status: errorMessage(error) }),
      );
    },
    [user, owner, request, route, listRun],
  );

  const loadDetail = useCallback(() => {
    if (!user || !route.ready || !route.selected) return;
    setDetail({
      ...emptyDetail,
      owner,
      id: route.selected,
      busy: true,
      status: "正在核驗空間存取資格……",
    });
    void detailRun(
      (signal) =>
        request(
          (client, s) =>
            client.GET("/api/v1/repositories/{id}", {
              signal: s,
              params: { path: { id: route.selected } },
            }),
          { signal },
        ),
      (item) => {
        if (item.id !== route.selected) {
          setDetail({
            ...emptyDetail,
            owner,
            id: route.selected,
            failed: true,
            status: "無法開啟此空間。",
          });
          return;
        }
        setDetail({ owner, id: route.selected, item, busy: false, status: "", failed: false });
      },
      (error) =>
        setDetail({
          ...emptyDetail,
          owner,
          id: route.selected,
          failed: true,
          status: errorMessage(error),
        }),
    );
  }, [user, owner, request, route, detailRun]);

  useEffect(() => {
    listCancel();
    detailCancel();
    setCatalog(emptyCatalog);
    setDetail(emptyDetail);
    if (user && route.ready) {
      if (route.selected) loadDetail();
      if (!route.scope && (workflow === "repositories" || catalogRequested)) loadPage();
    }
    return () => {
      listCancel();
      detailCancel();
    };
  }, [
    owner,
    user,
    route,
    workflow,
    catalogRequested,
    loadPage,
    loadDetail,
    listCancel,
    detailCancel,
  ]);

  // Guard during render as well as effect cleanup: a previous identity's data
  // must never appear in the first render after logout or re-verification.
  const currentCatalog = user && catalog.owner === owner ? catalog : emptyCatalog;
  const currentDetail = user && detail.owner === owner ? detail : emptyDetail;
  const items = route.scope
    ? currentDetail.item
      ? [currentDetail.item]
      : []
    : currentCatalog.items.filter(
        (item) => !(currentDetail.failed && item.id === currentDetail.id),
      );
  const busy = route.scope ? currentDetail.busy : currentCatalog.busy;
  const status = !user
    ? "請先完成身分驗證。"
    : route.scope
      ? currentDetail.status
      : currentCatalog.status;
  const ensure = () => {
    if (workflow !== "repositories" && !route.scope) setCatalogRequested(true);
  };
  return {
    resourceLocation: target?.source,
    resolvingLocation: !!deepLink && !target,
    locationStatus: !user ? "請先完成身分驗證。" : currentResolution?.error,
    retryLocation: () => setRetryLocation((value) => value + 1),
    items,
    busy,
    status,
    catalogFailed: !route.scope && currentCatalog.failed,
    scope: route.scope,
    selectedID: route.selected,
    cursor: route.scope ? "" : currentCatalog.cursor,
    selected: currentDetail.item,
    detailBusy: currentDetail.busy,
    detailStatus: !user ? "請先完成身分驗證。" : currentDetail.status,
    canLoad: !!user && route.ready,
    ensure,
    loadMore: () => loadPage(currentCatalog.cursor),
    retryCatalog: () => loadPage(),
    reloadDetail: loadDetail,
    acceptDetail: (item: Repository) =>
      setDetail({ owner, id: item.id, item, busy: false, status: "", failed: false }),
    href: (id: string) =>
      "/miniapp/repositories?" + new URLSearchParams({ [route.scope ? "id" : "selected"]: id }),
  };
}

type RepositoryState = ReturnType<typeof useRepositoryState>;
const Context = createContext<RepositoryState | null>(null);
export function RepositoryProvider({
  workflow,
  children,
}: {
  workflow: string;
  children: React.ReactNode;
}) {
  const state = useRepositoryState(workflow);
  return <Context.Provider value={state}>{children}</Context.Provider>;
}
export function useRepositories() {
  const value = useContext(Context);
  if (!value) throw new Error("RepositoryProvider is required");
  return value;
}
