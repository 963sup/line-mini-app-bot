# 發布流程

## 日常 main 發布

日常開發直接發布到 Published。Google Cloud 操作依 [gcloud](gcloud.md)、[Cloud Build](cloud_build.md) 與 [Cloud Run](cloud_run.md) 三份流程；本頁只定義端到端決策、順序、停止條件與產品驗收。判斷是否已上線應看同一 SHA 的 Cloud Build 結果、映像 digest、revision 與實際流量；Repository checks 只表示工程檢查結果。

各階段的決策權與授權邊界依[產品與工程治理](../standards/governance.md#授權與決策)。

## 在 main 開發與推送

1. 固定在 `/workspace/line-mini-app-bot` 的 `main` 開發，共用同一個工作目錄。任務直接在 `main` 完成，不開任務分支、額外 worktree 或 PR。
2. 開始前以 GitHub MCP 查遠端 main，再用 Git CLI 抓取並比對 `origin/main`。有遠端更新時，先整合到本地 `main`；工作區有未提交變更時，先核對歸屬並保留內容。
3. 依[驗證流程](verification.md#選擇檢查)執行推送前檢查。純文件變更執行 `pnpm docs:check`。審閱暫存差異，僅提交本次授權的內容。本地工作樹、暫存、diff、squash 與 rebase 使用 Git CLI；同一項完整變更以一個 atomic commit 發布，禁止用逐檔 MCP 寫入拆成零碎提交。
4. 再核對遠端 `main`，確認推送及其自動觸發的操作均在授權內，再以一般快進推送。遠端已前進時，整合並重驗後再推。若 GitHub 拒絕直接推送，回報實際規則與錯誤，交由有權限者調整衝突的設定。
5. 以 GitHub MCP 核對 `main` 的提交與內容，再依[驗證流程](verification.md#用-github-檢查-main-的-ci)追蹤該提交的 push CI。回報 SHA、CI 結果及連結。正式部署另依部署授權處理。

## 正式 trigger 一次性切換

1. 經核准後，匯出現行 trigger 的非機密設定，停用舊 push trigger，等待既有正式建置到終態。列出所有相關專案／區域的 trigger，確認 main push 已無部署路徑。在此條件成立後才推送候選；用該 SHA 核對有 GitHub push CI 且未產生自動部署。
2. 建立手動 Cloud Build trigger，使用相同 GitHub repo 的 Git source、根目錄 cloudbuild.yaml 與核准的 build 帳戶。以實際服務逐項比對 Artifact Registry、runtime 帳戶、Secret 數字版本、公開設定、CPU、最小實例、背景工作與 LINE environment；空字串可能清除有效設定。先確認目標資料索引與保留策略具相容性。資源缺少或有未核准的差異時停在此階段。
3. 指定受控 Storage bucket 的 `_RELEASE_LOCK_BUCKET`，核對建置帳戶僅對相應鎖物件有 create/get/delete，沒有其他寫入者或生命週期規則提前刪鎖。所有正式發布使用相同 bucket、project、region、service；限制直接 deploy、build submit 與替換 substitutions 的能力。鎖與候選可能產生 Storage、Build、Run 費用。
4. 固定 GitHub push run、完整 main SHA、變更範圍與回退前提。手動 trigger 的執行授權須涵蓋候選、LINE 同步與切流量，再依 [Cloud Build 流程](cloud_build.md#執行既有-trigger)執行。CI 查不到、失敗、仍在跑、來源不可驗或 main 已前進時，停止發布。首版需先有測試 channel／裝置及資料相容證據。選單若需重置，另核對 Messaging channel 與使用者綁定，取得重置授權後才覆寫 `_ALLOW_RICH_MENU_RESET=true`；預設 `false` 不會刪除。產品 Tag 仍依產品 Release 階段處理。

單次發布決策需指定完整 SHA、同一 SHA 的 CI、影響範圍、候選及正式環境、外部副作用、回退目標、停止條件與允許的補償操作。手動 trigger 的 Build 核准是該決策的執行點。維持 `gitFileSource.path=cloudbuild.yaml` 並省略 `gitFileSource.revision`，讓發布設定與指定來源解析到相同 revision。若另一筆推送取消 CI，等同分支建置結束後重跑原 run，讀回 head SHA、attempt 與結論。若 main 已前進，仍可驗收原提交；正式發布依來源檢查停止，改採其他 SHA 需重新確認範圍。

首次發布前先建立固定的 `line-navigation-publisher` Cloud Run Job，並將部署帳戶的 Job 權限限於此 Job。正式發布持鎖更新 Job、核對映像 digest，再執行一次；重置旗標只對該次執行生效。

切流量前記錄既有 LINE alias、預設選單及舊用戶綁定的可恢復狀態。新舊服務須能處理同步期間的選單動作。零流量候選仍可能啟動背景工作：確認 Pub/Sub topic、Cloud Tasks 目標、重送鍵、租約及舊版重試相容性。停用的 worker 保持停用。有發送成功但確認遺失、版本不能共存或不可逆清理時，停止後續步驟，依同一發布決策核對外部結果並補償。

## 候選部署

以下步驟的讀回命令與證據格式依 [Cloud Run 流程](cloud_run.md)。

1. 取得目標 project、region、service 與目前 traffic。
2. 建立不可變映像與候選 revision。
3. 核對 runtime env、Secret references、service account 與資料相容。
4. 在不影響正式流量的條件下做健康、API 與核心流程 smoke。
5. 確認回退 revision。

## 切換與觀察

經發布授權後切換流量，觀察錯誤率、延遲、授權拒絕、工作佇列與 LINE 核心流程。達停止條件時立即回復既有流量配置。部署後才做的資料清理必須等回退窗口結束並另有授權。

鎖從讀回前版流量起持有到確認指定 revision 承接 100% 流量。競爭者的 generation=0 建立失敗即停止。持鎖建置中止時從 Issue 與 Cloud Build 核對 build ID、當時 main SHA、鎖 owner、LINE job 是否仍執行、實際 aliases、流量與 digest。先等所有寫入停止；LINE 若已變更而服務仍舊，依[選單回退](../operations/troubleshooting.md#rich-menu-舊選單清理)用相容的前版映像恢復並讀回。若已切換則依核准的回退決策還原流量並驗證外部操作。核對 owner、generation 與清理授權後，以 `gcloud storage rm "$lock" --if-generation-match="$generation" --project="$project" --quiet` 清理。禁止按時間強制搶鎖。回退與緊急操作同樣排除其他發布者；只重試已確認尚未完成的階段。

## 產品工作管理

先搜尋相關 Issue，確認範圍、所屬 Milestone 與 Project Item。首版使用 [v0.1.0 Milestone](https://github.com/963sup/line-mini-app-bot/milestone/1)。開始實作時移至 In Progress；驗收後附證據、關閉 Issue 並移至 Done。看板不可用時先在 Issue 記錄優先級與阻擋原因，恢復後再同步。使用者入口變更時核對 [Wiki](https://github.com/963sup/line-mini-app-bot/wiki) 導覽。

### 初始化與維護 Views

先列出 owner 的 Projects 與儲存庫已連結的 Projects，查重後重用或建立 LINE MINI App Bot，連結儲存庫並加入版本 Issues。如查詢遭拒，在現有 Issue 記錄 owner、缺少的讀取或專案寫入能力與下次重試條件。由 owner 授予指定 Project 的最小存取權；個人 Projects 可用官方 GraphQL `createProjectV2View`、`updateProjectV2View` 與 Field／Item mutations；先以 introspection 核對支援的 layout、configuration，再依目標 Project 讀回結果。CLI OAuth 的 `read:project` 支援盤點，`project` 才可管理；依憑證類型及 owner 的實際存取權選最小範圍，限定指定產品，憑證留在授權環境。在看板可用時按需要建立下列檢視，版本切換時同步更新 Milestone 篩選。

- Development Board 用 Board 按 Status 分欄、Priority 排序，顯示 Milestone 及 Labels。Todo 與 Done 欄分別提供 Backlog、Completed。
- Current Milestone 用 Table 篩選目前 Milestone，按 Status 分組、Priority 排序。以標籤篩選 Bugs、架構與技術債；經常獨立使用時才儲存為 View。
- Release Readiness 使用當期版本檢視中的發布驗收 Issue 與阻擋項目。跨版本需要時序規劃且已有排程日期時，再開 Roadmap，以日期呈現、按 Milestone 分組。

### 建立產品 Release

1. 比對上一個產品 Tag 與候選 main 完整 SHA，按[產品版本與驗收](../standards/governance.md#產品版本與驗收)判定版本。以 `pnpm api:compat --audience <public|worker> --base <基準>` 核對下列各支援基準。公開操作跨階段變更時，逐一審核各支援基準到候選版本的完整差異；核准清單精確匹配兩端，分段核准不會自動串接。首版無已發布 Tag 時，在驗收 Issue 記錄選定的完整基準 SHA 與理由。CI 對公開 API 核對最近可達的產品版本 Tag 與 SUPPORTED_CONTRACT_SHA；未設定 SHA 時以 push 前或 PR 目標補查。worker 以 SUPPORTED_WORKER_CONTRACT_SHA 指向仍能生產或重送舊格式的版本；未設定時沿用公開基準 SHA（缺少時沿用事件基準）。調整基準先核對流量與回退 revision、佇列中的任務及重試窗口。新增必填欄位前，用舊 payload 重播並驗證新舊 revision 的部署順序。檢查 Milestone 內 Issue 的驗收證據與未結阻擋項；未通過時維持候選狀態。
2. 在發布驗收 Issue 記錄 SHA、該提交 CI run、Cloud Build 連結、部署環境、Container Image Digest、Cloud Run service／region／revision 與流量，以及 LINE 同步與實際操作結果。核對建置來源 SHA、產出 digest 與 revision 實際使用映像一致。無部署的版本標明原因與現行部署版本。
3. 記錄使用者可見變更、相容性、遷移、已知限制、可恢復的 revision 或前版 digest、資料相容條件與回退後的驗證方法。依證據決定是否放行。未完成驗收不得標記正式穩定。
4. 獲發布授權後以 `git tag -a "$version" "$sha" -m "$version"` 建立 Tag，僅推送該 ref；查遠端 peeled SHA 等於候選 SHA。以 `gh release create "$version" --verify-tag --notes-file "$notes"` 引用既有 Tag。Release Notes 放入上述證據與 Milestone 連結。若建立 Release 失敗，重試前核對既有 Tag 與 Release，保留原 Tag。
5. 讀回 Release、Tag 與部署資訊，關閉完成的 Milestone。回退依正式流量授權，記錄實際 revision、時間與復驗結果；需修改程式時發布新版本。

發布前對照當期 Milestone、CHANGELOG 的當期使用者可見變更、Wiki 的實際入口與 Release Notes。歷史限制保留其時間背景；缺少的當期內容從已驗收 Issue 與提交補入。當期驗收、實際保護規則與部署 trigger 分別讀回。push 後啟動的 Repository checks 無法阻止已同時開始的自動部署；放行若依賴該檢查，須先取得同一候選的驗證證據或經核准調整部署門檻。
