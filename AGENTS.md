# Repository agent guidance

- 固定在 `/workspace/line-mini-app-bot` 的 `main` 工作。開始時核對儲存庫、分支與工作樹，再讀目標路徑適用的 Agent 指引。
- 共通決策依[工程規範](docs/standards/engineering.md)，領域約束依[專題規範](docs/README.md#規範)。局部指引只補充其路徑的執行要求。
- 接手既有工作先依[交接與恢復](docs/workflows/development.md#交接範本)讀取原 Issue。按任務選讀[開發流程](docs/workflows/development.md)、[重構流程](docs/workflows/refactoring.md)與[驗證流程](docs/workflows/verification.md)。文件變更依[文件規範](docs/standards/documentation.md)。
- 每次任務須依[產品與工程治理](docs/standards/governance.md)行使常態授權、維護受影響的 GitHub 資源並核對交付證據。外部交付依[發布流程](docs/workflows/release.md)，工具選用依[任務工具](docs/workflows/development.md#任務工具)。
- 本地 Go 指令使用 `scripts/tooling/go.sh`，共用固定快取；不要為每次任務建立新的 `/tmp` Go 快取。
