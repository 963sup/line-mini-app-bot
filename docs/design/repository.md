# 儲存庫

工作庫詳情與清單只回傳已啟用且當前角色至少為 Read 的工作庫。授予協作角色時在同一交易建立清單索引，清單合併使用者索引與目前正式擁有組織的工作庫，按庫 ID 排序、去重及分頁。逐庫讀取時在同一交易核對角色與啟用的聊天室綁定。組織移交可改變清單可見性。單有聊天室互動或組織會員資格無法讀取庫內容。

## 目標、需求與範圍

- **Objective**。提供業務資料的工作庫範圍、Owner 與聊天室連結。
- **Requirements**。支援管理、讀取、地址、空間、統計及庫權供應。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                                   |
| -------- | ------------------------------------------------------------------------------ |
| 業務目的 | 提供業務資料的工作庫範圍、Owner 與聊天室連結。                                 |
| 責任分界 | Repository 管理工作庫範圍，Issue、Discussion、Object、Project 等保有各自資源。 |

用例流程：取得庫統計。

```mermaid
flowchart TD
  input["操作者、庫識別與讀取範圍"] --> decision{"目前仍具該庫讀權？"}
  decision -->|是| accept["依各來源提供的計數組成統計"]
  decision -->|否| reject["拒絕讀取並隱藏計數"]
```

Repository 擁有工作庫身分、Owner、啟用狀態、聊天室綁定及庫內空間。Issue、Discussion 等領域在庫的範圍內管理各自資源。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                               |
| -------- | ------------------------------------------ |
| 工作庫   | 庫內資源的歸屬範圍                         |
| Owner    | 擁有該庫的個人或組織                       |
| Space    | 庫內空間                                   |
| 庫統計   | 依來源領域的計數組成的查詢結果             |
| 群組綁定 | 工作庫與外部聊天室的正式關係               |
| 協作授權 | 工作庫對一個站內帳號明示授予的單一角色     |
| 協作者   | 持有該庫協作授權的帳號                     |
| 授權版本 | 識別目前授權的修訂，撤回再授予後使用新版本 |

- **Actor**。站內本人、組織成員、具治理資格的管理者及 LINE 觀察者。
- **Resource**。RepositoryID、Owner、地址、狀態、空間與外部群組綁定。

## 操作、流程與授權

- **Behavior**。明確建庫、綁定、查閱、修改地址及讀取統計。
- **Workflow**。按 Owner 建庫後，視用途建立聊天室綁定。讀取與編輯皆依當前庫狀態。
- **Authorization**。探索、詳情、內容寫入和管理分別判定，綁定另核對聊天室核准。

### 操作與責任邊界

建立工作庫須執行明確的建立操作並核對管理資格。群組事件保存聊天室觀察，連結由獨立操作提交。探索摘要、讀取詳情及內容寫入各有資格判定。

