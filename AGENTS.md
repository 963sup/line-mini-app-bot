# Repository agent guidance

- 工作入口為 `/workspace/line-mini-app-bot` 的 `main`。先核對儲存庫、分支與工作樹，再讀目標路徑適用的 Agent 指引；提交驗收依[驗證流程](docs/workflows/verification.md)。
- 共通決策依[工程規範](docs/standards/engineering.md)，領域約束依[專題規範](docs/README.md#規範)。局部指引只補充其路徑的執行要求。
- 接手既有工作先依[交接與恢復](docs/workflows/development.md#交接範本)讀取原 Issue。按任務選讀[開發流程](docs/workflows/development.md)、[重構流程](docs/workflows/refactoring.md)與[驗證流程](docs/workflows/verification.md)。系統組成與執行查[架構總覽](docs/architecture/overview.md)，業務操作從[能力與用例索引](docs/design/business_capability_model.md)追到契約。文件變更依[文件規範](docs/standards/documentation.md)。
- 每次任務須依[產品與工程治理](docs/standards/governance.md)行使常態授權、維護受影響的 GitHub 資源並核對交付證據。外部交付依[發布流程](docs/workflows/release.md)，工具選用依[任務工具](docs/workflows/development.md#任務工具)。
- 本地 Go 指令使用 `scripts/tooling/go.sh`，共用固定快取；不要為每次任務建立新的 `/tmp` Go 快取。
- 涉及業務語意、邊界、命名或依賴方向的重構，依序做 Repomix 範圍探索、Graphify 關聯分析、gopls 語意驗證、根因辨識、最小必要重構與測試驗收，再同步文件、更新圖譜並重新分析。以本檔與 `docs/` 為規範來源，圖譜及工具結果須回工作樹查證。細節見[語意與架構收斂](docs/workflows/refactoring.md#語意與架構收斂)。
- 收斂驗收須查核業務語意、架構邊界、契約、實作與測試一致，並記錄通過與未驗證的項目。在檢查範圍內持續套用有可驗證淨效益的最小變更；沒有具體證據支持下一項改動時停止。
- 本專案的 gcloud 指令使用 `scripts/tooling/gcloud.sh`，固定讀寫專案的登入設定。操作方式依[gcloud 流程](docs/workflows/gcloud.md)。
- 本機 npm、npx、pnpm（包含臨時檢查）透過 `scripts/tooling/node.sh` 執行，重用 npm 快取與 workspace 的 pnpm store。需建立一次性專案時，以 `scripts/tooling/in_tmpdir.sh <命令> [參數...]` 執行，讓臨時副本及其 node_modules 隨命令結束清除；從副本呼叫工具時使用原儲存庫的腳本絕對路徑。
