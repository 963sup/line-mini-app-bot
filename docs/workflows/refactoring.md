# 重構流程

依[工程規範](../standards/engineering.md#第一性原理與根因修復)處理設計根因。重構建立的行為基線須區分已核准行為與待修正缺陷。

## 前置分析

1. 先由業務需求與失敗反例推導目標模型，說明現行責任或資料流與目標的差距。找出所有呼叫者、產生來源、測試、設定與文件。
2. 依[測試規範](../standards/testing.md#驗證與效益)選擇可比較的基準與驗收目標。
3. 追查錯誤責任、模型、契約或依賴如何導致問題，列出受影響的消費者與資料。將缺陷修復與需要另行授權的產品需求分開。
4. 確認工作區中不屬於本次的變更。

## 執行

- 在正確的擁有者修正規則，依契約與依賴關係安排模型、資料、API 和消費者的切換。
- 涉及已發布契約或持久化資料時，確認各版本的讀寫能力、遷移次序、回退方案與舊路徑的移除條件。
- 更名時同步型別、路由、設定、測試與文件，最後搜尋舊識別字。
- 合併重複前確認它們有相同語意與變更原因。
- 刪除程式前確認無 runtime、生成、反射、設定或維運入口。

## 驗證

依[驗證流程](verification.md)重跑原始失敗情境及仍有效的基線。若測試把已證實的缺陷鎖成預期，依權威契約修正測試並保留回歸證據。檢查公開契約、序列化、資料相容、授權及效能。跨目錄搬移需驗證來源已清空、目的地完整、所有引用更新。若需要兼容層，明定移除條件。

依[任務工具](development.md#任務工具)主動調用適用工具並查驗證據。

## b224924a 審查與分階段重構提案

依[用例基準](../design/business_capability_model.md#七要素用例矩陣)、[權威關係](../design/resource_model.md#資源關係圖)與[套件匯入](../architecture/dependencies.md#業務套件的實際匯入)排序。以下是程式路徑的靜態證據；正式資料中兩種 membership 模式的數量、併發發生率與延遲未量測。P0 表示優先封住資格與提交的缺口，不代表已觀察到正式事故。

| 階段與根因                                 | 影響、效益與建議修正範圍                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             | 可量測驗收與成本                                                                                                                                                                                                                              |
| ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| P0 跨 Owner 來源授權在交易前完成           | AddReference 在 Sources.Authorize 取得 ID、Owner；ChangeReference 在交易內查專案資格、連結與來源，但 ActiveOwner 只接收來源 ID 與 Owner。另一組織撤銷 actor 資格而來源 Owner 不變時，兩次判定可能不同。Inspections 也有相同提交邊界。將 actor 傳入來源庫的交易內資格判定，優先覆蓋新增引用與送驗。[用例](../../backend/internal/business/project/application/references.go) · [引用交易](../../backend/internal/business/project/adapter/firestore/references.go) · [送驗](../../backend/internal/business/project/adapter/firestore/inspections.go) | 現況兩種寫入皆未將來源 actor 傳給 ActiveOwner；目標兩種均重查。在 emulator 控制撤權時點，核對引用、Project 版本、送驗及最新指標均零部分寫入；同 Owner、仍有資格及結果未知重送維持既有行為。成本為跨組織交易多讀資格文件，記錄前後讀數與延遲。 |
| P0 首次群組建庫分成兩筆交易                | ResolveRepositoryOwner 讀偏好與資格後，ObserveGroup 另一筆交易才建立 Binding、庫及候選索引。兩者間撤權或改選可留下不合當前選擇的歸屬。把首次 Owner 決定接入建庫交易；沿用缺少有效選擇時的個人歸屬語意。已有綁定沿用原庫。[Owner 選取](../../backend/internal/business/organization/adapter/firestore/store.go) · [綁定協調](../../backend/internal/business/repository/application/bindings.go)                                                                                                                                                      | 首次判定與寫入由兩個交易邊界降至一個。回歸涵蓋改選、撤權、兩個事件競爭首次建立、重送及離群，成功後每個群組恰一綁定、一個新庫；記錄交易重試及讀取成本。                                                                                        |
| P1 首個離群事件沒有 Binding 水位           | 若先收到離群而尚無 Binding，ObserveGroup 直接成功返回。之後才收到較早且帶 actor 的活動時，首次建立分支無水位可比較，可能產生 ACTIVE 綁定；Team 另有自己的水位。由 Binding 擁有者在未建庫時保存離群水位，正常重新加入才建庫。[綁定交易](../../backend/internal/business/repository/adapter/firestore/store.go) · [現有測試](../../backend/internal/business/repository/adapter/firestore/store_test.go)                                                                                                                                               | 以空資料起始分別送達「活動、離群」及反序，最終有效綁定數均為零；再送較新的活動後恰一有效綁定。比較額外水位文件與讀寫成本。                                                                                                                    |
| P1 獨立資格查得到，組織切換器卻只列 legacy | Organization.VisibleTo 支援獨立資格；Context 以 ownerUserId／memberUserIds 選候選並只保留 VisibleLegacyOrganization。正式資格者可能能開已知資源卻無法從選單進入。先確認切換器是否承諾支援獨立模式，再由 Membership 提供候選、Organization 逐筆確權。[實作](../../backend/internal/business/organization/adapter/firestore/store.go) · [前端入口](../../frontend/miniapp/src/shell/OrganizationSwitcher.tsx)                                                                                                                                          | 分別以 legacy、僅獨立資格及已撤權三份 fixture 比較清單、選取與直接存取。目標在核准支援的模式中可見性差異為零；記錄增加的查詢及索引需求，避免雙寫名單。                                                                                        |
| P1 共用文件混合多種 Owner 與角色           | orgstore.Document 同時包含企業 owners、組織 owner、Team managers 及 membershipMode；多域直接解碼同一形狀。Team 目錄亦直接掃描 memberships 候選。優先在下一個需要改動的讀取點改用擁有者提供的具名查詢；保留既有交易與欄位。[共用文件](../../backend/internal/business/internal/adapter/firestore/store.go) · [Group 目錄](../../backend/internal/business/team/adapter/firestore/group_catalog.go)                                                                                                                                                    | 先消除一處非擁有者對 memberships 查詢欄位的依賴，原本每頁十筆候選的游標、撤權與過期世代案例均須通過；每一片比較查詢數。成本為接線及相容資料測試。                                                                                             |
| P1 Journal 快照依賴具體 adapter            | snapshotWork 對 Object 與 Space 的 ReferenceName 有兩個直接 adapter 匯入。由 bootstrap 注入既有兩個讀取函式，沿用呼叫端交易；保留快照與原始引用兩者。[快照與建立收據](../../backend/internal/business/journal/adapter/firestore/store.go) · [既有接線](../../backend/internal/bootstrap/journal.go)                                                                                                                                                                                                                                                  | 兩個具體匯入降到零；名稱快照、來源消失、失敗無收據、同鍵重送均回歸，交易數與文件讀數不增加。成本限於建構與測試接線。                                                                                                                          |
| P2 過細套件與契約命名                      | Issue Service 嵌入 command/query，兩者共享 Access；能力鍵 project.group 指到 Owner 路由。先辨識真正的呼叫者與獨立規則；待需改動同一用例時才試合併。能力索引可先加 canonical／相容說明。[Issue 組裝](../../backend/internal/business/issue/application/service.go) · [能力索引](../../api/contract/capabilities.json)                                                                                                                                                                                                                                 | 每次限定一個能力，比較一次同型變更涉及的套件數、跨域匯入、建置及測試時間；沒有減少維護成本即維持原結構。保留所有 operationId、行為與資料路徑，公開破壞性差異為零。                                                                            |

每個切片先用同一份 fixture、工具版本與執行環境留原結果，依已驗證的失敗機制完成必要修正，以相同情境驗證；若分階段交付，標明尚未成立的不變條件及下一階段的驗收點。依序驗收 P0 的交易語意、P1 的關係與依賴、最後才決定 P2 是否值得執行。未啟用 emulator 的跳過案例不計為行為通過；部署、資料回填及移除相容入口各需另案決定。現有入口測試包括[來源拒絕](../../backend/internal/business/project/application/access_test.go)、[來源／撤權整合案例](../../backend/internal/business/project/adapter/firestore/references_test.go)、[群組資格與事件排序](../../backend/internal/business/team/adapter/firestore/group_catalog_test.go)與[日誌查詢範圍](../../frontend/miniapp/tests/journal_read_scope.test.tsx)。

### 基準驗證紀錄

在 b224924a 的後端快照執行 TestDependencyBoundaries、TestUnregisteredBusinessContextBoundaries、Project 與 Repository application 測試及 Attendance 審核 policy 測試，均通過。在 Firestore emulator 執行 Team 正式資格與舊事件排序、Membership 接受邀請重送、Project 來源與撤權案例，另驗證 Project 歸屬不隨選取的庫改變，五例均通過。前端 projects.test.tsx 與 journal_read_scope.test.tsx 合計 35 例通過、零跳過。逐一展開根契約的 operationId，在用例矩陣各出現一次。這些案例涵蓋既有行為；P0 欄所列兩個交易交錯情境仍待專項驗證。
