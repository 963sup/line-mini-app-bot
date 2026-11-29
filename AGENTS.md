# Repository agent guidance

- 固定在 `/workspace/line-mini-app-bot` 的 `main` 工作。開始時核對儲存庫、分支與工作樹，再讀目標路徑適用的 Agent 指引。
- 共通決策依[工程規範](docs/standards/engineering.md)，領域約束依[專題規範](docs/README.md#規範)。局部指引只補充其路徑的執行要求。
- 按任務選讀[開發流程](docs/workflows/development.md)、[重構流程](docs/workflows/refactoring.md)與[驗證流程](docs/workflows/verification.md)。文件變更依[文件規範](docs/standards/documentation.md)。
- 外部操作與推送依[發布流程](docs/workflows/release.md)。使用 GitHub MCP 核對已發布提交；正式部署另依授權與環境驗收。
- 確有跨檔案或跨模組查證需要時，使用現有的符號工具、Graphify 或 Repomix，依[開發流程](docs/workflows/development.md)核對快照來源及範圍。
