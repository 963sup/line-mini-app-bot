# Backend guide

- Use the [domain index](../docs/architecture/boundaries.md#業務目錄索引) to identify who owns each business decision and its data. For cross-domain operations, check the transaction contracts and bootstrap wiring on the same page.
- Place feature-specific HTTP, LINE, CLI, model, and database implementations in the owning domain's `internal/business/<domain>/adapter` directory. Identity owns the session lifecycle. Attendance owns the attendance rich menu. Look in transport for shared protocol parsing and in bootstrap for process startup, shutdown, and wiring.
- Follow the [backend standards](../docs/standards/backend.md) and [architecture standards](../docs/standards/architecture.md). For LINE entry points and wiring, consult the [package responsibilities](../docs/architecture/line.md) and [interaction standards](../docs/standards/line_interactions.md).
- Select [backend architecture tests](../docs/workflows/verification.md#後端架構測試) and [Firestore emulator tests](../docs/workflows/verification.md#firestore-emulator-整合測試) according to the scope of the change.
