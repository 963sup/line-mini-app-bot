import type { components } from "@repo/api-client";

type Node = components["schemas"]["ObjectTemplateCreation"]["nodes"][number];

export function templateTree(nodes: readonly Node[]) {
  const children = new Map<string, Node[]>();
  for (const node of nodes) {
    const parent = node.parentId || "";
    const siblings = children.get(parent) ?? [];
    siblings.push(node);
    children.set(parent, siblings);
  }

  // Parent links determine depth, while source order orders siblings.
  function rows(folded: readonly string[] = []) {
    const result: { node: Node; depth: number; hasChildren: boolean }[] = [];
    function visit(parent: string, depth: number) {
      for (const node of children.get(parent) ?? []) {
        result.push({ node, depth, hasChildren: children.has(node.id) });
        if (!folded.includes(node.id)) visit(node.id, depth + 1);
      }
    }
    visit("", 0);
    return result;
  }

  function branchIDs(roots: readonly string[]) {
    const found = new Set(roots);
    for (const parent of found) {
      for (const child of children.get(parent) ?? []) found.add(child.id);
    }
    return found;
  }

  return { rows, branchIDs };
}

export function removeDraftBranch(nodes: Node[], id: string) {
  const removed = templateTree(nodes).branchIDs([id]);
  return nodes.filter((node) => !removed.has(node.id));
}
