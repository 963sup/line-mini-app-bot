import { useState } from "react";
import { Shell } from "@/shell/Shell";
import { PagePanel } from "@/shared/PagePanel";
import { useSession } from "@/identity/Session";
import { DocumentRecognition } from "@/business/document-recognition/DocumentRecognition";
import { RepositoryTarget } from "@/business/repository/RepositoryTarget";
import {
  RepositoryNavigationContext,
  useRepositoryNavigation,
} from "@/business/repository/NavigationGuard";

import { useRepositories } from "@/business/repository/RepositoryContext";

function DocumentRecognitionWorkspace() {
  const [target, setTarget] = useState("");
  const repositories = useRepositories();
  const writable = repositories.items.some(
    (item) => item.id === target && item.canWriteContent === true,
  );
  const guard = useRepositoryNavigation();
  return (
    <RepositoryNavigationContext.Provider value={guard.context}>
      <RepositoryTarget
        value={target}
        disabled={guard.blocked}
        onChange={(id) =>
          guard.navigate(() => {
            setTarget(id);
            guard.settled();
          })
        }
      />
      {writable && <DocumentRecognition repositoryId={target} />}
      {guard.dialog}
    </RepositoryNavigationContext.Provider>
  );
}

function DocumentRecognitionPanel() {
  const { user, epoch } = useSession();
  return (
    <PagePanel heading="文件辨識">
      {user ? (
        <DocumentRecognitionWorkspace key={user.userId + ":" + epoch} />
      ) : (
        <p>請先登入以辨識文件。</p>
      )}
    </PagePanel>
  );
}

export default function DocumentRecognitionPage() {
  return (
    <Shell title="文件辨識" workflow="document-recognition">
      <DocumentRecognitionPanel />
    </Shell>
  );
}
