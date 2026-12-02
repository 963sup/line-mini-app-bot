import React from "react";
import { useSession } from "@/identity/Session";
import { ReadFeedback } from "@/shared/ReadFeedback";
import { useObjectEditor } from "../object/useObjectEditor";
import { DocumentRecognitionCandidates } from "./DocumentRecognitionCandidates";

export function DocumentRecognition({ repositoryId }: { repositoryId: string }) {
  const { epoch, user } = useSession();
  return (
    <RecognitionContent
      key={`${repositoryId}:${epoch}:${user?.userId || ""}`}
      repositoryId={repositoryId}
    />
  );
}
function RecognitionContent({ repositoryId }: { repositoryId: string }) {
  const {
    user,
    mode,
    busy,
    uncertain,
    needsRefresh,
    createdCandidates,
    openCreateForm,
    branch,
    editor,
    loaded,
    listStatus,
    discardDialog,
  } = useObjectEditor({ repositoryId, canWriteContent: true });
  return (
    <>
      <DocumentRecognitionCandidates
        repositoryId={repositoryId}
        disabled={!user || !!mode || busy || uncertain || needsRefresh}
        created={createdCandidates}
        choose={(selection, trigger) => openCreateForm(trigger, selection)}
      />
      {!branch && mode === "create" && editor}
      <ReadFeedback busy={false} plain={loaded} message={listStatus} label="" />
      {discardDialog}
    </>
  );
}
