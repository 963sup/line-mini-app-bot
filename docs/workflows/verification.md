# 驗證流程

驗證的目標是回答「這次變更的哪些行為已有證據」。命令成功、工具存在與環境配置存在都不是完整驗收。

## 選擇檢查

1. 依影響選擇[驗證矩陣](../standards/testing.md#驗證矩陣)的檢查。複雜決策記錄最可能推翻方案的假設與相應的實驗或回歸案例。
2. 依[測試規範](../standards/testing.md)選擇測試層級。重跑原始失敗路徑，驗證造成問題的規則與受影響的其他入口。核對斷言來自業務規則或契約，並納入適用的拒絕與相容案例。
3. 執行必要的共用檢查。
4. 需要外部系統或裝置時，分開取得環境證據。

在共享工作目錄交付固定 SHA 時，使用隔離 checkout 或 git archive 快照。需讀取 Git 歷史或索引的工具使用同一提交的 checkout；使用 archive 時必須配合同一提交的臨時 index 與快照工作樹。從該版鎖檔與來源重建所需產物，以原提交重現問題並以交付 SHA 驗證。記錄實際執行、跳過項目及工作樹狀態，本地與遠端結果分別留證。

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

`go -C backend test ./...` 包含後端根套件的架構邊界與回歸測試。從儲存庫根目錄單獨重跑這兩項檢查時，可指定測試檔，讓掃描器在應用程式編譯失敗時仍能執行：

```bash
go -C backend test -count=1 architecture_test.go architecture_regression_test.go
```

## 整合證據

- Firestore 案例必須確認 emulator 已啟動、目標 test 實際執行且沒有 skip。
- LINE 驗證需區分 mock、測試 channel 與真實裝置。
- Cloud Run 驗證依[執行環境流程](cloud_run.md#驗收與回退)讀取並核對 service、revision、映像與流量，保留同一觀察時間的對應關係。
- 安全驗證需包含拒絕案例，不能只測 happy path。

## 報告

記錄命令、結果、失敗或 skip、環境與未驗證行為。不得把單一 probe 擴大宣稱為整個整合或部署通過。

## Firestore emulator 整合測試

在 Linux x86_64 的新環境，從專案根目錄執行 `scripts/test/firestore_emulator.sh`。腳本需要專案指定版本的 Go、Bash、curl、tar、sha256sum 與 flock。首次執行會下載並驗證固定版本的 Java 25 JRE 與 Firestore emulator JAR，之後重用本機快取。腳本啟動獨立模擬器，預設執行 Team 與群組整合測試，回傳測試退出碼並關閉模擬器。自動化可傳入其他 Go 測試，例如 `scripts/test/firestore_emulator.sh -run '^TestWikiMembershipAndRevisions$' ./internal/business/repository/adapter/http/wiki`。預設埠 18080 被占用時，可用 `FIRESTORE_TEST_PORT` 指定空閒埠。唯讀環境可將 `FIRESTORE_TOOL_CACHE` 指向可寫目錄。

等本機端點可達後，在另一個終端機指定 `FIRESTORE_EMULATOR_HOST`，用受影響的案例驗證。例如：

```bash
FIRESTORE_EMULATOR_HOST=127.0.0.1:8080 \
  go -C backend test \
  ./internal/business/repository/adapter/http/wiki \
  -run '^TestWikiMembershipAndRevisions$' -count=1 -v
```

## 專案建立重送與跨組織複製

先建置 MINI App 靜態頁面，啟動本機 Firestore emulator，並準備 Python Playwright 與 Chromium。在 backend 目錄執行：

```bash
MINIAPP_BROWSER_EXPORT="$(cd ../frontend/miniapp/out && pwd)" \
FIRESTORE_EMULATOR_HOST=127.0.0.1:8080 \
go test -count=1 -run '^TestProjectSettingsBrowserRoundTrip$' ./internal/business/project/adapter/firestore
```

瀏覽器送出建立個人專案後，測試等後端成功寫入才中斷回應。從畫面重試原請求後，核對開啟的專案 ID 與第一次寫入一致，並透過清單 API 確認個人範圍只有該筆專案。接著儲存欄位與檢視、複製到組織，再重新開啟兩份專案核對欄位名稱、選項及檢視引用。組織與專案資料經 Go HTTP 處理器讀寫 emulator；LINE 登入與 session 使用測試身分。

[瀏覽器驗收案例](../../backend/internal/business/project/adapter/firestore/browser_test.go)

## 文件候選覆核與寫入

- 用一份有文字層的文件和一張手機拍攝的工項表走同一覆核流程。候選可回查引文與來源位置，缺證時明確標示。
- 修正候選後只勾選一筆，應只建立這一筆，並顯示結果與物件連結。確認後撤銷寫入權限時，後端拒絕建立。
- 模擬寫入成功但回應遺失，使用相同建立識別碼重試，應回傳原結果且只保留一筆物件。

[物件契約](../../api/contract/object/objects.yaml)

## 定位權限與裝置驗收

- HTTPS／不安全來源、不支援 API、權限拒絕、OS 關閉定位、逾時、低精度、過舊／未來時間、缺欄／越界、離頁後 callback、跨群組越權。 受控測試使用 mock position；定位成功必須另有 LINE iOS/Android 與外部瀏覽器實機證據，不以桌面模擬取代。

依[任務工具](development.md#任務工具)主動調用適用工具並查驗證據。

## 本機資料路徑效能基準

下列命令在 loopback Firestore emulator 上，以 10 與 100 筆資料執行 Project 詳情進度、Repository 統計、Explore 完整續頁及 Summary 接收與交付。每組先暖機一次，再量測 20 次。比較兩版時維持相同 Go 版本、機器、emulator 與測試資料，避免同時跑其他建置。

```bash
LINE_PERF_BASELINE=1 bash scripts/test/firestore_emulator.sh \
  -tags perfbaseline -run '^TestEmulatorPerformanceBaseline$' \
  ./internal/business/project/adapter/firestore
```

Project 走應用層授權與進度讀取；Repository 走擁有者授權與同一快照的統計；Explore 讀至游標耗盡，命中在最後一頁；Summary 走工作建立、租約、來源驗證、保存與交付，模型與 LINE 使用替身。RPC 統計記錄回傳文件、送出的寫入、交易開始及帶重試 ID 的交易開始。回傳文件數不等於計費讀取或掃描的索引項目數；記憶體數字是量測期間測試程序的配置量，不是尖峰常駐記憶體。模型輸入位元組數不是 Token 數。這組結果不代表外部供應端延遲、正式環境負載或費用。

### 本輪基準留存

環境為 Linux amd64、Go 1.27.4、Intel Xeon Platinum 8573C、Firestore emulator 1.19.8。修改前後使用相同基準程式與資料。比較 Project 時，修改前在每筆符合條件的 Issue 呼叫 `sourceIssue`，由它逐筆核對儲存庫歸屬；修改後在首次符合條件的引用核對一次，再使用 `readIssue`。兩者都在同一唯讀交易快照內讀取。重建修改前的基準時只把進度迴圈切回逐筆 `sourceIssue`，保留其他根因修復及測試程式。

每列是 20 次操作的觀測。延遲為毫秒；其餘是每次操作的平均數，配置量以 bytes 記錄。Explore 的一次操作涵蓋整個續頁流程。

| 路徑       | 版本   | 筆數 |    P50 |    P95 | RPC | 回傳文件 | 寫入 | 交易開始 | 配置 bytes |
| ---------- | ------ | ---: | -----: | -----: | --: | -------: | ---: | -------: | ---------: |
| Project    | 修改前 |   10 |  48.60 | 198.98 |  27 |       33 |    0 |        1 |     518640 |
| Repository | 修改前 |   10 |  12.97 |  19.63 |   8 |       13 |    0 |        1 |     168593 |
| Explore    | 修改前 |   10 |   2.48 |   3.12 |   1 |       10 |    0 |        0 |      66531 |
| Summary    | 修改前 |   10 |  32.19 |  44.34 |  24 |       29 |    5 |        6 |     511443 |
| Project    | 修改前 |  100 | 162.07 | 208.07 | 207 |      303 |    0 |        1 |    4243969 |
| Repository | 修改前 |  100 |  11.38 |  16.36 |   8 |      103 |    0 |        1 |     660715 |
| Explore    | 修改前 |  100 |  22.07 |  29.88 |  10 |      109 |    0 |        0 |     708708 |
| Summary    | 修改前 |  100 |  33.55 |  43.90 |  24 |      209 |    5 |        6 |    1936795 |
| Project    | 修改後 |   10 |  36.96 |  48.95 |  18 |       24 |    0 |        1 |     376075 |
| Repository | 修改後 |   10 |  14.83 |  19.44 |   8 |       13 |    0 |        1 |     162134 |
| Explore    | 修改後 |   10 |   2.72 |   3.64 |   1 |       10 |    0 |        0 |      64374 |
| Summary    | 修改後 |   10 |  37.27 |  49.79 |  24 |       29 |    5 |        6 |     514526 |
| Project    | 修改後 |  100 |  93.32 | 145.26 | 108 |      204 |    0 |        1 |    2642951 |
| Repository | 修改後 |  100 |  12.96 |  19.66 |   8 |      103 |    0 |        1 |     672771 |
| Explore    | 修改後 |  100 |  24.17 |  34.57 |  10 |      109 |    0 |        0 |     702523 |
| Summary    | 修改後 |  100 |  41.73 |  51.36 |  24 |      209 |    5 |        6 |    1948846 |

各列未觀測到帶重試 ID 的交易開始。Summary 每次各呼叫模型及 LINE 替身一次，10／100 筆的模型輸入分別為 880／8,891 bytes。Project 在 100 筆達成減少 99 次 RPC 與 99 份文件的目標。其餘路徑沒有改動，前後延遲差異保留作為測量變動的參考。

重跑時記錄提交、資料規模與相同環境；資料路徑、索引或讀寫策略變更時，比對每個操作的 RPC、文件數與樣本延遲。若相同輸入重新出現逐筆額外讀取，或重複量測仍超出該任務的驗收目標，在原 Issue 留存前後證據並處理。機器間的單次 P95 不作固定 CI 門檻。正式用量與費用另依[維運證據](../operations/observability.md#正式環境證據與恢復)核對。

## 成員治理的隔離測試資料

在本機 Firestore Emulator 使用 `FIRESTORE_EMULATOR_HOST=127.0.0.1:18080 python3 scripts/db/seed_membership.py` 建立固定的 demo-membership 專案與 development channel 測試資料。重跑會核對既有值；同 ID 異值時停止。以同組資源驗證 Owner 移轉、最後 Owner 保護、Team 上層撤權與重新加入，以及下游資源的讀寫。[授權與資格世代](../design/authorization.md#權威與狀態)
