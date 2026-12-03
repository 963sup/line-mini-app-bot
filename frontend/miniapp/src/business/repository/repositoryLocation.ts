type LocationKind = "issues" | "discussions";
export type RepositoryPath = {
  ownerType: "user" | "organization";
  ownerKey: string;
  slug: string;
  source?: { kind: LocationKind; number: string };
};
export function repositoryLocation(path: string): RepositoryPath | undefined {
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
