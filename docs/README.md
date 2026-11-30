# Documentation

本目錄是專案目前有效的工程文件入口。文件依「規範、架構、設計、決策、工作流程、維運與參考資料」分類。

## 建議閱讀順序

1. [架構總覽](architecture/overview.md)
2. [架構邊界與依賴方向](architecture/boundaries.md)
3. [開發流程](workflows/development.md)
4. 依變更範圍閱讀對應規範、設計與維運文件

## 規範

- [產品與工程治理](standards/governance.md)
- [規範文件維護](standards/documentation.md#規範維護與驗證)
- [工程執行規範](standards/engineering.md)
- [文件規範](standards/documentation.md)
- [架構規範](standards/architecture.md)
- [後端規範](standards/backend.md)
- [前端規範](standards/frontend.md)
- [API 規範](standards/api.md)
- [安全規範](standards/security.md)
- [測試規範](standards/testing.md)
- [LINE 互動標準](standards/line_interactions.md)

## 架構

- [架構總覽](architecture/overview.md)
- [架構邊界與依賴方向](architecture/boundaries.md)
- [MINI App 前端架構](architecture/frontend.md)
- [身分與信任邊界](architecture/identity.md)
- [持久化與交易](architecture/persistence.md)
- [操作執行與交付](architecture/execution.md)
- [整合架構](architecture/integration.md)
- [LINE 技術整合架構](architecture/line.md)
- [部署架構](architecture/deployment.md)

## 設計

- [業務能力、Actor 與七要素用例索引](design/business_capability_model.md)
- [業務領域規則](design/domain_rules.md)
- [LINE 使用者旅程](design/line_interaction_model.md)
- [Explore 資源探索與提案範圍](design/explore.md)
- [打卡預檢、出勤月報與補正](design/attendance_punches.md)
- [物件範本版本與套用](design/object_templates.md)
- [授權設計](design/authorization.md)
- [資源模型](design/resource_model.md)
- [狀態轉換模型](design/state_transition.md)
- [事件模型](design/event_model.md)
- [資料模型](design/data_model.md)

## 架構決策

- [決策索引](decisions/README.md)
- [0001：決策範例](decisions/0001_example.md)

## 工作流程

- [開發流程](workflows/development.md)
- [gcloud CLI 共通流程](workflows/gcloud.md)
- [Cloud Build 操作流程](workflows/cloud_build.md)
- [Cloud Run 執行環境流程](workflows/cloud_run.md)
- [Google Skills 按需安裝](workflows/google_skills.md)
- [重構流程](workflows/refactoring.md)
- [shadcn MCP 元件實作](workflows/shadcn_mcp.md)
- [Next.js MCP 診斷](workflows/nextjs_mcp.md)
- [驗證流程](workflows/verification.md)
- [發布流程](workflows/release.md)

## 維運

- [設定管理](operations/configuration.md)
- [可觀測性](operations/observability.md)
- [疑難排解](operations/troubleshooting.md)

## 參考資料

- [DDD 與 Hexagonal Architecture](references/ddd_hexagonal/README.md)
- [LINE Bot 聊天指令](references/line_commands.md)
- [外部系統](references/external_systems.md)
- [參考文件遷移對照](references/migration.md)

## 文件狀態

- `docs/`：目前有效、應持續維護的文件
- 原始碼與設定：實際行為的最終依據；文件與實作不一致時應同步修正文件
