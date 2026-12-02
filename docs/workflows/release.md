# 發布流程

## 日常 main 發布

正式晉升以 Published 為目標；候選、正式流量與產品 Release 分別驗收。Google Cloud 操作依 [gcloud](gcloud.md)、[Cloud Build](cloud_build.md) 與 [Cloud Run](../operations/cloud_run.md) 三份流程；本頁只定義端到端決策、順序、停止條件與產品驗收。判斷是否已上線應看同一 SHA 的 Cloud Build 結果、映像 digest、revision 與實際流量；Repository checks 只表示工程檢查結果。

各階段的決策權與授權邊界依[產品與工程治理](../standards/governance.md#授權與決策)。

## 在 main 開發與推送

1. 固定在儲存庫根目錄的 `main` 開發，共用同一個工作目錄。任務直接在 `main` 完成，不開任務分支、額外 worktree 或 PR。
2. 開始前以 GitHub MCP 查遠端 main，再用 Git CLI 抓取並比對 `origin/main`。有遠端更新時，先整合到本地 `main`；工作區有未提交變更時，先核對歸屬並保留內容。
3. 依[驗證流程](verification.md#選擇檢查)執行推送前檢查。純文件變更執行 `pnpm docs:check`。審閱暫存差異，僅提交本次授權的內容。本地工作樹、暫存、diff、squash 與 rebase 使用 Git CLI；同一項完整變更以一個 atomic commit 發布，禁止用逐檔 MCP 寫入拆成零碎提交。
4. 再核對遠端 `main`。涉及正式部署，或無法確認本次推送是否會觸發部署時，再用專案的 gcloud wrapper 查 Cloud Build trigger 的啟用狀態、分支與檔案條件，依[治理規範](../standards/governance.md#授權與決策)核對本次授權與實際副作用。尚待部署授權時，可完成本地驗證、審閱與提交準備；授權齊備後以一般快進推送。遠端已前進時，整合並重驗後再推。若 GitHub 拒絕直接推送，回報實際規則與錯誤，交由有權限者調整衝突的設定。
5. 以 GitHub MCP 核對 `main` 的提交與內容，再依[驗證流程](verification.md#用-github-檢查-main-的-ci)追蹤該提交的 push CI。回報 SHA、CI 結果及連結。若推送同時觸發正式部署，依當次交付範圍核對同一 SHA 的 Cloud Build、映像 digest、Cloud Run revision 與流量。若只要求推送，回報推送結果與已觀察到的狀態。

符合檔案條件且已啟用的 main trigger 可啟動候選建置。Cloud Build 等待同一 SHA 的 CI 成功後建置與驗收候選。正式切流使用獨立核准的晉升入口。LINE 導航有變更時，另依[導航同步流程](../operations/troubleshooting.md#rich-menu-發布與重試)執行。

## 候選部署

以下步驟的讀回命令與證據格式依 [Cloud Run 流程](../operations/cloud_run.md)。

1. 取得目標 project、region、service 與目前 traffic。
2. 建立不可變映像與候選 revision。
3. 核對 runtime env、Secret references、service account 與資料相容。
4. 在不影響正式流量的條件下做健康、API 與核心流程 smoke。
5. 確認回退 revision。核對 candidate 的已註冊入口、正式 tags 與原流量。
6. 晉升前讀回可信排程、目標、rollback revision 及隔離交付證據。依[執行角色與排程](../operations/cloud_run.md#執行角色與排程)用相同 digest 驗證 serving，再切換。

## 切換與觀察

依[只晉升既有候選](cloud_build.md#只晉升既有候選)持鎖切流、讀回，再啟用排程並核對應用回應。觀察錯誤率、延遲、授權拒絕、工作佇列與 LINE 核心流程。達停止條件時立即回復既有流量配置。部署後才做的資料清理必須等回退窗口結束並另有授權。

持鎖建置中斷時，依[發布鎖中斷恢復](../operations/cloud_run.md#發布鎖中斷恢復)核對流量及鎖的實際狀態。

## 產品工作管理

先搜尋相關 Issue，確認範圍、所屬 Milestone 與 Project Item。首版使用 [v0.1.0 Milestone](https://github.com/963sup/line-mini-app-bot/milestone/1)。任務包含產品追蹤時，依[產品工作與知識](../standards/governance.md#產品工作與知識)更新對應 Item；關單後移至 Done。使用者入口變更時核對 [Wiki](https://github.com/963sup/line-mini-app-bot/wiki) 導覽。

### 初始化與維護 Views

先列出 owner 的 Projects 與儲存庫已連結的 Projects，查重後重用或建立 LINE MINI App Bot，連結儲存庫並加入版本 Issues。查詢受阻時依[授權與決策](../standards/governance.md#授權與決策)處理。由 owner 授予指定 Project 的最小存取權；個人 Projects 可用官方 GraphQL `createProjectV2View`、`updateProjectV2View` 與 Field／Item mutations；先以 introspection 核對支援的 layout、configuration，再依目標 Project 讀回結果。CLI OAuth 的 `read:project` 支援盤點，`project` 才可管理；依憑證類型及 owner 的實際存取權選最小範圍，限定指定產品，憑證留在授權環境。在看板可用時按需要建立下列檢視，版本切換時同步更新 Milestone 篩選。

- Development Board 用 Board 按 Status 分欄、Priority 排序，顯示 Milestone 及 Labels。Todo 與 Done 欄分別提供 Backlog、Completed。
- Current Milestone 用 Table 篩選目前 Milestone，按 Status 分組、Priority 排序。以標籤篩選 Bugs、架構與技術債；經常獨立使用時才儲存為 View。
- Release Readiness 使用當期版本檢視中的發布驗收 Issue 與阻擋項目。跨版本需要時序規劃且已有排程日期時，再開 Roadmap，以日期呈現、按 Milestone 分組。

### 建立產品 Release

1. 比對上一個產品 Tag 與候選 main 完整 SHA，按[產品版本與驗收](../standards/governance.md#產品版本與驗收)判定版本。以 `pnpm api:compat --audience <public|worker> --base <基準>` 核對下列各支援基準。公開操作跨階段變更時，逐一審核各支援基準到候選版本的完整差異；核准清單精確匹配兩端，分段核准不會自動串接。首版無已發布 Tag 時，在驗收 Issue 記錄選定的完整基準 SHA 與理由。CI 對公開 API 核對最近可達的產品版本 Tag 與 SUPPORTED_CONTRACT_SHA；未設定 SHA 時以 push 前或 PR 目標補查。worker 以 SUPPORTED_WORKER_CONTRACT_SHA 指向仍能生產或重送舊格式的版本；未設定時沿用公開基準 SHA（缺少時沿用事件基準）。調整基準先核對流量與回退 revision、佇列中的任務及重試窗口。新增必填欄位前，用舊 payload 重播並驗證新舊 revision 的部署順序。檢查 Milestone 內 Issue 的驗收證據與未結阻擋項；未通過時維持候選狀態。
2. 在發布驗收 Issue 記錄 SHA、該提交 CI run、Cloud Build 連結、部署環境、Container Image Digest、Cloud Run service／region／revision 與流量，以及 LINE 同步與實際操作結果。核對建置來源 SHA、產出 digest 與 revision 實際使用映像一致。無部署的版本標明原因與現行部署版本。
3. 記錄使用者可見變更、相容性、遷移、已知限制、可恢復的 revision 或前版 digest、資料相容條件與回退後的驗證方法。依證據決定是否放行。未完成驗收不得標記正式穩定。
4. 獲發布授權後以 `git tag -a "$version" "$sha" -m "$version"` 建立 Tag，僅推送該 ref；查遠端 peeled SHA 等於候選 SHA。以 `gh release create "$version" --verify-tag --notes-file "$notes"` 引用既有 Tag。Release Notes 放入上述證據與 Milestone 連結。若建立 Release 失敗，重試前核對既有 Tag 與 Release，保留原 Tag。
5. 讀回 Release、Tag 與部署資訊，關閉完成的 Milestone。回退依正式流量授權，記錄實際 revision、時間與復驗結果；需修改程式時發布新版本。

發布前對照當期 Milestone、CHANGELOG 的當期使用者可見變更、Wiki 的實際入口與 Release Notes。歷史限制保留其時間背景；缺少的當期內容從已驗收 Issue 與提交補入。當期驗收、實際保護規則與部署 trigger 分別讀回。Cloud Build 可以與 Repository checks 同時啟動，但同一 SHA 的 push CI 成功後才會建置發布映像。
