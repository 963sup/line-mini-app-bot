import { useOrganizationSelection } from "@/business/organization/OrganizationSelection";
import type { ReactNode } from "react";
import { useSession } from "../identity/Session";
import { useEffect } from "react";
import { RepositoryProvider, useRepositories } from "../business/repository/RepositoryContext";
import { AppFrame } from "./AppFrame";
import { repositoryNavigation } from "./repository_navigation";
import type { NavItem } from "./navigation/nav_main";
import { Button } from "../shared/ui/button";
import { Status } from "../shared/Status";
import type { Shortcut } from "./ServiceSidebar";

type ShellProps = {
  title: string;
  workflow: string;
  children: ReactNode;
  shortcut?: Shortcut;
};

export function Shell(props: ShellProps) {
  const { workflow } = props;
  const { navigationRevision } = useOrganizationSelection();
  if (workflow === "projects") return <Content {...props} />;

  return (
    <RepositoryProvider navigationRevision={navigationRevision} workflow={workflow}>
      <RepositoryContent {...props} />
    </RepositoryProvider>
  );
}
function RepositoryContent(props: ShellProps) {
  const spaces = useRepositories();
  const { context } = useOrganizationSelection();
  const repository = props.workflow === "repositories" ? spaces.selected : null;
  const organization =
    repository?.ownerType === "ORGANIZATION"
      ? context?.groups
          ?.flatMap((group) => group.organizations)
          .find((org) => org.organizationId === repository.ownerId)
      : undefined;
  const trail = [];
  if (organization)
    trail.push({
      name: organization.name,
      href: "/miniapp?" + new URLSearchParams({ organization: organization.organizationId }),
    });
  if (repository) trail.push({ name: props.title, href: "/miniapp/repositories" });
  if (repository && spaces.resourceLocation)
    trail.push({
      name: repository.name,
      href: "/miniapp/repositories?" + new URLSearchParams({ id: repository.id }),
    });
  const title = spaces.resourceLocation
    ? spaces.resourceLocation.kind === "issues"
      ? "問題"
      : "討論"
    : repository?.name || props.title;
  return (
    <Content
      {...props}
      title={title}
      trail={trail}
      repositoryItem={repositoryNavigation(spaces, props.workflow)}
    />
  );
}
function Content({
  title,
  workflow,
  children,
  repositoryItem,
  trail,
  shortcut,
}: ShellProps & {
  repositoryItem?: NavItem;
  trail?: { name: string; href: string }[];
}) {
  const session = useSession();
  const { epoch, ready } = session;
  const { navigationRevision } = useOrganizationSelection();
  useEffect(() => {
    if (!ready || workflow !== "home") return;
    const params = new URLSearchParams(location.search);
    let leave = params.has("leave"),
      correction = params.get("correction"),
      attendance = params.has("attendance"),
      journal = params.has("journal"),
      journalCompose = params.get("journalCompose") === "1",
      journalRepository = params.get("journalRepository") || "",
      repositories = params.has("repositories"),
      repository = params.get("repository") || "";
    try {
      const nested = params.get("liff.state");
      if (nested) {
        const query = new URL(nested, location.origin).searchParams;
        for (const key of ["enterprise", "organization"]) {
          const id = query.get(key);
          if (id) {
            location.replace("/miniapp?" + new URLSearchParams({ [key]: id }));
            return;
          }
        }
        repositories ||= query.has("repositories");
        repository ||= query.get("repository") || "";
        journal ||= query.has("journal");
        journalCompose ||= query.get("journalCompose") === "1";
        journalRepository ||= query.get("journalRepository") || "";
        leave ||= query.has("leave");
        correction ||= query.get("correction");
        attendance ||= query.has("attendance");
      }
    } catch {}
    if (repositories)
      location.replace(
        "/miniapp/repositories" + (repository ? "?" + new URLSearchParams({ id: repository }) : ""),
      );
    else if (journal) {
      const target = new URLSearchParams();
      if (journalCompose) target.set("compose", "1");
      if (journalCompose && /^[a-f0-9]{32}$/.test(journalRepository))
        target.set("repositoryId", journalRepository);
      location.replace("/miniapp/feed" + (target.size ? "?" + target : ""));
    } else if (correction)
      location.replace("/miniapp/missing-punch?" + new URLSearchParams({ group: correction }));
    else if (attendance) location.replace("/miniapp/attendance");
    else if (leave) {
      location.replace("/miniapp/leave?" + params);
    } else if (params.has("launch") || params.has("liff.state"))
      location.replace("/miniapp/punch" + location.search);
  }, [workflow, ready]);
  const canLogin = session.ready && !session.user && !session.inClient && !session.busy;
  const verifyLabel = session.ready || session.busy ? "重新驗證身分" : "重試初始化";
  return (
    <AppFrame
      title={title}
      workflow={workflow}
      shortcut={shortcut}
      wide={workflow === "repositories" || workflow === "projects"}
      trail={trail}
      repositoryItem={repositoryItem}
      account={{
        name: session.user?.displayName || "LINE 身分",
        detail: session.user?.userId,
        avatar: session.pictureUrl,
        status: session.status,
        actions: [
          ...(canLogin
            ? [
                {
                  id: "login",
                  label: "使用 LINE 登入",
                  onSelect: session.login,
                },
              ]
            : []),
          {
            id: "verify",
            label: verifyLabel,
            onSelect: session.verify,
            disabled: session.busy,
          },
          ...(session.canLogout
            ? [
                {
                  id: "logout",
                  label: "登出",
                  onSelect: session.logout,
                  disabled: session.busy,
                },
              ]
            : []),
        ],
      }}
    >
      <div className="flex min-w-0 flex-col gap-4" key={epoch + ":" + navigationRevision}>
        {!session.user && (
          <Status aria-label="LINE 身分狀態" aria-busy={session.busy}>
            <p>{session.status}</p>
            {!session.busy && (
              <div className="mt-2 flex flex-wrap gap-2">
                {canLogin && (
                  <Button type="button" onClick={session.login}>
                    使用 LINE 登入
                  </Button>
                )}
                <Button
                  type="button"
                  variant={canLogin ? "outline" : "default"}
                  onClick={session.verify}
                >
                  {verifyLabel}
                </Button>
              </div>
            )}
          </Status>
        )}
        {children}
      </div>
    </AppFrame>
  );
}
