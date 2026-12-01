# 儲存庫工作指引

- 在 `/workspace/line-mini-app-bot` 的 `main` 工作。先核對 Git 根目錄、分支與工作樹，並讀取目標路徑上的巢狀 `AGENTS.md`。
- 從相關原始碼、契約與測試開始。依[工程規範](docs/standards/engineering.md)與[專題規範](docs/README.md#規範)實作，按需選用[開發工具](docs/workflows/development.md#任務工具)，依[驗證流程](docs/workflows/verification.md#選擇檢查)驗收。
- 本庫 Go、Node 套件工具及 gcloud 分別透過 `scripts/tooling/go.sh`、`scripts/tooling/node.sh` 和 `scripts/tooling/gcloud.sh` 執行。一次性專案使用 `scripts/tooling/in_tmpdir.sh`。
- 從功能查程式碼時使用[後端領域索引](docs/architecture/boundaries.md#業務目錄索引)與[前端入口](docs/architecture/frontend.md)。API 操作的契約、handler 與消費端見 [capabilities.json](api/contract/capabilities.json)。
- 接手既有任務時查[交接範本](docs/workflows/development.md#交接範本)及原 Issue。文件維護查[文件指引](docs/AGENTS.md)。
- GitHub 寫入及正式操作依[治理規範](docs/standards/governance.md)。推送與部署依[發布流程](docs/workflows/release.md#在-main-開發與推送)。
