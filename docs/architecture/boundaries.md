# 架構邊界

後端以業務能力為第一層邊界，每個能力可包含 domain、application 與 adapter。邊界用責任與依賴方向判定，不以目錄數量或是否同一程序判定。

## 後端分層

| 層          | 責任                                           | 可依賴的對象與限制                                                                       |
| ----------- | ---------------------------------------------- | ---------------------------------------------------------------------------------------- |
| Domain      | 業務狀態、值、政策與不變條件                   | 標準庫、同領域純核心及明列的跨域契約；排除資料庫、傳輸、監測 SDK 與生成路由。            |
| Application | 協調用例、定義消費端 port 與交易意圖           | 依賴 Domain；持久化及外部服務由注入的 port 提供。                                        |
| Adapter     | 轉譯 DTO、錯誤與外部資料，執行持久化或外部呼叫 | 使用 Application／Domain 契約與供應端 SDK；HTTP handler 所需的資料庫能力由啟動接線提供。 |
| Transport   | 共用 HTTP／LINE 接入                           | 依賴傳輸契約、生成型別與 handler 介面；業務狀態由對應領域管理。                          |
| Bootstrap   | 建立 client、注入依賴、註冊路由與啟停          | 可匯入組裝所需的具體實作；業務判斷留給用例與領域。                                       |

