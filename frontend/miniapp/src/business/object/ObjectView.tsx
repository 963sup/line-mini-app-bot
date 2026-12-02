import React, { useEffect } from "react";
import { Plus } from "lucide-react";
import { useSession } from "@/identity/Session";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { PagePanel } from "@/shared/PagePanel";
import { Button } from "@/shared/ui/button";
import { ObjectRows } from "./Children";
import { useObjectEditor } from "./useObjectEditor";

type Props = { canWriteContent: boolean; repositoryId: string; initialObjectId?: string };
export function ObjectView(props: Props) {
  const { epoch, user } = useSession();
  return <Content key={`${props.repositoryId}:${epoch}:${user?.userId || ""}`} {...props} />;
}

function Content({ repositoryId, initialObjectId, canWriteContent }: Props) {
  const {
    user,
    mode,
    busy,
    uncertain,
    branch,
    editor,
    loaded,
    listStatus,
    discardDialog,
    openCreateForm,
    listBusy,
    load,
    cancelRead,
    items,
    selected,
    activeId,
    changes,
    locked,
    open,
    cursor,
  } = useObjectEditor({ repositoryId, initialObjectId, canWriteContent });
  useEffect(() => {
    load();
    return cancelRead;
  }, [load, cancelRead]);
  return (
    <>
      <div className="flex w-full min-w-0 flex-col gap-4">
        <ReadFeedback
          busy={listBusy}
          plain={loaded}
          message={listStatus}
          label="正在讀取物件……"
          onRetry={
            user && listStatus && !loaded && !busy && !uncertain && !mode
              ? () => load(cursor)
              : undefined
          }
        />
        {!branch && mode === "detail" && !items.some((item) => item.id === activeId) && (
          <PagePanel heading="物件詳情">{editor}</PagePanel>
        )}
        <ObjectRows
          items={items.filter((item) => !item.parentId)}
          branch=""
          tree={{
            canWriteContent,
            repositoryId,
            activeId,
            branch,
            editor,
            changes,
            editingBranch: !!branch && !!mode,
            locked,
            open,
            addChild: (trigger, parentId, location, expand) =>
              openCreateForm(trigger, undefined, parentId, location, expand),
          }}
        />
        {loaded && cursor && (
          <Button
            variant="outline"
            disabled={busy || listBusy || !!mode}
            onClick={() => load(cursor)}
          >
            載入更多物件
          </Button>
        )}
        {!branch && mode === "create" && editor}
        {canWriteContent && (
          <Button
            type="button"
            variant="ghost"
            size="icon"
            className="self-start"
            title="新增物件"
            aria-label="新增物件"
            disabled={!user || locked || mode === "create"}
            onClick={(event) => openCreateForm(event.currentTarget)}
          >
            <Plus aria-hidden="true" />
          </Button>
        )}
      </div>
      {discardDialog}
    </>
  );
}
