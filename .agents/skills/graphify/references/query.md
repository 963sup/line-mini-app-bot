# Query, path, and explain

Use an existing graph whose source and scope match the question. Check [the repository freshness guidance](../../../../docs/workflows/development.md#%E9%87%8D%E7%94%A8%E6%9F%A5%E6%A0%B8%E7%B5%90%E6%9E%9C) before relying on an edge. Missing graph data leaves a source question open.

- **Query:** start with the known identifier or source label. Use the local `query_graph` MCP tool or `graphify query` with the requested budget. If wording or language differs, inspect nearby labels and retry with matching terms.
- **Path:** locate both endpoints, then use `shortest_path` or `graphify path`. Check edge direction, relation, confidence and source location before interpreting a path as a call chain.
- **Explain:** use `get_node` and `get_neighbors` or `graphify explain`. Verify consequential claims in the current source. For hub questions, check for alternate implementations as well as incoming edges.
- If the graph interface is unavailable, inspect the local graph JSON or follow the relevant imports, configuration and consumers in source. Report which evidence supports the conclusion.

Ordinary queries end with the answer. Persist a result only when the task calls for a reusable record. Store the verified finding, source version and applicable scope; omit private conversation content. Recheck prior findings against the current source before using them to choose or exclude an action.
