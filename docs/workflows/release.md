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

1. 比對上一個產品 Tag 與候選 main 完整 SHA，按[產品版本與驗收](../standards/governance.md#產品版本與驗收)判定版本。依[契約基準與逐操作核准](#契約基準與逐操作核准)記錄支援範圍、重送與回退決定並驗證。檢查 Milestone 內 Issue 的證據與未結阻擋項，未通過時維持候選狀態。
2. 在發布驗收 Issue 記錄 SHA、該提交 CI run、Cloud Build 連結、部署環境、Container Image Digest、Cloud Run service／region／revision 與流量，以及 LINE 同步與實際操作結果。核對建置來源 SHA、產出 digest 與 revision 實際使用映像一致。無部署的版本標明原因與現行部署版本。
3. 記錄使用者可見變更、相容性、遷移、已知限制、可恢復的 revision 或前版 digest、資料相容條件與回退後的驗證方法。依證據決定是否放行。未完成驗收不得標記正式穩定。
4. 獲發布授權後以 `git tag -a "$version" "$sha" -m "$version"` 建立 Tag，僅推送該 ref；查遠端 peeled SHA 等於候選 SHA。以 `gh release create "$version" --verify-tag --notes-file "$notes"` 引用既有 Tag。Release Notes 放入上述證據與 Milestone 連結。若建立 Release 失敗，重試前核對既有 Tag 與 Release，保留原 Tag。
5. 讀回 Release、Tag 與部署資訊，關閉完成的 Milestone。回退依正式流量授權，記錄實際 revision、時間與復驗結果；需修改程式時發布新版本。

發布前對照當期 Milestone、CHANGELOG 的當期使用者可見變更、Wiki 的實際入口與 Release Notes。歷史限制保留其時間背景；缺少的當期內容從已驗收 Issue 與提交補入。當期驗收、實際保護規則與部署 trigger 分別讀回。Cloud Build 可以與 Repository checks 同時啟動，但同一 SHA 的 push CI 成功後才會建置發布映像。

## 契約基準與逐操作核准

1. 發布責任人在驗收 Issue 記錄候選的完整 SHA、可達的上一個 annotated 產品 tag 及其 peeled SHA，並核對公開服務的 revision、映像 digest、來源 SHA、流量、直接 revision 入口及回退範圍。首版沒有發布 tag 時記錄理由。列出仍受支援的 UI、既有 LIFF 頁面、外部整合與離線重試端，註明各端能否分期切換及如何停止舊請求。
2. Worker 責任人核對仍能產生任務的 revision、佇列及排程、在途與可重送的舊 payload、保留與重試窗口、回退後的讀寫相容性。對每個仍須支援的生產者版本重播代表性舊 payload。記錄選定基準、證據、核對時間與責任人。只有確認兩者相同時才沿用公開基準。
3. 例如 PR #117 的歷史候選為 `36f534a49e9551e68cfb398ef4e5f5f3e190cfd8`，v0.1.0 的 peeled SHA 為 `8b77f5298c1e9ba4f8a0d0c49b9a7678530e2beb`，曾觀察到的服務版本為 `25a2a401b0c180ee933c62d065247ac0bef2851d`。這些值供重現該次審查。操作人應以本次的部署、支援與重送證據另行決定；分支最新提交或待驗收的候選無法證明已有舊版本退役。
4. 發布責任人以同一份聲明確認三項事實：已發布的 annotated tag 與其 peeled commit、仍受支援的公開消費端所對應的全部提交，以及仍可能交付或重送任務的全部 worker 提交。把具名版本、流量與回退、LIFF 切換、queue 重試與延遲工作證據記在發布驗收 Issue 的決定留言。停止支援須在該處記錄退役證據與生效點。
5. 具委任的管理者將這份決定發布為單一 repository variable `CONTRACT_SUPPORT_WINDOW`。CI 使用 Actions 當次注入的 JSON。下列為結構，佔位符須換成已核定的值。`public` 必須包含 `release.commit`；`worker` 須獨立、完整且非空。所有 SHA 均為完整的 40 位祖先提交。

```json
{
  "release": { "tag": "vMAJOR.MINOR.PATCH", "commit": "<released commit>" },
  "decision": "https://github.com/963sup/line-mini-app-bot/issues/<issue>#issuecomment-<decision>",
  "public": ["<released commit>", "<other supported commit>"],
  "worker": ["<commit that can still produce or replay work>"]
}
```

驗證會對照 Git 中最新可達的 annotated 產品 tag、完整提交與逐操作指紋，並保存 `support-window.json`。決定連結供獨立審核者核對授權與退役證據。缺少或無效的聲明會阻擋放行，即使對已發布 Tag 的診斷沒有差異。改 SHA、升產品版本或更新 CI 步驟名稱都不構成消費端已切換的證據。首次採用時，須將仍有效的舊 public／worker 窗口併入同一份決定；不得因更換記錄格式而移除版本。

本機或 Codex Cloud 的線上工具準備 `bash scripts/setup/install_runtimes.sh all` 會唯讀同步該變數，也可單獨執行 `python3 scripts/release/check_release.py --sync-contract-window`。維護環境使用具 repository Variables 讀權的 `GH_TOKEN` 或 `GITHUB_TOKEN`。離線時 `pnpm verify contracts` 使用與 checkout HEAD 相符的快照，快照包含變數更新時間。重現既有決定可直接傳入原始 `CONTRACT_SUPPORT_WINDOW` JSON。GitHub Actions 只採用當次設定；工程步驟獨立執行。

從乾淨的候選 checkout 逐基準產生報告。將下列 `BASE` 設為一個已確認的完整 SHA；對每個公開支援基準及適用的 worker 生產者分別執行相應命令。同一操作在不同基準的變更各自審核。

```sh
mkdir -p .artifacts
scripts/tooling/node.sh pnpm --silent api:compat --audience public --base "$BASE" --review-report > ".artifacts/public-$BASE.json" 2> ".artifacts/public-$BASE.log"
scripts/tooling/node.sh pnpm --silent api:compat --audience worker --base "$BASE" --review-report > ".artifacts/worker-$BASE.json" 2> ".artifacts/worker-$BASE.log"
```

比對出待審操作時，工具會輸出 JSON 與非零退出碼。核對 JSON 的 `baseCommit`、`candidateHead`、`reports[].audience` 和每筆 `gate`。以具名操作的 method/path、operationId、兩端完整 SHA-256 指紋、設計依據、受影響消費端、測試與實際切換方案，向具可核驗委任的批准者請求逐項決定。待審操作的 `transition` 包含檢查器使用的操作名稱與兩端指紋。移除操作時，`after` 為 null，`transition.after` 保存刪除後的精確指紋。

收到獨立核准後，僅將獲准的公開操作加入[公開契約核准清冊](../../api/contract/approved-public-changes.json)。每項使用 `{"operation":"METHOD /path","before":"<64 hex>","after":"<64 hex>"}`，與同次 checker 回報逐字相符，並在審查紀錄連結批准者的決定。Worker 比對不讀取公開清冊；仍有能重送舊格式的工作時須維持相容，或取得停用及回退證據後重新決定基準。重新執行 `pnpm verify contracts` 與完整 `pnpm verify`，核對所有選定基準、已批准與待審項數及 GitHub 上同一提交的必須檢查。工程步驟成功、版本號調整或空白的倉內消費端欄位均不足以批准發布。

[PR 117 公開契約逐項覆核](public_contract_review.md)記錄此候選相對首版的 31 項差異、消費端處置及放行條件。
