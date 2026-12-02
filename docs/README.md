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

- [業務能力、Actor 與七要素用例索引](design/model/business_capability_model.md)
- [LINE 使用者旅程與聊天指令](design/model/line_interaction_model.md)
- [資源模型](design/model/resource_model.md)
- [第二階段開發清單與驗收條件](design/model/delivery_plan.md)
- [資料模型](design/data_model.md)

### 領域設計

- [出勤](design/attendance.md)
- [授權](design/authorization.md)
- [討論](design/discussion.md)
- [企業](design/enterprise.md)
- [資源探索](design/explore.md)
- [身分與帳號](design/identity.md)
- [問題](design/issue.md)
- [工作日誌](design/journal.md)
- [標籤](design/label.md)
- [成員資格](design/membership.md)
- [里程碑](design/milestone.md)
- [工程物件](design/object.md)
- [組織](design/organization.md)
- [專案](design/project.md)
- [儲存庫](design/repository.md)
- [搜尋](design/search.md)
- [群聊摘要](design/summary.md)
- [團隊](design/team.md)
- [主題](design/topic.md)
- [天氣預報](design/weather.md)
- [Wiki](design/wiki.md)

### 領域提案

- [活動動態](design/activity_feed.md)
- [稽核紀錄](design/audit_log.md)
- [變更](design/change.md)
- [協作](design/collaboration.md)
- [整合](design/integration.md)
- [通知](design/notification.md)
- [規則集](design/ruleset.md)
- [社交](design/social.md)
- [業務流程](design/workflow.md)

### 共用模組設計

- [業務共用模組](design/business_shared.md)

## 架構決策

- [已採用的架構決策與新增決策範本](decisions/README.md)

## 工作流程

- [開發流程](workflows/development.md)
- [gcloud CLI 共通流程](workflows/gcloud.md)
- [Cloud Build 操作流程](workflows/cloud_build.md)
- [Google Skills 按需安裝](workflows/google_skills.md)
- [重構流程](workflows/refactoring.md)
- [shadcn MCP 元件實作](workflows/shadcn_mcp.md)
- [Next.js MCP 診斷](workflows/nextjs_mcp.md)
- [授權驗收清冊](workflows/authorization_acceptance.md)
- [驗證流程](workflows/verification.md)
- [全庫語意整合基線](workflows/verification.md#全庫語意整合基線)
- [發布流程](workflows/release.md)

## 維運

- [設定管理](operations/configuration.md)
- [Cloud Run 執行環境流程](operations/cloud_run.md)
- [可觀測性](operations/observability.md)
- [疑難排解](operations/troubleshooting.md)

## 參考資料

- [DDD 與 Hexagonal Architecture](references/ddd_hexagonal/README.md)
- [GitHub 資源與授權對照](references/github_resources.md)
- [外部系統](references/external_systems.md)

分類與權威來源見[文件規範](standards/documentation.md#權威來源)。
