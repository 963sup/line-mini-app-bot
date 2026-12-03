# 驗證流程

驗證的目標是回答「這次變更的哪些行為已有證據」。命令成功、工具存在與環境配置存在都不是完整驗收。

## 選擇檢查

1. 依影響選擇[驗證矩陣](../standards/testing.md#驗證矩陣)的檢查。複雜決策記錄最可能推翻方案的假設與相應的實驗或回歸案例。
2. 依[測試規範](../standards/testing.md)選擇測試層級。重跑原始失敗路徑，驗證造成問題的規則與受影響的其他入口。核對斷言來自業務規則或契約，並納入適用的拒絕與相容案例。
   涉及授權重建時，用[授權驗收清單](authorization_acceptance.md)定位受影響的領域與入口，逐項記錄實測結果。
3. 執行必要的共用檢查。
4. 需要外部系統或裝置時，分開取得環境證據。

開發時執行 `pnpm verify:adaptive`。它從本機相同工具環境的完整驗收證據比較逐檔內容，對相同輸入重用成功證據。Go 變更依目前套件的反向匯入及測試依賴選擇範圍；缺少有效基線、依賴解析失敗或未知路徑時執行全庫驗證。每次調用都重新檢查工作樹，包含未提交變更。加上 `--dry-run` 可預覽。

`pnpm verify:index` 分別核對 HEAD、工作樹 Git tree 與索引產物雜湊，發布完整索引後才切換 current。正式驗收執行 `pnpm verify:full`；發布仍須通過 Release Gate。PR 優先讀取 base SHA 對應的 main push 成功證據，核對 GitHub run、來源 SHA、命令、成功結果、執行前後清冊與工具環境。本機錄證另核對包含日誌的校驗碼。缺少完整證據時執行全量。main push 強制全量驗證。

手動選擇範圍時執行 `scripts/tooling/node.sh pnpm verify:changed --dry-run` 預覽選擇結果，移除 `--dry-run` 即執行。預設比對 HEAD 與目前工作樹，包含已暫存、未暫存及未追蹤檔案。可用 `--base <commit>` 指定比較起點，或重複使用 `--path <儲存庫相對路徑>` 限定本次檢查；指定路徑時，結果只涵蓋列出的範圍。

Go 測試檔變更會執行所屬套件；一般 Go 檔變更另涵蓋預設建置組態下的反向匯入與測試匯入。API 產生器、dispatch 檢查與 Go 產生檔會觸發 `api:check`，套件仍存在時可追蹤已刪除的 Go 產生檔。`docs/` 下的 Markdown 會觸發文件檢查。遇到未涵蓋的路徑、刪除一般 Go 檔或無法定位套件時，執行完整驗證。

要檢查本機相對於遠端主線的變更，可執行 `pnpm verify:changed --base origin/main`。舊指令 `pnpm verify` 與 `pnpm verify:affected` 分別是 `pnpm verify:full` 與 `pnpm verify:changed` 的相容別名。

### 完整儲存庫驗證

本機在 Linux x86_64 安裝鎖檔依賴，依 [CI 設定](../../.github/workflows/check.yml)準備 QA Python 鎖檔內的 Schemathesis、Playwright，以及 Chromium 與系統依賴，並將該 Python 環境加入 PATH。從乾淨 checkout 執行 `pnpm verify:full`，依序驗證現行 API、工具腳本、前端型別與測試、靜態建置、Go 全套件 Firestore Emulator 與 Chromium、vet、build 及文件。GitHub Actions 的必要檢查 `check` 使用同一入口。

在共享工作目錄交付固定 SHA 時，使用隔離 checkout 或 git archive 快照。需讀取 Git 歷史或索引的工具使用同一提交的 checkout；使用 archive 時必須配合同一提交的臨時 index 與快照工作樹。從該版鎖檔與來源重建所需產物，以原提交重現問題並以交付 SHA 驗證。記錄實際執行、跳過項目及工作樹狀態，本地與遠端結果分別留證。

### 契約差異與行為

1. `pnpm api:check` 使用 Redocly、OpenAPI 生成器與契約測試驗證目前的規範與消費端。公開 API、內部 worker 與診斷 API 各自從本次提交產生型別並核對。
2. `pnpm verify:full` 以同一次靜態建置輸出啟動本機 candidate，Schemathesis 直接讀取目前的多檔 OpenAPI 並驗證公開設定回應。單獨重跑可執行 `FRONTEND_DIR="$PWD/frontend/miniapp/out" bash scripts/test/check_candidate_contract.sh`，前置條件為成功的 MINI App 建置。預設埠 18081，可用 `CANDIDATE_TEST_PORT` 覆寫。其他操作依實際角色、測試身分、隔離資料及服務能力另選；candidate 只暴露有限路由。
3. 涉及資料所有權、重試或併發時，沿用本頁的 Firestore Emulator 與 Go 測試；涉及瀏覽器操作時傳入 `MINIAPP_BROWSER_EXPORT` 並確認相應子案例實際通過。錄證應包含 SHA、命令、命中操作或測試、退出碼、適用平台及未驗證範圍。

[oasdiff](https://www.oasdiff.com/docs) · [Schemathesis CLI](https://schemathesis.readthedocs.io/en/stable/reference/cli/)

### 失敗重現與重跑

本機的重要驗收可用 `scripts/tooling/record_check.sh <命令> [參數]` 執行。每次嘗試各自保存於 `.artifacts/checks/`，包括命令、目錄、HEAD、啟動時的 Git 狀態、輸出與退出碼。結果檔缺失代表該次執行尚無完成證據。命令與輸出會被原樣保存，只使用適合寫入本機驗收紀錄的參數。驗收腳本依 Git 工作樹盤點輸入，保存開始與結束時的逐檔指紋；來源變動時保留前後清冊並回傳失敗。完整驗收以全庫輸入為範圍。交接或重用前執行 `scripts/tooling/record_check.sh --check-evidence <該次目錄>`，會重新比對當前工作樹、原命令結果及完成時的指紋。若需重建未提交的內容，另保留相應工作樹快照。

先從第一筆失敗取得操作、輸入、預期及實際結果。根因位於共用模組時，以一個最小失敗案例修正，之後重跑全部受影響的案例。新嘗試應能指出哪個輸入、前置條件或實作已改變。相同來源、命令與已記錄環境若已有失敗或未完成的嘗試，錄證工具要求填寫 `CHECK_RETRY_REASON`、`CHECK_RETRY_CHANGED_CONDITION` 與 `CHECK_RETRY_EXPECTED_OBSERVATION`，並在 `retry.json` 連結原始嘗試。相同識別已有執行中命令時會拒絕重複啟動。服務中斷時保留首次錯誤與重試結果，原因未明時記為待查。

共用 OpenAPI、生成碼、dispatch、能力清冊與消費端由一位整合者統籌。確認生成程序已結束、退出碼為零並通過 `--check`，再交付給編譯與操作旅程。重大交付以固定的來源及同一次建置的 UI 測試；分析產物若報告擷取期間來源有變，協調寫入結束後再重建。

Firestore 包裝腳本對指定 `-run` 的測試檢查 Go JSON 的具名通過事件。驗收特定瀏覽器子案例時，可指定 `GO_ACCEPTANCE_TEST='TestName/subtest'` 核對完整名稱，避免只執行到父測試。效能測試須同時提供本頁列出的 build tag 和環境開關。編譯成功或套件退出碼為零仍需核對實際命中的案例。

### 已知問題結案

在交付 Checkpoint 逐項對照首次失敗、責任者、修正位置、同一路徑的重跑結果與回歸證據。授權拒絕案例應先滿足前置資格，再核對拒絕原因及副作用。只有全部已知問題都有驗收證據，才將該批次標為完成。外部阻塞保留為未完成，記錄所需決定、批准權責及解除後的驗證命令。

## 全庫語意整合基線

以待驗收提交及同一工作樹的契約、實作與生成碼重現行為。

從[領域及共用模組索引](../README.md#領域設計)找到規則擁有者，再以[清冊](../../api/contract/capabilities.json)的 `operationId` 查方法、路徑、handler、核心實作與呼叫端。LINE 查 `lineDispatch` 和 `events`，定位診斷查 `diagnostics`。每項納入整合的入口在變更說明中記錄規則、現行結果、預期結果、受影響的呼叫端和可重跑的驗收。可共用同一案例的操作應列出其各自驗證的結果。

| 納入核對的入口                                                                                                           | 現行契約與行為                                                                                                                         | 驗收位置                                                                                                                      |
| ------------------------------------------------------------------------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------- |
| `searchExplore`、`getRepository`                                                                                         | 省略游標與空值回同一首頁，無效非空值回 400。曝光摘要後仍須重新授權詳情。以現行 HTTP 行為作為整合基線。OpenAPI 的最短長度限制仍需裁決。 | [Explore 驗收](../design/explore.md#驗收案例與待決事項)                                                                       |
| `createOwnerProject`、`getOwnerProject`、`listOwnerProjectItems`、`addOwnerProjectItem`、`removeOwnerProjectItem`        | 專案初始來源與逐筆引用分別保存。預設庫可留空，讀取引用時核對實際來源庫。                                                               | [Project 驗收](../design/project.md#驗收案例與待決事項)                                                                       |
| `createIssue`、`listIssues`、`createDiscussion`、`listDiscussions`、`createDiscussionComment`、`updateDiscussionComment` | 相同鍵與內容回原識別，內容變更或版本衝突依契約處理。保留共用的編號收據範圍及空頁續查。                                                 | [Issue 驗收](../design/issue.md#驗收案例與待決事項) · [Discussion 驗收](../design/discussion.md#驗收案例與待決事項)           |
| `renameLabel`、`updateIssue`、`updateDiscussion`、`updateMilestone`                                                      | 改名保留標籤 ID 和引用，跨庫指派拒絕。里程碑競爭更新檢查版本，資格變更後重新授權。                                                     | [Label 驗收](../design/label.md#驗收案例與待決事項) · [Milestone 驗收](../design/milestone.md#驗收案例與待決事項)             |
| `assignEnterpriseTeam`、`removeEnterpriseTeam`、`listTeamMembers`、`setTeamMember`                                       | Team 指派取決於企業範圍和現行資格。移除指派後更新組織範圍目錄。團隊名單及設定於撤權後回 404，原成員狀態維持。                          | [Enterprise 驗收](../design/enterprise.md#驗收案例與待決事項) · [Membership 驗收](../design/membership.md#驗收案例與待決事項) |

重跑基線時從儲存庫根目錄執行以下命令。瀏覽器案例依[專案建立重送與跨組織複製](#專案建立重送與跨組織複製)準備所需資源。

```bash
scripts/tooling/node.sh pnpm docs:check
scripts/tooling/node.sh pnpm api:check
scripts/tooling/node.sh pnpm --filter @repo/miniapp test
MINIAPP_BROWSER_EXPORT="$PWD/frontend/miniapp/out" bash scripts/test/firestore_emulator.sh ./...
git diff --check
```

提案依各領域設計的完成條件驗收。正式 LINE 與裝置、Cloud Tasks、Pub/Sub 和既有正式資料依相關設計的正式驗收案例及[發布流程](release.md)查驗。整合更新某個入口前，應先取得適用的現行行為證據及相容性決定，並記錄仍需要候選環境驗證的情境。

## 用 GitHub 檢查 main 的 CI

1. 用 GitHub MCP 核對遠端 `main` 的完整 SHA。以該 SHA 找到 `push` 觸發的 Repository checks。若 MCP 的執行紀錄查詢只回傳 PR，可用 `gh run list --branch main --event push --commit <SHA>` 取得 run ID。
2. 透過 MCP 讀取該 run 的 jobs、步驟與日誌，確認結果及第一個失敗步驟。若尚未產生日誌，查執行摘要與錯誤註記。
3. 確認根因後在 `main` 驗證，依[發布授權](../standards/governance.md#授權與決策)推送修正，按新 SHA 核對 CI。只有證據顯示為暫時性故障時，才重跑原 run。
4. 回報提交、CI 結論與 run 連結。若無法取得最終結果，明列缺少的證據。

## 常用命令

```bash
git diff --check
scripts/tooling/go.sh -C backend test ./...
scripts/tooling/go.sh -C backend vet ./...
scripts/tooling/go.sh -C backend build ./...
pnpm --filter @repo/miniapp check
pnpm --filter @repo/miniapp test
```

路由、靜態輸出或映像變更另執行對應 build。契約變更需驗證 OpenAPI、產生碼與兩端消費者。實際可執行入口以目前 `package.json`、Go module 與 CI workflow 為準。

## 後端架構測試

`go -C backend test ./...` 包含 `backend/tests/architecture` 套件的依賴邊界、回歸與 LINE 互動檢查。這個套件可獨立編譯，從儲存庫根目錄執行：

```bash
scripts/tooling/go.sh -C backend test -count=1 ./tests/architecture
```

## 整合證據

`pnpm verify:full` 與直接執行 `bash scripts/check/verify.sh` 都會顯示執行中的指令與輸出，遇到失敗即停止。錄證目錄保留整體輸出、Go 套件清單與已產出的 Go JSON 測試事件。重用成功證據時須通過 `--check-evidence` 的日誌與來源清冊完整性檢查。缺少檢查碼的舊紀錄可供追溯，現行驗收須重新錄證。更新文件驗收狀態前，應核對命令所涵蓋的行為與具名通過事件，並在文件變更後重驗目前工作樹所需的證據。

- Firestore 案例必須確認 emulator 已啟動、目標 test 實際執行且沒有 skip。
- LINE 驗證需區分 mock、測試 channel 與真實裝置。
- Cloud Run 驗證依[執行環境流程](../operations/cloud_run.md#驗收與回退)讀取並核對 service、revision、映像與流量，保留同一觀察時間的對應關係。
- 安全驗證需包含拒絕案例，不能只測 happy path。

## 報告

記錄命令、結果、失敗或 skip、環境與未驗證行為。不得把單一 probe 擴大宣稱為整個整合或部署通過。

## Firestore emulator 整合測試

修改保存格式時先盤點仍可能讀寫的 revision、佇列與回退版本。用隔離資料驗證競爭寫入、撤權、同鍵重放與失敗零部分提交。正式索引、TTL 與 IAM 另從目標環境查驗。

在 Linux x86_64 的新環境，從專案根目錄執行 `scripts/test/firestore_emulator.sh`。腳本需要專案指定版本的 Go、Bash、curl、tar、sha256sum 與 flock。首次執行會下載並驗證固定版本的 Java 25 JRE 與 Firestore emulator JAR，之後重用本機快取。腳本啟動獨立模擬器，預設執行 Team 與群組整合測試，回傳測試退出碼並關閉模擬器。自動化可傳入其他 Go 測試，例如 `scripts/test/firestore_emulator.sh -run '^TestWikiMembershipAndRevisions$' ./internal/business/wiki/internal/adapter/http`。預設埠 18080 被占用時，可用 `FIRESTORE_TEST_PORT` 指定空閒埠。唯讀環境可將 `FIRESTORE_TOOL_CACHE` 指向可寫目錄。

等本機端點可達後，在另一個終端機指定 `FIRESTORE_EMULATOR_HOST`，用受影響的案例驗證。例如：

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:18080 \
  scripts/tooling/go.sh -C backend test \
  ./internal/business/wiki/internal/adapter/http \
  -run '^TestWikiMembershipAndRevisions$' -count=1 -v
```

## 專案建立重送與跨組織複製

先建置 MINI App 靜態頁面並準備 Python Playwright 與 Chromium。在 backend 目錄執行以下指令，由測試腳本啟動本機 Firestore Emulator。

```bash
MINIAPP_BROWSER_EXPORT="$(cd ../frontend/miniapp/out && pwd)" \
  bash ../scripts/test/firestore_emulator.sh -run '^TestProjectSettingsBrowserRoundTrip$' ./internal/business/project/internal/adapter/firestore
```

完整驗證使用這次建置產生的專屬匯出快照。獨立執行 Emulator 並指定 `frontend/miniapp/out` 時，腳本會等候進行中的建置，複製完成的 HTML 和靜態資產。後續建置可與已啟動的瀏覽器測試並行。

瀏覽器送出建立個人專案後，測試等後端成功寫入才中斷回應。從畫面重試原請求後，核對開啟的專案 ID 與第一次寫入一致，並透過清單 API 確認個人範圍只有該筆專案。接著儲存欄位與檢視、複製到組織，再重新開啟兩份專案核對欄位名稱、選項及檢視引用。組織與專案資料經 Go HTTP 處理器讀寫 emulator；LINE 登入與 session 使用測試身分。

[瀏覽器驗收案例](../../backend/internal/business/project/internal/adapter/firestore/browser_test.go)

## 文件候選覆核與寫入

- 用一份有文字層的文件和一張手機拍攝的工項表走同一覆核流程。候選可回查引文與來源位置，缺證時明確標示。
- 修正候選後只勾選一筆，應只建立這一筆，並顯示結果與物件連結。確認後撤銷寫入權限時，後端拒絕建立。
- 模擬寫入成功但回應遺失，使用相同建立識別碼重試，應回傳原結果且只保留一筆物件。

[物件契約](../../api/contract/object/objects.yaml)

## 定位權限與裝置驗收

- HTTPS／不安全來源、不支援 API、權限拒絕、OS 關閉定位、逾時、低精度、過舊／未來時間、缺欄／越界、離頁後 callback、跨群組越權。 受控測試使用 mock position；定位成功必須另有 LINE iOS/Android 與外部瀏覽器實機證據，不以桌面模擬取代。

## 本機資料路徑效能基準

下列命令在 loopback Firestore emulator 上，以 10 與 100 筆資料執行 Project 詳情進度、Repository 統計、Explore 完整續頁及 Summary 接收與交付。每組先暖機一次，再量測 20 次。比較兩版時維持相同 Go 版本、機器、emulator 與測試資料，避免同時跑其他建置。

```bash
LINE_PERF_BASELINE=1 bash scripts/test/firestore_emulator.sh \
  -tags perfbaseline -run '^TestEmulatorPerformanceBaseline$' \
  ./internal/business/project/internal/adapter/firestore
```

單獨量測 Milestone 時，將同一命令的 `-run` 改為 `'^TestMilestoneCountBaseline$'`。它在 0、10、100、1,000、5,000 筆已指派問題外各放一筆其他里程碑的問題，分別量測唯讀交易內的計數與經授權的詳情讀取，並核對狀態、分母及已關閉數。詳情沿用 HTTP 的 12 秒期限。列表每頁最多 20 個里程碑，會分別查計數，詳情樣本不能代表整頁延遲。

Project 走應用層授權與進度讀取；Repository 走擁有者授權與同一快照的統計；Explore 讀至游標耗盡，命中在最後一頁；Summary 走工作建立、租約、來源驗證、保存與交付，模型與 LINE 使用替身。RPC 統計記錄回傳文件、送出的寫入、交易開始及帶重試 ID 的交易開始。回傳文件數不等於計費讀取或掃描的索引項目數；記憶體數字是量測期間測試程序的配置量，不是尖峰常駐記憶體。模型輸入位元組數不是 Token 數。這組結果不代表外部供應端延遲、正式環境負載或費用。

重跑時記錄提交、資料規模與相同環境；資料路徑、索引或讀寫策略變更時，比對每個操作的 RPC、文件數與樣本延遲。若相同輸入重新出現逐筆額外讀取，或重複量測仍超出該任務的驗收目標，在原 Issue 留存前後證據並處理。機器間的單次 P95 不作固定 CI 門檻。正式用量與費用另依[維運證據](../operations/observability.md#正式環境證據與恢復)核對。

## 成員治理的隔離測試資料

在本機 Firestore Emulator 使用 `FIRESTORE_EMULATOR_HOST=127.0.0.1:18080 python3 scripts/db/seed_membership.py` 建立固定的 demo-membership 專案與 development channel 測試資料。重跑會核對既有值；同 ID 異值時停止。以同組資源驗證 Owner 移轉、最後 Owner 保護、Team 上層撤權與重新加入，以及下游資源的讀寫。[授權與資格世代](../design/authorization.md#權威與狀態)
