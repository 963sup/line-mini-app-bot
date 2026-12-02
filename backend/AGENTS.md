# Backend guide

- Use the [domain index](../docs/architecture/boundaries.md#%E6%A5%AD%E5%8B%99%E7%9B%AE%E9%8C%84%E7%B4%A2%E5%BC%95) to identify who owns each business decision and its data. For cross-domain operations, check the transaction contracts and bootstrap wiring on the same page.
- Place implementations according to the [package responsibilities](../docs/standards/backend.md#套件責任) and [architecture standards](../docs/standards/architecture.md). Identity owns the session lifecycle. Attendance owns the attendance rich menu. For LINE entry points and wiring, consult the [LINE integration guide](../docs/architecture/line.md) and [interaction standards](../docs/standards/line_interactions.md).
- Select [backend architecture tests](../docs/workflows/verification.md#%E5%BE%8C%E7%AB%AF%E6%9E%B6%E6%A7%8B%E6%B8%AC%E8%A9%A6) and [Firestore emulator tests](../docs/workflows/verification.md#firestore-emulator-%E6%95%B4%E5%90%88%E6%B8%AC%E8%A9%A6) according to the scope of the change.
