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

Repository 統計在同一份交易快照中向 Issue、Discussion 及 Project 取得各自的計數；Project 負責選擇擁有者的儲存路徑。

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
  Explore -->|可曝光摘要| Repository
  Collaboration["Issue / Discussion / Object"] -->|庫權與範圍| Repository
  Repository -->|統計| Counts["Issue / Discussion / Project"]
  Project -->|Owner 資格| Organization
  Project -->|來源庫與來源事實| Sources["Repository / Issue / Discussion / Object"]
  Journal -->|作用域及引用| Catalog["Repository / Team / Project / Object"]
  Attendance -->|群組資格觀察| LINE
  Summary -->|排程及外部生成、推送| Providers["Cloud Tasks / 模型 / LINE"]
  Weather -->|查預報| WeatherSource["氣象資料"]
```

HTTP 與 LINE 入口在啟動時接線。Group HTTP 與 Journal 的群組目錄使用 GroupCatalog；Team 與 Repository 的 LINE observer 共用已驗簽的群組事件，各自保存聊天室觀察；由具名綁定操作提交資源連結。Organization 的建立對話可呼叫 Enterprise 的交易內開通能力。Repository 統計、Project 來源讀取則由 bootstrap 注入各自擁有者的交易函式，維持同一份快照。[啟動接線](../../backend/internal/bootstrap/server.go) · [Project](../../backend/internal/bootstrap/project.go) · [Repository](../../backend/internal/bootstrap/repository.go)

前端的身分與資源範圍切換見[MINI App 前端架構](frontend.md)。

## 業務套件的實際匯入

在 backend 以 Go list 的 ImportPath 與 Imports 核對正式套件，依 internal/business 下首層目錄彙總直接匯入。一條邊代表至少一個來源套件匯入目標業務目錄中的套件。執行期透過 bootstrap 注入的協作另見 [Context Map](#context-map)。

```mermaid
flowchart LR
  discussion --> repository & label
  issue --> repository & label
  label --> repository
  milestone --> repository & issue
  wiki --> repository
  repository --> issue & authorization & identity
  authorization --> identity
  membership --> enterprise & organization & sharedHTTP & identity
  enterprise --> organization & sharedHTTP & identity
  organization --> membership & enterprise & sharedHTTP & identity
  team --> authorization & membership & enterprise & organization & sharedHTTP & identity
  sharedHTTP["business/internal HTTP 回應"] --> enterprise & organization
  journal --> repository & project & team
  object --> repository
  project --> repository & object & identity & authorization
  explore --> repository
  attendance
  identity
  summary
  weather
```

雙向箭頭可以來自不同套件，例如 Issue 使用庫範圍與 Label 分類值，Repository 統計使用 Issue 的計數結果。套件層的編譯依賴仍須無環。

庫內 Label、Milestone 與 Wiki 的讀取 Port 取得 `ContentScope{ID, OwnerID}`。Repository 在目前讀者的正常存取路徑建立這份投影。內容寫入會在自己的交易重新讀取庫與會員資格。Issue、Discussion 驗證分類時只交出同一筆交易、Repository ID 及引用 ID；各自保存工作項目或討論的關聯。[Repository 查詢](../../backend/internal/business/repository/application/repository.go) · [組裝與交易讀者](../../backend/internal/bootstrap/repository.go)

## 邊界檢查

[邊界測試](../../backend/tests/architecture/dependency_test.go)掃描整個 `backend/` 的 Go 生產程式碼（含主程式與 CLI），依領域擁有者與 Domain／Application 依賴方向判定同領域核心套件；跨領域例外以該目錄下的套件路徑登錄。[回歸測試](../../backend/tests/architecture/dependency_regression_test.go)在暫存 Go module 執行同一支掃描器，驗證允許與拒絕案例。執行方式見[驗證流程](../workflows/verification.md#後端架構測試)。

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

### 查詢、整合與共用套件

| 模組                                       | 架構定位與資料責任                                                                                      |
| ------------------------------------------ | ------------------------------------------------------------------------------------------------------- |
| Explore                                    | 查詢用例，從 Repository 的可見清單讀取並過濾；可見性與分頁來源由 Repository 提供。                      |
| Summary                                    | 訊息收集、摘要和交付用例，擁有摘要訊息、工作與交付進度；LINE、Cloud Tasks 和模型服務透過 Adapter 接入。 |
| Object                                     | Repository 範圍內的業務資源，擁有物件、範本、歷史與建立收據。Project 透過交易讀取取得來源事實。         |
| Journal                                    | 獨立的日誌用例，擁有日誌項目和收據。透過查詢契約解析 Team、Repository 與 Project 參照。                 |
| Weather                                    | LINE 查詢整合，天氣資料由中央氣象署提供，Adapter 負責查詢與回應格式。                                   |
| Attendance                                 | 出勤與出勤人員資料的所有者。渠道內的出勤人員文件獨立於 Identity 的平台帳號集合。                        |
| `business/internal/adapter/governancehttp` | 供治理 HTTP Handler 共用的解碼、驗證入口與錯誤回應。共用 Firestore 交易工具位於 Platform。              |
