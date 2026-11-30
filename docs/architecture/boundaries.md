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

`platform/authentication` 提供可信 actor。Repository 判定儲存庫所有者，Project 判定個人與組織的專案存取資格。Repository 核心驗證擁有者類型與識別碼，Project 對個人 Owner使用 `platform/line/lineid` 驗證格式。HTTP 處理器經 Session 服務執行建立、讀取、續期與撤銷，Firestore 交易由持久化轉接器負責。[身分與驗證器](identity.md)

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
  Team -->|啟用與資格世代| Membership
  Team -->|管理或指派| Organization
  Team -->|管理或指派| Enterprise
  Repository -->|typed owner 資格| Authorization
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
  membership --> sharedDoc & identity
  enterprise --> organization & sharedDoc & identity
  organization --> membership & enterprise & sharedDoc & identity
  team --> membership & enterprise & organization & sharedDoc & identity
  sharedDoc["business/internal 持久化及交易"] --> enterprise & organization
  journal --> repository & project & team
  object --> repository
  project --> repository & object & identity
  explore --> repository
  attendance
  summary
  weather
```

雙向箭頭可以來自不同套件，例如 Issue 使用庫範圍與 Label 分類值，Repository 統計使用 Issue 的計數結果。套件層的編譯依賴仍須無環。

## 邊界檢查

[邊界測試](../../backend/tests/architecture/dependency_test.go)掃描 `backend/internal/` 的 Go 生產程式碼，依領域擁有者與 Domain／Application 依賴方向判定同領域核心套件；跨領域例外以該目錄下的套件路徑登錄。[回歸測試](../../backend/tests/architecture/dependency_regression_test.go)在暫存 Go module 執行同一支掃描器，驗證允許與拒絕案例。執行方式見[驗證流程](../workflows/verification.md#後端架構測試)。

## 目標模組與資料所有權

業務根目錄為 backend/internal/business。identity、authorization、membership、enterprise、organization、team、repository、project、issue、milestone、label、discussion、wiki 各依需要組織 domain、application、adapter。attendance、explore、journal、object、summary、weather 保留。維持單一部署與既有 Firestore，模組數不決定資料庫或 Bounded Context 數量。

| 寫入權威                                               | 使用者與公開契約                                               |
| ------------------------------------------------------ | -------------------------------------------------------------- |
| [Identity](../design/identity.md) 管帳號與綁定         | HTTP／LINE 驗證結果 → ResolveOrCreate → 平台 UserID            |
| [Authorization](../design/authorization.md) 管決策語意 | Repository → OwnerScope.Allows；依動作查驗當前組織會員或 Owner |
| Membership 管成員、角色及世代                          | Enterprise、Organization、Team 治理命令透過資格契約協作        |
| Repository 管庫歸屬與啟用狀態                          | Project 引用來源；庫內模組使用歸屬事實                         |
| [Milestone](../design/milestone.md) 管目標與歷史       | Issue 引用同庫 ID；進度讀 Issue 提供的統計                     |
| [Label](../design/label.md) 管定義及名稱鍵             | Issue、Discussion 管各自指派                                   |
| [Wiki](../design/wiki.md) 管頁與修訂                   | 以 Repository 存取決策限制所有頁面及歷史                       |

由消費端 application 定義窄 Port，bootstrap 作為 Composition Root 接入 Adapter。授權讀取歸屬事實的 Port 不得回呼需再次授權的命令。查詢組裝可合併計數與里程碑，避免雙向套件 import。Domain 禁止依賴 transport、Firestore、其他模組的 adapter；禁止跨模組直接寫 collection、平行維護會員表或新增全域 domain。交易適配須讓資格與引用驗證參與提交重試。