[領域規則](#領域規則) · [聊天室連結授權](authorization.md#聊天室連結授權) · [探索摘要](explore.md)

### 協作治理

由個人庫擁有者或組織庫的現任 Owner 管理。組織 Owner 須仍有有效的組織成員資格。組織成員、Team 指派、LINE 群員與庫角色本身均不產生協作治理資格。所有操作限啟用庫，身分未驗證回 `401`，無治理資格、庫停用或庫不存在均回 `404`。

| 操作     | 狀態與政策                                                                                                 | 交易結果                                                           |
| -------- | ---------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| 授予     | 目標為其他有效站內帳號，且目前無授權。個人庫限 Write，組織庫允許 Read、Triage、Moderate、Write、Maintain。 | 建立單一授權與工作庫查詢候選，同時提交稽核。                       |
| 查詢     | 每頁重驗 Owner。在庫範圍內讀取明示授權，僅回傳帳號 ID、角色與版本。                                        | 唯讀，頁碼游標繫結庫與查詢者。                                     |
| 變更角色 | 目標帳號須仍有效，授權須存在，版本相符。角色限制與授予相同。                                               | 更新角色及版本並寫稽核。                                           |
| 撤回     | 授權須存在且版本相符，停用的目標帳號也可撤回。                                                             | 刪除授權並寫稽核。各讀寫入口重新查驗庫權，舊候選索引無法恢復存取。 |

擁有權由 User 或 Organization 持有。協作授權可以給任何符合上述條件的站內帳號，直接生效且只涵蓋該庫。成員資格與 Ownership 維持各自的生命週期。既有組織庫 Admin 仍按原角色處理聊天室綁定等既有操作，現任 Owner 可降級或撤回該筆授權。若要開放新的 Admin 委派或接受邀請流程，須另定義其治理政策。

在 MINI App 的儲存庫總覽選擇「管理協作者」，取得授權名單後即可管理。授予時使用對方提供的站內帳號 ID，使用者可在「個人設定」查看自己的 ID。介面採用服務端回傳的授權版本，回應遺失時沿用原請求 ID，遇到版本衝突時重新整理名單。後端獨立重驗所有資格。[HTTP 契約](../../api/contract/repository/repositories.yaml) · [GitHub 協作者治理參考](https://docs.github.com/en/rest/collaborators/collaborators)

## 業務規則、狀態與例外

- **Business Rules**。群組觀察不建立工作庫，洞察只計入以該庫為初始來源的專案。
- **State**。庫啟用狀態與群組觀察、綁定狀態各自保存。
- **Lifecycle**。工作庫依明確操作建立，後續可變更地址、庫內空間和聊天室關係。
- **Exception**。非啟用、不符資格及過期版本依契約處理，統計查詢錯誤獨立呈現。

### 領域規則

成員可讀取所屬儲存庫的事項狀態、討論、里程碑與相容專案數。此數量只計入以該庫為初始來源（`defaultRepositoryId`）的專案；後來才連結此庫的跨庫專案不計入。Project 由個人或組織擁有，這項統計不表示 Repository 擁有 Project。

只有明確的建庫指令會建立 Repository，並依已驗證的管理資格設定指定的 User 或 Organization 為 Owner。LINE 群組事件只提供聊天室觀察；資源與聊天室的連結由獨立的綁定操作提交。[資源關係](model/resource_model.md#資源關係圖) · [建庫與綁定交易](../../backend/internal/business/repository/internal/adapter/firestore/governance.go)

#### 地址

地址是 Repository 擁有的可選 Value Object，由 ISO 兩碼國家代碼、郵遞區號及地址行組成。成員僅能修改當下有權存取且仍啟用的儲存庫；寫入須帶目前版本，Firestore 交易再次核對儲存庫身分、擁有者、狀態與版本，過期寫入回 409 且不改變資料。OpenAPI 是傳輸契約，Go 是驗證與狀態轉移的權威，前端只使用產生的 API client 編輯及呈現。

#### Wiki 頁面與修訂

頁面、修訂及併發規則見 [Wiki 設計](wiki.md)。

#### 洞察統計的讀取範圍

| 項目                    | 規則                                                                |
| ----------------------- | ------------------------------------------------------------------- |
| Actor／Resource／Action | Session／Bearer 核驗本人，讀取所屬儲存庫的完整統計                  |
| Context／Authority      | 啟用儲存庫及其 Owner 範圍資格；只可讀取有權範圍                     |
| Policy／Decision        | 統計完整集合，不以單頁筆數作總數；沿用各功能自己的狀態              |
| Result                  | 真實數量與觀察時間；讀取失敗顯示錯誤，不偽裝為 0 或沿用過期成功數字 |
| 併發／一致性            | 即時查詢，無快取或背景工作；不提供跨請求統計快照保證                |
| Event／Audit            | 唯讀，不建立額外寫入或外部通知                                      |

[統計查詢](../../backend/internal/business/repository/internal/adapter/firestore/statistics.go)

[Repository 實作](../../backend/internal/business/repository/)

探索相關的狀態轉換與事件見 [Explore 可見性提案](explore.md#探索可見性提案)及[主題與可見性異動提案](explore.md#探索可見性與主題異動提案)。

## 資料、事件與一致性

- **Data**。Repository 文件與群組綁定分開，各域資源依庫識別保有自己的資料。
- **Event**。群組事件是外部觀察，綁定與變更經明確操作產生結果。
- **Consistency**。交易重查庫身分、Owner、狀態與版本，統計沒有跨請求快照保證。

Issue 與 Discussion 的編號配置共用 Repository 的建立收據。收據鍵的範圍是儲存庫、操作者與冪等鍵，相同鍵重用於另一種編號資源會衝突。整合時保留既有收據的識別與結果。[收據實作](../../backend/internal/business/repository/internal/adapter/firestore/numbering.go) · [公開 HTTP 回歸](../../backend/internal/bootstrap/repository_test.go)

Repository 在同一交易讀取庫和現任 Owner，透過 Organization 與 Identity 各自提供的交易讀取確認組織資格及帳號狀態。Repository 只寫自己的授權、候選索引與 `collaborationAudits`。撤回時保留共用候選索引，因為聊天室觀察也使用該索引。候選結果仍逐庫驗權。

每筆成功異動記錄操作者、目標帳號、動作、前後角色、授權版本、請求 ID 與提交時間。稽核同時作為收據，鍵限制在同一庫與操作者。現任 Owner 使用同鍵同內容可重取 `204`，相同鍵搭配不同內容或不符狀態與版本回 `409`。先重驗庫狀態及 Owner，再查歷史收據。撤回後重送成功收據不會改寫之後重新授予的版本。讀取名單與拒絕的操作不寫稽核。[交易實作](../../backend/internal/business/repository/internal/adapter/firestore/collaboration_governance.go) · [HTTP 與 Firestore 驗收](../../backend/internal/bootstrap/repository_collaboration_test.go)

## 介面、依賴與時序

- **Interface**。庫、空間、統計與 LINE 群組和工程入口見清冊。
- **Sequence**。先解析 Owner 或群組 → 核對當前庫權 → 讀取或交易提交 → 回傳結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["Repository"]
  n2["Membership"]
  n3["Issue"]
  n4["Object"]
  n5["Discussion"]
  n6["Milestone"]
  n7["Project"]
  n8["Authorization"]
  n9["Journal"]
  n10["Organization"]
  n0 -->|"個人 Owner 的站內識別"| n1
  n2 -->|"目前成員資格"| n1
  n1 -->|"庫權與庫範圍"| n3
  n1 -->|"庫權與庫範圍"| n4
  n3 -->|"RepositoryIssueCounts 庫內問題統計"| n1
  n5 -->|"CountRepositoryDiscussions 討論數"| n1
  n6 -->|"CountRepositoryMilestones 里程碑數"| n1
  n7 -->|"CountRepositoryProjects 關聯專案數"| n1
  n8 -->|"ConsumeBinding 驗證並使用聊天室綁定同意"| n1
  n1 -->|"CanReadOwned 來源庫讀取資格"| n7
  n1 -->|"主庫存取資格與 Space 名稱"| n9
  n10 -->|"正式 Owner 與組織可見性"| n1
```

| 提供方        | 使用方     | 交換的資料或決策                        |
| ------------- | ---------- | --------------------------------------- |
| Identity      | Repository | 個人 Owner 的站內識別                   |
| Membership    | Repository | 目前成員資格                            |
| Repository    | Issue      | 庫權與庫範圍                            |
| Repository    | Object     | 庫權與庫範圍                            |
| Issue         | Repository | RepositoryIssueCounts 庫內問題統計      |
| Discussion    | Repository | CountRepositoryDiscussions 討論數       |
| Milestone     | Repository | CountRepositoryMilestones 里程碑數      |
| Project       | Repository | CountRepositoryProjects 關聯專案數      |
| Authorization | Repository | ConsumeBinding 驗證並使用聊天室綁定同意 |
| Repository    | Project    | CanReadOwned 來源庫讀取資格             |
| Repository    | Journal    | 主庫存取資格與 Space 名稱               |
| Organization  | Repository | 正式 Owner 與組織可見性                 |

[領域實作](../../backend/internal/business/repository/) · [消費端介面](../../backend/internal/business/repository/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/repository/repositories.yaml) · [實作與測試](../../backend/internal/business/repository/internal/adapter/firestore/)

### 操作與呼叫端清冊

這些能力鍵對應儲存庫、庫內空間與統計。Journal 與 Project 的來源選擇也呼叫儲存庫的清單或詳情。標籤、里程碑與 Wiki 的操作由對應領域文件索引。群組觀察及「我的工程」見 `lineDispatch` 的 `repository`。

能力鍵為 `repository`、`repository.spaces`、`repository.statistics`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                    | 契約                                                          | 傳輸介面                                                                                      | 業務規則或用例                                                                                     |
| ----------------------- | ------------------------------------------------------------- | --------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `repository`            | [請求與回應](../../api/contract/repository/repositories.yaml) | [入口](../../backend/internal/business/repository/internal/adapter/http/routes.go)            | [核心](../../backend/internal/business/repository/internal/domain/entity/repository.go)            |
| `repository.spaces`     | [請求與回應](../../api/contract/repository/spaces.yaml)       | [入口](../../backend/internal/business/repository/internal/adapter/http/space/routes.go)      | [核心](../../backend/internal/business/repository/internal/domain/entity/space/space.go)           |
| `repository.statistics` | [請求與回應](../../api/contract/repository/statistics.yaml)   | [入口](../../backend/internal/business/repository/internal/adapter/http/statistics/routes.go) | [核心](../../backend/internal/business/repository/internal/domain/entity/statistics/statistics.go) |

## 驗收案例與待決事項

核對未啟用拒絕、授權範圍分頁、地址版本及綁定資格。[Repository 用例測試](../../backend/internal/business/repository/internal/application/repository_test.go)

### 規則驗收對照

| 情境             | 預期結果                                                     | 證據或完成條件                                                                                                                                                                                                           |
| ---------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 地址併發         | 有權者更新地址，過期版本拒絕。重送或拒絕後可核對持久化結果。 | [測試原始碼](../../backend/internal/business/repository/internal/adapter/firestore/store_test.go)中的 `TestUpdateAddressPersistsOnceAndRejectsStaleVersion`                                                              |
| 觀察、綁定與撤權 | 群組觀察維持與 Owner 不同的生命週期。寫入重查目前組織資格。  | [測試原始碼](../../backend/internal/business/repository/internal/adapter/firestore/store_test.go)中的 `TestGroupObservationSeparatesOwnerAndBindingLifecycle`、`TestRepositoryWritesUseCurrentOrganizationQualification` |
| 空間與範圍       | 建立收據與分頁受庫範圍約束。                                 | [測試原始碼](../../backend/internal/business/repository/internal/adapter/firestore/space/store_test.go)中的 `TestEmulatorSpaceReceiptsScopeAndPagination`                                                                |
