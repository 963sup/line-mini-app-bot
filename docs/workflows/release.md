# 發布流程

提交、推送、CI 與正式部署是四個獨立階段，每一階段都需要對應授權與證據。

## 在 main 開發與推送

1. 固定在 `/workspace/line-mini-app-bot` 的 `main` 開發，共用同一個工作目錄。任務直接在 `main` 完成，不開任務分支、額外 worktree 或 PR。
2. 開始前以 GitHub MCP 查遠端 main，再用 Git CLI 抓取並比對 `origin/main`。有遠端更新時，先整合到本地 `main`；工作區有未提交變更時，先核對歸屬並保留內容。
3. 依[驗證流程](verification.md#選擇檢查)執行推送前檢查。純文件變更執行 `pnpm docs:check`。審閱暫存差異，僅提交本次授權的內容。本地工作樹、暫存、diff、squash 與 rebase 使用 Git CLI；同一項完整變更以一個 atomic commit 發布，禁止用逐檔 MCP 寫入拆成零碎提交。
4. 再核對遠端 `main`，取得授權後以一般快進推送。遠端已前進時，整合並重驗後再推。若 GitHub 拒絕直接推送，回報實際規則與錯誤，交由有權限者調整衝突的設定。
5. 以 GitHub MCP 核對 `main` 的提交與內容，再依[驗證流程](verification.md#用-github-檢查-main-的-ci)追蹤該提交的 push CI。回報 SHA、CI 結果及連結。正式部署另依部署授權處理。

## 候選部署

1. 取得目標 project、region、service 與目前 traffic。
2. 建立不可變映像與候選 revision。
3. 核對 runtime env、Secret references、service account 與資料相容。
4. 在不影響正式流量的條件下做健康、API 與核心流程 smoke。
5. 確認回退 revision。

## 切換與觀察

經發布授權後切換流量，觀察錯誤率、延遲、授權拒絕、工作佇列與 LINE 核心流程。達停止條件時立即回復既有流量配置。部署後才做的資料清理必須等回退窗口結束並另有授權。

## 產品工作管理

1. Codex 開始任務先搜尋現有 Issue。需獨立排程、跨任務追蹤或驗收的需求、功能、缺陷、架構改善、技術債與維運工作各以 Issue 管理。寫明問題、目標、優先級、可觀察的驗收條件與相關證據。小型附帶工作沿用母 Issue。
2. 首版使用 [v0.1.0 Milestone](https://github.com/963sup/line-mini-app-bot/milestone/1)。之後僅在有明確版本目標時建立 Milestone，在描述寫目標、界線與完成條件；所屬 Issues 即工作範圍。變更範圍時註明移出原因。
3. 全產品重用一個連結此儲存庫的 Project，以 Issue 本身作為 Project Item。Status 沿用 Todo、In Progress、Done，Priority 用單選欄位；尚無看板時暫記 Issue。以 Milestone 表示 Target Version，Type 使用現有分類標籤，Domain 只在需跨領域篩選時新增領域標籤。避免另建同義欄位。
4. 開始實作時更新 Status。提交訊息引用 Issue；程式合併後仍待實機或部署驗收時保持開放。附上驗收環境、結果與證據後才關閉並移至 Done。發布驗收 Issue 管理跨工作項目的證據。
5. Codex 在功能、使用方式、架構或維運入口變動時更新既有 [Wiki](https://github.com/963sup/line-mini-app-bot/wiki) 導覽，連回儲存庫權威文件及 GitHub Releases。未影響讀者的內部修改無須另寫 Wiki 紀錄。

### 初始化與維護 Views

先列出 owner 的 Projects 與儲存庫已連結的 Projects，查重後重用或建立 LINE MINI App Bot，連結儲存庫並加入版本 Issues。建立下列常用檢視，版本切換時同步更新 Milestone 篩選。

- Development Board 用 Board 按 Status 分欄、Priority 排序，顯示 Milestone 及 Labels。Todo 與 Done 欄分別提供 Backlog、Completed。
- Current Milestone 用 Table 篩選目前 Milestone，按 Status 分組、Priority 排序。以標籤篩選 Bugs、架構與技術債；經常獨立使用時才儲存為 View。
- Release Readiness 使用當期版本檢視中的發布驗收 Issue 與阻擋項目。跨版本需要時序規劃且已有排程日期時，再開 Roadmap，以日期呈現、按 Milestone 分組。

### 建立產品 Release

1. 比對上一個產品 Tag 與候選 main 完整 SHA，按[產品版本與驗收](../standards/engineering.md#產品版本與驗收)判定版本。首版以現有歷史建立基線。檢查 Milestone 內 Issue 的驗收證據與未結阻擋項；未通過時維持候選狀態。
2. 在發布驗收 Issue 記錄 SHA、該提交 CI run、Cloud Build 連結、部署環境、Container Image Digest、Cloud Run service／region／revision 與流量，以及 LINE 同步與實際操作結果。核對建置來源 SHA、產出 digest 與 revision 實際使用映像一致。無部署的版本標明原因與現行部署版本。
3. 記錄使用者可見變更、相容性、遷移、已知限制、可恢復的 revision 或前版 digest、資料相容條件與回退後的驗證方法。依證據決定是否放行。未完成驗收不得標記正式穩定。
4. 獲發布授權後以 `git tag -a "$version" "$sha" -m "$version"` 建立 Tag，僅推送該 ref；查遠端 peeled SHA 等於候選 SHA。以 `gh release create "$version" --verify-tag --notes-file "$notes"` 引用既有 Tag。Release Notes 放入上述證據與 Milestone 連結。若建立 Release 失敗，重試前核對既有 Tag 與 Release，保留原 Tag。
5. 讀回 Release、Tag 與部署資訊，關閉完成的 Milestone。回退依正式流量授權，記錄實際 revision、時間與復驗結果；需修改程式時發布新版本。
