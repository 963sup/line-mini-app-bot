# 後端工作指引

- 用[業務目錄索引](../docs/architecture/boundaries.md#業務目錄索引)定位決策與資料擁有者；跨域操作查同頁的交易契約與 bootstrap 接線。
- 功能專用的 HTTP、LINE、CLI、模型與資料庫實作跟隨擁有者放在 `internal/business/<領域>/adapter`。Session 生命週期在 Identity，出勤 Rich Menu 在 Attendance；共用協定解析查 transport，程序啟停與接線查 bootstrap。
- 修改後端時查[後端規範](../docs/standards/backend.md)與[架構規範](../docs/standards/architecture.md)。LINE 入口及接線查[套件責任](../docs/architecture/line.md)與[互動規範](../docs/standards/line_interactions.md)。
- 按影響範圍選擇[後端架構測試](../docs/workflows/verification.md#後端架構測試)及 [Firestore emulator 測試](../docs/workflows/verification.md#firestore-emulator-整合測試)。
