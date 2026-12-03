# 授權驗收歷史基準

此頁保留初次盤點的分母與差額。內容取自 `426459d5` 的驗收清單。現行操作狀態與測試證據見 [授權重建驗收清單](authorization_acceptance.md)。

## 操作分母與驗收差額

下表是初次盤點的歷史基準。現行 HTTP 操作以[能力契約](../../api/contract/capabilities.json)為準。盤點以可獨立觸發的入口及能力契約要求逐一追蹤的事件為計數單位。同一授權決策可服務多個入口；LINE 事件列與分派列保留交叉對照。靜態資產按已註冊路由樣式計數。此數字衡量清冊範圍；一個入口中有多個命令或欄位操作時，須逐一驗證才能結案。

| 範圍                     |    列數 |  已驗 |    待驗 | 授權依據與範圍                                                                                                                                                                                                                                                                                                                            |
| ------------------------ | ------: | ----: | ------: | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| HTTP 能力契約            |     115 |     1 |     114 | 含內部摘要 worker，見逐項矩陣。                                                                                                                                                                                                                                                                                                           |
| LINE 分派與事件          |      17 |     0 |      17 | 11 個分派及 6 個事件條目，見逐項矩陣。                                                                                                                                                                                                                                                                                                    |
| 背景執行                 |       2 |     0 |       2 | Summary 復原、Object outbox；服務只能處理已持久化且仍有效的工作。                                                                                                                                                                                                                                                                         |
| 維運命令                 |       5 |     0 |       5 | inspect、nominate、revoke、sync-line-navigation、check-firestore。指定與撤回須版本及工單；讀取檢查不得寫入或輸出文件內容。[指定 CLI](../../backend/internal/business/authorization/internal/adapter/cli) · [維運入口](../../backend/main.go)                                                                                              |
| 驗簽入口                 |       1 |     1 |       0 | 群組或個人事件進入分派前須通過渠道簽章驗證。[Webhook](../../backend/internal/transport/line/webhook.go) [已驗渠道金鑰、原始本文與拒絕後零分派](../../backend/internal/transport/line/webhook_test.go)。                                                                                                                                   |
| 診斷                     |       1 |     1 |       0 | 公開位置驗證限本次輸入，不授予出勤或身分證明。[診斷契約](../../api/diagnostics/openapi.yaml) · [實作](../../backend/internal/transport/http/geolocation.go) [允許、拒絕及公開欄位測試](../../backend/internal/transport/http/geolocation_test.go) · [前端](../../frontend/miniapp/src/diagnostics/geolocation-test/GeolocationTest.tsx)。 |
| 瀏覽器靜態路由           |      19 |     0 |      19 | 16 個 MINI App 路由、診斷頁與 2 個資產前綴。公開取得頁面不能取得使用者業務資料。[路由清單](../../backend/internal/transport/http/browser/routes.go)                                                                                                                                                                                       |
| **已識別入口與契約條目** | **160** | **3** | **157** | 每列須有業務依據、可達路徑及對應的反例證據。                                                                                                                                                                                                                                                                                              |

本輪確認 3 項具體差異，修正 2 項文件衝突。Milestone 編輯由當前庫角色決定；Journal 發表由交易核對當前庫寫權。當時只驗證到內部協作交易。後續新增的四項正式操作另見上方協作治理驗收。[授權設計](../design/authorization.md) · [日誌設計](../design/journal.md) · [協作交易](../../backend/internal/business/repository/internal/adapter/firestore/collaboration.go)

仍待查核操作內不同欄位、命令與生命週期狀態的組合。正式 IAM 與 LINE 渠道身分不由本機測試背書。