跨域契約遵循[架構與所有權規範](../standards/architecture.md#架構與所有權)；既有套件例外由[邊界檢查](#邊界檢查)驗證。

## 跨領域合作

消費端定義所需的最小介面，由 composition root 注入提供端 adapter。不得匯入另一領域的 Firestore document、HTTP handler 或內部 entity 以繞過公開語意。跨領域 DTO 必須轉譯，避免形成 shared mutable model。

`platform/authentication` 驗證憑證，Identity 將可信外部身分解析為平台 Actor。資源的所有者類型與 ID 由各資源模組提供，Project 與 Repository 共用 Authorization 的資格判定，並保留各自的業務政策。Identity HTTP 處理器經 Session 服務執行建立、讀取、續期與撤銷。[身分與驗證器](identity.md)

Repository、Organization、Team、Enterprise 與 Membership 透過具名查詢或操作契約合作，資源擁有者負責寫入。企業連結組織時，Enterprise 驗證企業擁有者，Organization 在同一筆交易驗證組織擁有者、現有歸屬並保存連結。企業目錄透過 Organization、Team 查詢可見項目，LINE 成員檢查在 Firestore 讀取交易結束後執行。

儲存庫內容寫入與重送會在同一筆交易讀取目前的 Repository、擁有者及組織成員資格，再執行業務操作。Team 啟用如需向 LINE 查驗群組資格，由應用層在交易外查驗，提交時重新確認團隊狀態、管理者及上層組織資格。

Repository 統計在同一份交易快照中向 Issue、Discussion、Milestone 及 Project 取得各自的計數；Project 負責選擇擁有者的儲存路徑。

## 前端邊界

前端以 `business/<capability>` 組織功能。Shell 與 shared UI 不呼叫具體業務 API；Identity 擁有 Session 生命週期；平台 SDK 封裝於 `platform/`。頁面只組合功能，不重新實作授權或業務計算。

## 契約邊界

OpenAPI 定義跨 HTTP 邊界的資料與錯誤。Adapter 可轉換契約型別與領域型別，但 Domain 不依賴產生的傳輸 DTO。資料庫 schema 是 adapter 的保存契約，不是公開 API。

## Context Map

現行單體內，下圖的箭頭由使用方指向提供事實或能力的一方。每條線代表業務合作，Go 原始碼的直接依賴見[業務套件的實際匯入](#業務套件的實際匯入)。不同前端頁面、交易與部署單位均可跨越圖上的一條線。

```mermaid
flowchart LR
  UI["MINI App"] --> Auth["Identity / Session"]
  UI --> HTTP["各域 HTTP 入口"]
  LINE --> Team
  LINE --> Repository
  LINE --> Attendance
  LINE --> Summary
  LINE --> Weather
  Enterprise -->|目錄及連結| Organization
  Enterprise -->|目錄| Team
  Organization -->|導覽與開通| Enterprise
  Organization -->|獨立資格| Membership
  Membership -->|資源狀態與 Owner 版本| Organization
  Membership -->|資源狀態| Enterprise
  Membership -->|上層範圍| Team
  Team -->|啟用與資格世代| Membership
  Team -->|管理或指派| Organization
  Team -->|管理或指派| Enterprise
  Repository -->|typed owner 資格| Authorization
  Project -->|所有者資格| Authorization
  Team -->|聊天室委派同意| Authorization
  Label & Milestone & Wiki -->|庫權| Repository
  Issue & Discussion -->|同交易查驗分類| Label
  Issue -->|同交易查驗里程碑| Milestone
  Milestone -->|依工作狀態計數| Issue
  Repository -->|組織可見性| Organization
  Explore -->|探索 HTTP 查詢| Search
  Search -->|可曝光摘要| Repository
  Collaboration["Issue / Discussion / Object"] -->|庫權與範圍| Repository
  Repository -->|統計| Counts["Issue / Discussion / Milestone / Project"]
  Project -->|Owner 資格| Organization
  Project -->|來源庫與來源事實| Sources["Repository / Issue / Discussion / Object"]
  Journal -->|作用域及引用| Catalog["Repository / Project / Object"]
  Attendance -->|群組資格觀察| LINE
  Summary -->|排程及外部生成、推送| Providers["Cloud Tasks / 模型 / LINE"]
  Weather -->|查預報| WeatherSource["氣象資料"]
```

HTTP 與 LINE 入口在啟動時接線。Group HTTP 使用 Team 的聊天室目錄；Team 與 Repository 的 LINE observer 共用已驗簽的群組事件，各自保存聊天室觀察；由具名綁定操作提交資源連結。Organization 的建立對話可呼叫 Enterprise 的交易內開通能力。Repository 統計、Project 來源讀取則由 bootstrap 注入各自擁有者的交易函式，維持同一份快照。[啟動接線](../../backend/internal/bootstrap/server.go) · [Project](../../backend/internal/bootstrap/project.go) · [Repository](../../backend/internal/bootstrap/repository.go)

前端的身分與資源範圍切換見[MINI App 前端架構](frontend.md)。

## 業務目錄索引

從需求對應到負責決策的目錄，再沿交易契約追到資料擁有者。下表連至實作入口。

| 目錄與入口                                                                           | 先在這裡查                                 | 跨域分工                                                                                |
| ------------------------------------------------------------------------------------ | ------------------------------------------ | --------------------------------------------------------------------------------------- |
| [attendance](../../backend/internal/business/attendance/internal/application/)       | 打卡、請假、更正、出勤審核                 | 渠道內出勤紀錄與審核狀態；出勤 Rich Menu 定義與選單測試在 adapter/line。                |
| [audit](../../backend/internal/business/audit/)                                      | 組織與企業治理稽核查詢、線上查詢期限       | 來源交易保存治理事實，查詢以當前 Owner 資格及企業關聯世代限制可見範圍。                 |
| [authorization](../../backend/internal/business/authorization/internal/domain/)      | 操作者權限、綁定同意、資源操作決策         | 使用 Identity 身分事實；設定人 CLI 在 adapter/cli，Repository 與 Team 消費決策。        |
| [discussion](../../backend/internal/business/discussion/internal/application/)       | 討論串、留言與分類指派                     | Repository 提供存取範圍，Label 提供分類定義；留言由 Discussion 寫入。                   |
| [enterprise](../../backend/internal/business/enterprise/internal/domain/)            | 企業開通、企業角色與企業治理               | Organization 在同一交易保存組織歸屬，Membership 管理資格；開通拒絕由 Enterprise 定義。  |
| [explore](../../backend/internal/business/explore/internal/adapter/http/)            | 探索 HTTP 入口、身分驗證與回應轉譯         | 把查詢交給 Search。                                                                     |
| [identity](../../backend/internal/business/identity/internal/application/)           | 外部身分綁定、平台帳號解析與瀏覽器 Session | 其他領域使用解析後的 UserID。                                                           |
| [internal](../../backend/internal/business/internal/adapter/governancehttp/)         | 治理 HTTP 共用解碼與錯誤回應               | 業務決策與錯誤定義由實際領域擁有；此目錄供 business 內部共用。                          |
| [issue](../../backend/internal/business/issue/internal/application/)                 | 議題狀態、分類及里程碑引用                 | Repository 提供存取範圍；Issue 提供交易內狀態計數。                                     |
| [journal](../../backend/internal/business/journal/internal/application/)             | 日誌項目、建立收據及參照驗證               | 透過來源領域提供的查詢核對參照，再依日誌規則寫入。                                      |
| [label](../../backend/internal/business/label/internal/domain/)                      | 分類定義與名稱唯一性                       | Issue、Discussion 各自保存指派結果。                                                    |
| [membership](../../backend/internal/business/membership/internal/application/)       | 成員資格、世代、邀請及退出                 | 交易內取得 Organization、Enterprise、Team 的資源狀態，再更新資格。                      |
| [milestone](../../backend/internal/business/milestone/internal/application/)         | 里程碑、版本與變更歷史                     | Issue 保存議題歸屬，提供里程碑進度所需計數。                                            |
| [object](../../backend/internal/business/object/internal/application/)               | 物件、範本、數量與歷史                     | 文件辨識入口在 application/document；Repository 提供範圍，Project 讀取物件參照。        |
| [organization](../../backend/internal/business/organization/internal/domain/entity/) | 組織、擁有權移轉與企業歸屬                 | Enterprise 負責開通；Organization 保存組織連結，並提供 Owner 與版本。                   |
| [project](../../backend/internal/business/project/internal/application/)             | 專案、項目及跨資源引用                     | 讀取來源的交易操作由 bootstrap 注入；Project 保存專案項目和引用。                       |
| [repository](../../backend/internal/business/repository/internal/application/)       | 儲存庫歸屬、存取範圍、空間及統計           | Authorization 提供決策；各來源在同一交易提供自己的計數。                                |
| [search](../../backend/internal/business/search/)                                    | 搜尋條件、名稱比對與查詢游標               | 從 Repository 讀取可曝光候選，向 Explore 回傳結果。                                     |
| [summary](../../backend/internal/business/summary/internal/application/)             | 訊息收集、摘要工作與交付進度               | LINE、工作佇列與模型透過各自 adapter 接入；Gemini 與 OpenAI 摘要在 adapter/summarizer。 |
| [team](../../backend/internal/business/team/internal/application/)                   | 團隊啟用、管理範圍、群組連結與指派         | Membership 管資格；交易中核對上層 Organization 或 Enterprise 狀態。                     |
| [weather](../../backend/internal/business/weather/)                                  | 天氣預報資料與呈現                         | CWA adapter 取得預報，HTTP 與 LINE adapter 各自轉譯回應。                               |
| [wiki](../../backend/internal/business/wiki/internal/application/)                   | 知識庫頁面、標題、修訂與歷史               | Repository 提供存取範圍；Wiki 保存頁面與修訂。                                          |

## 業務套件的實際匯入

在 backend 以 Go list 的 ImportPath 與 Imports 核對正式套件，依 internal/business 下首層目錄彙總直接匯入。一條邊代表至少一個來源套件匯入目標業務目錄中的套件。執行期透過 bootstrap 注入的協作另見 [Context Map](#context-map)。修改匯入關係後，從儲存庫根目錄執行 `python3 scripts/check/business_import_graph.py --write` 更新下圖。

```mermaid
flowchart LR
  attendance
  audit --> shared0
  authorization --> identity & shared1
  change --> authorization & identity & repository
  discussion --> authorization & identity & label & repository & shared2 & shared3
  enterprise --> identity & shared0
  explore --> search
  identity
  issue --> authorization & change & identity & label & repository & shared1 & shared2 & shared3
  journal --> authorization & project & shared1
  label --> authorization & repository & shared2
  membership --> identity & shared0
  milestone --> authorization & identity & repository & shared2 & shared3
  object --> authorization & repository & shared1 & shared2
  organization --> authorization & enterprise & membership & shared0
  project --> authorization & enterprise & identity & organization & shared1 & shared2
  repository --> authorization & identity & organization & shared1 & shared2 & shared3
  search --> repository
  summary
  team --> authorization & enterprise & identity & membership & organization & shared0
  weather
  wiki --> authorization & change & identity & repository & shared3
  shared0["business/internal/adapter/governancehttp"]
  shared2["business/internal/creationkey"]
  shared3["business/internal/number"]
  shared1["business/internal/resourceid"]
```

Repository 定義統計所需的 IssueCounts。Issue 在呼叫端的交易內讀取議題，將狀態計數轉成這份投影；bootstrap 將讀取函式注入 Repository。企業開通遭拒由 Enterprise 定義，Organization 的建立對話依此決定回覆，共用 HTTP 轉譯器負責映射為 403。

庫內 Label、Milestone 與 Wiki 的讀取 Port 取得 `ContentScope{ID, OwnerID}`。Repository 在目前讀者的正常存取路徑建立這份投影。內容寫入會在自己的交易重新讀取庫與會員資格。Issue、Discussion 驗證分類時只交出同一筆交易、Repository ID 及引用 ID；各自保存工作項目或討論的關聯。[Repository 查詢](../../backend/internal/business/repository/internal/application/repository.go) · [組裝與交易讀者](../../backend/internal/bootstrap/repository.go)

### Repository 同交易讀取

Repository 與 Project 都經 Team 的 `ActiveOrganizationTeam` 判定團隊是否啟用且隸屬指定組織。Repository 的團隊授權交易再經 Membership 讀取該範圍內的角色。Bootstrap 注入兩個資料所有者的讀取能力，Repository 的寫入 adapter 在同一筆既有交易中呼叫它們。交易與根文件參考屬於整合邊界，授權與寫入共用同一份交易讀取狀態。編號定位也沿用同一筆交易向 Issue 或 Discussion 核對資源歸屬。這兩段接線保留模組各自的資料所有權。 Audit 在同一筆查詢交易向 Repository 取得組織目前擁有的庫，再逐筆核對收據原始歸屬。[接線](../../backend/internal/bootstrap/repository.go) · [團隊授權測試](../../backend/internal/bootstrap/repository_team_grants_test.go) · [跨庫資源測試](../../backend/internal/bootstrap/repository_test.go)

## 邊界檢查

業務模組的公開根套件可以公開自己的 Domain 型別。模組內的 Domain 與 Application 可以引用自己的公開契約，Go 編譯器檢查循環依賴。這兩個方向由通用規則檢查；跨領域公開契約仍需明確登錄。公開根套件、Domain 與 Application 均檢查序列化標籤及基礎設施依賴。 Go 編譯器負責攔截其他模組匯入私有 Adapter 或 Domain；依賴檢查仍負責公開契約、模組內層級與集合所有權。

[邊界測試](../../backend/tests/architecture/dependency_test.go)掃描整個 `backend/` 的 Go 生產程式碼（含主程式與 CLI），依領域擁有者與 Domain／Application 依賴方向判定同領域核心套件；跨領域例外以該目錄下的套件路徑登錄。[回歸測試](../../backend/tests/architecture/dependency_regression_test.go)在暫存 Go module 執行同一支掃描器，驗證允許與拒絕案例。執行方式見[驗證流程](../workflows/verification.md#後端架構測試)。

### 公開契約例外的保留理由

依賴表只登錄實際匯入的套件對。下表依被引用的權威契約整理理由；具體消費套件以[依賴測試](../../backend/tests/architecture/dependency_test.go)為準。其未使用例外檢查會在呼叫者移除後要求清理表項。

| 契約來源               | 維持的語意                                                                                                                                                                         |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Identity、Organization | 帳號及組織的正式識別格式由擁有者驗證。稽核與內容作者使用 Identity 的歸屬投影。                                                                                                     |
| Authorization          | 權限、角色、Owner 範圍及 LINE 綁定操作由授權契約提供，內容操作與組織基礎權限使用同一套角色。                                                                                       |
| Repository             | 內容模組使用公開的資源識別、`ContentScope` 和查無資源錯誤。各模組在自己的交易套用政策並保存自己的資料。                                                                            |
| Label                  | Issue 與 Discussion 共用 Label 的分類識別正規化。                                                                                                                                  |
| Search                 | Explore 的讀取入口直接轉譯 Search 的分頁投影。                                                                                                                                     |
| 共用值                 | `business/internal/number` 提供瀏覽器可精確表示的整數上限，`business/internal/resourceid` 提供儲存庫資源 ID 的格式判斷，`business/internal/creationkey` 驗證資源建立操作的冪等鍵。 |
| 模組內組裝             | Project 的 Repository 查詢 Adapter 把來源資料對應到本模組 Domain 契約；公開的 Project 錯誤仍由 Project 定義。LINE 識別值與平台驗證型別只允許各自登錄的依賴。                       |

## 目標模組與資料所有權

業務根目錄為 backend/internal/business。identity、authorization、membership、enterprise、organization、team、repository、project、issue、milestone、label、discussion、wiki 各依需要組織 domain、application、adapter。attendance、explore、journal、object、summary、weather 保留。維持單一部署與既有 Firestore，模組數不決定資料庫或 Bounded Context 數量。

| 寫入權威                                               | 使用者與公開契約                                                                         |
| ------------------------------------------------------ | ---------------------------------------------------------------------------------------- |
| [Identity](../design/identity.md) 管帳號與綁定         | HTTP／LINE 驗證結果 → ResolveOrCreate → 平台 UserID                                      |
| [Authorization](../design/authorization.md) 管決策語意 | Project、Repository 依操作查驗 Owner 或會員；Team、Repository 在資源交易中消耗聊天室同意 |
| Membership 管成員、角色及世代                          | Enterprise、Organization、Team 治理命令透過資格契約協作                                  |
| Repository 管庫歸屬與啟用狀態                          | Project 引用來源；庫內模組使用歸屬事實                                                   |
| [Milestone](../design/milestone.md) 管目標與歷史       | Issue 引用同庫 ID；進度讀 Issue 提供的統計                                               |
| [Label](../design/label.md) 管定義及名稱鍵             | Issue、Discussion 管各自指派                                                             |
| [Wiki](../design/wiki.md) 管頁與修訂                   | 以 Repository 存取決策限制所有頁面及歷史                                                 |

由消費端 application 定義窄 Port，bootstrap 作為 Composition Root 接入 Adapter。授權讀取歸屬事實的 Port 不得回呼需再次授權的命令。查詢組裝可合併計數與里程碑，避免雙向套件 import。Domain 禁止依賴 transport、Firestore、其他模組的 adapter；禁止跨模組直接寫 collection、平行維護會員表或新增全域 domain。交易適配須讓資格與引用驗證參與提交重試。

### 交易內的事實來源

| 所有者       | 交易契約與消費者                                                                                                                                                                                                        |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Enterprise   | `ResourceScope` 提供 Enterprise 存在與停用狀態，供 Membership、Organization、Team 使用。                                                                                                                                |
| Organization | `ResourceScope` 提供 Organization 狀態，`OwnerRevision` 提供當前 Owner 與版本。Membership 在管理及邀請交易使用這兩類事實，Team 在綁定與歸屬查驗使用組織狀態。既有 `resourceMembershipStates` 文件由 Organization 管理。 |
| Team         | `MembershipParent` 提供 Team 的啟用狀態與上層管理範圍，Membership 在同一筆交易比對上層資格與成員世代。                                                                                                                  |
| Membership   | 擁有資格、世代及邀請狀態。Organization、Enterprise、Team 和 Repository 透過資格查詢或交易操作取得結果。                                                                                                                 |

Bootstrap 注入上述讀取操作。呼叫端傳遞當次 Firestore 交易，讓停用、撤權、Owner 變更和後續寫入在重試時重新核對。

具名交易讀取由資料擁有者提供。Bootstrap 中自行組合的回呼依下列方式維持責任：

| 組裝                              | 責任與交易邊界                                                                                                                                                                                             |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Repository 團隊角色與編號資源定位 | Team 判定組織與啟用狀態，Membership 回傳角色。編號依資源種類分派至 Issue 或 Discussion。Repository 在寫入或定位交易內使用結果。[接線](../../backend/internal/bootstrap/repository.go)                      |
| Project 物件投影與團隊清單        | Object 回傳來源事實，Bootstrap 只轉成 Project 消費的型別。Membership 提供候選團隊，Team 根據組織範圍核對，資格讀取共用呼叫端交易。[接線](../../backend/internal/bootstrap/project.go)                      |
| Audit 授權及儲存庫來源            | Audit 決定組織與企業 Owner 所需的資格，Bootstrap 注入 Identity、Organization、Membership 與 Repository 的讀取。資格、目前歸屬及收據在同一查詢交易內核對。[接線](../../backend/internal/bootstrap/audit.go) |
| Membership 帳號狀態               | Bootstrap 注入 Identity 的帳號狀態讀取。Membership 自行決定哪些交易須確認帳號資格。[接線](../../backend/internal/bootstrap/membership.go)                                                                  |

### 查詢、整合與共用套件

| 模組                                       | 架構定位與資料責任                                                                                      |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------- |
| Explore                                    | 探索 HTTP 入口，驗證請求後呼叫 Search。                                                                 |
| Search                                     | 查詢用例，從 Repository 取得可曝光的候選，按名稱過濾並將游標綁定至使用者與查詢。                        |
| Summary                                    | 訊息收集、摘要和交付用例，擁有摘要訊息、工作與交付進度；LINE、Cloud Tasks 和模型服務透過 Adapter 接入。 |
| Object                                     | Repository 範圍內的業務資源，擁有物件、範本、歷史與建立收據。Project 透過交易讀取取得來源事實。         |
| Journal                                    | 獨立的日誌用例，擁有日誌項目和收據。透過查詢契約解析 Repository、Project 與 Object 參照。               |
| Weather                                    | LINE 查詢整合，天氣資料由中央氣象署提供，Adapter 負責查詢與回應格式。                                   |
| Attendance                                 | 出勤與出勤人員資料的所有者。渠道內的出勤人員文件獨立於 Identity 的平台帳號集合。                        |
| `business/internal/adapter/governancehttp` | 供治理 HTTP Handler 共用的解碼、驗證入口與錯誤回應。共用 Firestore 交易工具位於 Platform。              |
