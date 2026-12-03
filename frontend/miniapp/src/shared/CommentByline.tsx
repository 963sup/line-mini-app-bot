import type { components } from "@repo/api-client";
import { useDisplayTime } from "@/identity/DisplayPreferences";

export function publicAuthorName(author: components["schemas"]["PublicAttribution"]) {
  return `${author.displayName} (@${author.handle})`;
}

export function CommentByline({
  author,
  createdAt,
}: {
  author?: components["schemas"]["PublicAttribution"];
  createdAt: string;
}) {
  const displayTime = useDisplayTime();
  return (
    <>
      {author && `${publicAuthorName(author)} · `}
      {displayTime(createdAt)}
    </>
  );
}
