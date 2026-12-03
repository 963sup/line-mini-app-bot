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

| 操作     | 狀態與政策                                                                               | 交易結果                                                           |
| -------- | ---------------------------------------------------------------------------------------- | ------------------------------------------------------------------ |
| 授予     | 組織成員的直接授予須確認當前會員資格。外部人與個人庫對象先接受具名邀請。個人庫限 Write。 | 直接授予或接受邀請的交易建立授權及查詢候選，同時提交稽核。         |
| 查詢     | 每頁重驗 Owner。在庫範圍內讀取明示授權，僅回傳帳號 ID、角色與版本。                      | 唯讀，頁碼游標繫結庫與查詢者。                                     |
| 變更角色 | 目標帳號須仍有效，授權須存在，版本相符。角色限制與授予相同。                             | 更新角色及版本並寫稽核。                                           |
| 撤回     | 授權須存在且版本相符，停用的目標帳號也可撤回。                                           | 刪除授權並寫稽核。各讀寫入口重新查驗庫權，舊候選索引無法恢復存取。 |

組織 Owner 可依庫查詢外部協作者。查詢在同一交易讀取有效直接授權、帳戶狀態及當前組織資格。加入或退出組織後，下一次查詢依獨立存在的有效直接授權重新分類。目標的 Admin 治理依 [D05](authorization.md#d05) 與 [D07](#d07)。

在 MINI App 的儲存庫總覽選擇「管理協作者」。組織成員使用站內帳號 ID 接受直接授予。邀請外部人員或個人庫協作者時，輸入對方的公開帳號名稱與角色，由該帳號接受邀請碼。授權變更採用服務端版本；回應遺失時沿用原請求 ID，版本衝突時重新整理。 [HTTP 契約](../../api/contract/repository/repositories.yaml) · [具名邀請契約](../../api/contract/organization/membership.yaml) · [GitHub 協作者治理參考](https://docs.github.com/en/rest/collaborators/collaborators)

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

儲存庫空間的本機 HTTP 與 Firestore Emulator 驗收已涵蓋六級角色及無角色。列表與單筆讀取驗證跨庫隔離。建立成功寫入一份空間及收據，授權有效時重送回原結果。跨庫建立、寫權不足及撤權後重送均維持原資料。[Repository Space 驗收紀錄](../workflows/authorization_acceptance.md#repository-space-http-與交易證據)

### 規則驗收對照

| 情境             | 預期結果                                                     | 證據或完成條件                                                                                                                                                                                                           |
| ---------------- | ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 地址併發         | 有權者更新地址，過期版本拒絕。重送或拒絕後可核對持久化結果。 | [測試原始碼](../../backend/internal/business/repository/internal/adapter/firestore/store_test.go)中的 `TestUpdateAddressPersistsOnceAndRejectsStaleVersion`                                                              |
| 觀察、綁定與撤權 | 群組觀察維持與 Owner 不同的生命週期。寫入重查目前組織資格。  | [測試原始碼](../../backend/internal/business/repository/internal/adapter/firestore/store_test.go)中的 `TestGroupObservationSeparatesOwnerAndBindingLifecycle`、`TestRepositoryWritesUseCurrentOrganizationQualification` |
| 空間與範圍       | 建立收據與分頁受庫範圍約束。                                 | [測試原始碼](../../backend/internal/business/repository/internal/adapter/firestore/space/store_test.go)中的 `TestEmulatorSpaceReceiptsScopeAndPagination`                                                                |

## 第二階段目標：儲存庫身分與治理

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

治理動作以伺服器時間、目前角色、企業政策及資源版本判定。移轉、封存、刪除與還原共用同一生命週期版本，任兩個互斥命令最多一個成功。內容領域在讀寫、事件重送與索引回應前均透過 Repository 查當前狀態。

目標由具 ManageRepositoryAccess 的 Admin 管理組織庫個人或團隊角色，企業／組織政策可限制外部人員與高權委派；個人庫仍由本人管理。權限集合與正式 Owner 分離。角色治理可授 Admin，但不能用 grant 指定或移轉正式 Owner。Access 頁分列直接授予、父隊繼承及組織基礎權限；變更前持有的其他來源需在結果中可見。組織外部協作者清單只供該組織 Owner 查詢。統計舊欄位保留「以本庫為初始來源」的選擇條件，輸出時仍套用 Project 當下的可見範圍；不得為維持歷史數字而洩漏已撤權專案。

### D01

**儲存庫所有權**　Owner 在建立時選名，Repository 以 channel、typed owner、正規化 slug 保留唯一名稱（小寫 ASCII 英數及單一連字號分段，1–63 字元，別名亦占用名稱）。建庫交易同時寫 ID 對照與收據。儲存庫 ID 用於穩定識別，名稱衝突會拒絕建立。

**等價轉譯。** GitHub 以個人或組織命名空間定位庫。採相同歸屬，另加 channel 隔離和不可變 ID，避免同名工程或群組改名造成資料搬家。slug 限制屬本服務的可攜 URL 格式；Owner 名稱保留鍵與 ID 分開。

已接線的 `PUT /api/v1/repositories/{id}` 要求明示 slug，MINI App 以同一正式契約提交。名稱衝突回 `409 repository_slug_taken`，這次請求可修改後再送。未知結果沿用同一 ID 與原內容重送。 `GET /api/v1/owners/{ownerType}/{ownerKey}/repositories/{slug}` 以現行讀權解析，ownerKey 使用對應種類的穩定 Owner ID。沒有有效讀權和未找到均回 404。別名寫入由 D12 交付。[GitHub 產品參照](https://docs.github.com/en/repositories/creating-and-managing-repositories/transferring-a-repository)

### D04

**儲存庫可見性**　Owner 在設定頁預覽將開放的內容、受眾及受保護資料，再依版本選 private、internal 或 public。新庫預設 private。public 的庫名稱、簡介及啟用的 Issue、Discussion、Label、Milestone、Wiki 可由匿名訪客直接讀取；已驗證且在該庫可見受眾內的帳號可執行 Read 的參與動作；封存、停用功能與其他具名限制仍優先，訪客永遠只讀。internal 只供企業旗下組織庫選擇，向同一企業任一有效組織的有效成員提供相同的內容讀權。僅有企業管理職、外部協作者或 LINE 群員資格不構成這條讀權。private 僅接受有效的擁有權或資源授權。明示庫角色可獨立授予合格帳號，企業或組織政策可限制可選類型。

**直接對齊／合理調整。** GitHub 的可見性決定讀者與庫內容，僅列目錄不能取代 public。三態用於協作內容；同庫的外勤位置、個資、綁定及其他受保護來源另驗。變更可見性限正式 Owner，因一次操作會改變整個工程內容的受眾。

`PATCH R/visibility`。`GET R/overview` 與 GET R 分開投影。[GitHub 產品參照](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/managing-repository-settings/setting-repository-visibility)

可見性擴大的是協作內容的讀者集合。正文、留言與 Wiki 可能含人工輸入的現場資訊，發布確認須涵蓋既有內容與未來新增內容。出勤、日誌、工程物件、地址定位、群聊、邀請、成員名冊、操作者私有識別及專案驗收各有身分與目的限制，公開庫不得從詳情、引用、計數、差異或索引推導這些資料。對外作者只提供可公開的署名。產品須在一般瀏覽器提供公開唯讀入口，LINE 登入只用於需身分的動作。匿名訪客沒有 Read 角色的 OpenIssue 等寫入能力。

把 public 改為 private 必須立即在直連、清單、搜尋、續頁與快取讀取時套用新範圍；已取得的外部副本無法追回，確認介面須說明。internal 庫的組織脫離企業時有效可見性即變 private，重新掛接不自動擴權。可見性必須由有效的正式欄位決定。缺值或未知值的文件拒絕讀取，並阻擋正式發布。驗收以匿名、同企業其他組織成員、跨企業成員、僅有外部單庫角色、已撤權者分別檢查同一 Issue 與同庫出勤紀錄。[GitHub Repository 可見性](https://docs.github.com/en/repositories/creating-and-managing-repositories/about-repositories#about-repository-visibility) · [企業角色範圍](https://docs.github.com/en/enterprise-cloud@latest/admin/managing-accounts-and-repositories/managing-roles-in-your-enterprise/abilities-of-roles)

### D07

**團隊儲存庫**　具庫存取治理權者在 Access 對同組織有效 Team 設定或撤除具名角色。Repository 擁有 (repo,team) grant，Team 提供祖先鏈，Membership 提供有效團隊成員資格。團隊設定用反向查詢顯示庫與直接／繼承來源。

**直接對齊／合理調整。** 以 repo/team 關係授權而非複製所有成員的 grant。維護者可移除本隊直接庫授權，不能從子隊撤掉祖先 grant；新增或提高權限仍由庫 Admin。每次退出都要列出剩餘有效來源。

`PUT／DELETE R/team-grants/{teamId}`。`GET team/repositories`。[GitHub 產品參照](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/managing-team-access-to-an-organization-repository)

### D08

**外部協作者**　外部協作者是組織庫的有效直接授權者且非該組織成員。新授予先產生指定對象的庫邀請，沿用 Membership 的驗身與到期規則。接受交易重查庫、邀請人與目的政策，再由 Repository 建 grant；接受前沒有這筆 grant。個人庫同樣要求其他帳號接受具名邀請，僅可授 Write。組織成員的直接庫授予可直接生效。撤銷、離職及重新入會均分別核對獨立關係。

**直接對齊。** 外部協作者以組織為判別範圍，在另一組織有 membership 不影響本組織分類。採指定對象接受邀請，不以知道他人的 LINE 身分或帳號 ID 替對方加入。

具現行儲存庫 Admin 權限的操作者可授予、調整及撤除組織庫的直接角色。外部邀請接受時，同一交易重驗邀請者帳戶、組織 Owner 治理版本及發出邀請所依賴的授權版本。直接授權降級後再升回、父隊關係解除後再掛接、組織基礎權限撤回後再授予，都需要重新發出邀請。協作者清單在交付時重驗目前身分、管理權及回傳頁面。[交易及 API 驗證](../../backend/internal/bootstrap/repository_collaboration_test.go) · [繼承與基礎授權驗證](../../backend/internal/bootstrap/repository_team_grants_test.go)

組織內成員沿用 R/collaborations。外部人的新增操作回 pending invitation，舊立即授權命令在新制範圍拒絕並指向邀請入口，不以 204 假稱已開權。`GET org/outside-collaborators` 按庫分頁。[GitHub 產品參照](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-outside-collaborators/adding-outside-collaborators-to-repositories-in-your-organization)

### D12

**儲存庫生命週期**　啟用與封存是可逆的工作狀態；刪除是獨立命令。正式 Owner 可在 Danger Zone 重新確認庫全名並提交讀到的版本。GitHub 可讓組織庫 Admin 依組織政策刪庫；本產品對改變資產所有權、對外揭露及刪除採固定 Owner 保留政策，避免可經基礎或團隊 grant 取得的 Admin 刪除整個工程。此限制不妨礙 Admin 管理協作者。下表為目標轉換。 改名入口為 `PATCH /api/v1/repositories/{id}/name`。它接收新名稱、slug 與目前版次，同交易保留舊別名並記錄改名。原操作者以同版次、同內容重送可讀回本次已提交結果。

**直接對齊／合理調整。** 封存、刪除、還原、永久清除分流；只封存後才能刪除會多造一次無業務效果的狀態切換。還原不重新接通 LINE 或恢復人員 grant，因為資料復原不能代表人員仍服務於原工程。

| 命令       | 條件及交易結果                                                                                                                             | 使用者可觀察結果                                                                                                                                                                                                              |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 改名       | active，庫 Admin，目的名稱可用；原子更新名稱及別名，ID 與號碼不變                                                                          | 舊連結重驗目前讀權後導至新位置。                                                                                                                                                                                              |
| 移轉       | active、同一 channel，目的 Owner 可建庫且在到期前接受，提交時重驗雙方、名稱及政策。internal 只允許同企業內組織間移轉。                     | 保留庫 ID、內容、相容的直接庫授權及可見性。來源成員基礎與團隊 grant 失效，目的基礎權限立即套用；轉入個人庫僅保留有效且原具 Write 動作的直接人員為 Write；只有 Read／Triage／Moderate 者撤除，禁止隱式升權。預覽逐項列出變化。 |
| 封存／解除 | active ↔ archived，Owner 及庫 Admin 在政策允許時可操作                                                                                     | 內容、設定、角色、背景寫入及新反應均唯讀；顯示封存原因與標記。有現行讀權仍可瀏覽歷史。                                                                                                                                        |
| 刪除       | active 或 archived → deleted；Owner 確認。遞增世代，撤銷外部綁定與授權，保存 deletedAt、restoreUntil、刪除前狀態及來源 OwnerID             | 立即從全部讀寫與索引消失。原 Owner 的「已刪除」清單顯示還原期限，其他人不能列舉。                                                                                                                                             |
| 還原       | 原個人 Owner 或原組織的現任 Owner。以伺服器時間判斷 now < restoreUntil，確認 ID、名稱可用及當前政策。                                      | 恢復同一 ID、內容、編號、先前 active／archived 狀態。以 private 恢復；個人、團隊 grant 與 LINE 綁定須重新授予，通知須由本人重新訂閱。新庫占名時要求新名稱，不能覆蓋。                                                         |
| 到期清除   | now ≥ restoreUntil 即不可還原；清除工作以 (repoID,deletionGeneration) 為鍵，逐範圍清除內容、修訂、附件、投影與索引。保全令優先於實體清除。 | 逾期不因排程延遲重新可讀。部分清除可續作；保留最小防重識別與獨立稽核到各自期限，不保留可還原的業務正文。                                                                                                                      |

刪除立即釋放當前名稱及別名，ID 與世代的刪除紀錄另存；舊路徑若已被重新占用，不可代替 ID 還原舊庫。還原時只重新註冊仍可使用的名稱，不覆蓋任何後來的名稱綁定。已封存或刪除的庫若有成員資格撤回或企業政策收緊，讀取限制立即生效；禁止一般設定寫入不得阻礙撤權。還原 private 後仍套用當下的有效組織基礎權，須在預覽列出讀者來源。

產品還原窗口採 GitHub 文件的 **90 日**，由刪除當時固定的 UTC 截止時間決定。取消移轉、拒絕或逾期不改歸屬。目的為個人時採 GitHub 一日接受窗口，組織亦採同一窗口以處理兩端治理確認。原個人 Owner 只有在目的方確認其直接協作資格後取得相容角色，原組織的所有人不隨庫取得個人 grant。與 GitHub 相比，工程聊天室代表權與個資揭露同意須重新取得；若原可見性超出目的政策，移轉前須由來源方先縮小到合規範圍。還原不自動重放外部權限，以避免刪除期間已變更的人員／群組資格重新生效。本產品沒有 fork network、release attachments 或 Git refs。測試還原於截止前、恰好截止、重送、保全及清除與還原競爭，並驗證已還原的庫不會被舊工作刪除。[封存](https://docs.github.com/en/repositories/archiving-a-github-repository/archiving-repositories) · [刪除](https://docs.github.com/en/repositories/creating-and-managing-repositories/deleting-a-repository) · [還原](https://docs.github.com/en/repositories/creating-and-managing-repositories/restoring-a-deleted-repository) · [移轉](https://docs.github.com/en/repositories/creating-and-managing-repositories/transferring-a-repository)

現行封存操作採 `PUT /api/v1/repositories/{id}/archive`。具治理權者在儲存庫總覽輸入顯示的完整名稱（Owner ID／slug）、封存原因與目前版本後提交；解除時留空原因。封存狀態在現行授權集合上只保留讀取與封存治理，因此撤權後的私有內容也會立即隱藏。封存、解除與版本化收據同一交易提交，相同操作者的同版重送可取得原結果。[公開契約](../../api/contract/repository/repositories.yaml) · [驗收](../../backend/internal/bootstrap/repository_visibility_test.go)

刪除命令需要完整名稱及版次。交易釋出目前名稱、移除個人和團隊直接授權並解除 LINE 綁定，仍保存原有內容與編號。現任正式 Owner 可查看 90 日內可還原的庫，提交目標網址名稱後恢復原 ID 與工作狀態。新庫已占用舊名稱時需指定其他名稱。舊名稱仍可用時，改用新名稱還原會建立舊網址別名。刪除、還原與封存操作的組織治理稽核顯示前後狀態。[交易驗證](../../backend/internal/business/repository/internal/adapter/firestore/deletion_test.go) · [HTTP 與 Chromium 驗證](../../backend/internal/bootstrap/repository_recovery_test.go)

契約沿用名稱更新與 transfers 子資源，另給 archive、DELETE R、Owner 範圍內 deleted-repositories 清單及 restore 操作。清除由生命週期驅動，不向一般使用者公開 purge 命令。

### D22

**儲存庫設定**　依設定分區提交版本：地址沿用 Maintain，Maintain 或 Admin 可改簡介、主題與 Discussion／Wiki 開關，庫 Admin 可管理 Issues 開關與改名。正式 Owner 管可見性、歸屬及刪除。關閉功能保留資料，列表、直連、搜尋、通知及寫入一同停用；Issues 關閉亦隱藏其留言及關係，不改寫 Project 的來源參照。復開沿用原 ID。

**合理調整。** 沿用功能開關與危險操作分區。工程地址為受保護的現場資料，沿用 Maintain 動作；公開不連帶公開地址。停用功能保留歷史以便原位重啟。

`PATCH R/settings` 僅處理本庫一般資訊及功能旗標。危險操作走生命週期命令。[GitHub 產品參照](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization)

### D50

**洞察**　統計是庫的讀取組合。「所有開啟」含所有目前開啟的 Issue；「連結專案」按可見且已連結的專案 ID 去重。回應標觀察時間，各來源失敗顯示不可用。

**合理調整。** GitHub Pulse 取自該庫的協作活動。本產品用工作事項、里程碑與專案計數，排除 commit／PR 與個人出勤。

擴充既有 R/statistics，保留 openIssues、inProgressIssues 與 projects。[GitHub 產品參照](https://docs.github.com/en/repositories/viewing-activity-and-data-for-your-repository/using-pulse-to-view-a-summary-of-repository-activity)
