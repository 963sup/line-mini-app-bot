# 架構邊界

後端以業務能力為第一層邊界，每個能力可包含 domain、application 與 adapter。邊界用責任與依賴方向判定，不以目錄數量或是否同一程序判定。

## 後端分層

| 層          | 責任                                | 不得擁有                       |
| ----------- | ----------------------------------- | ------------------------------ |
| Domain      | 業務狀態、值、政策、不變條件        | HTTP、Firestore、LINE SDK 型別 |
| Application | 用例協調、輸入／輸出 port、交易意圖 | 傳輸格式、供應端細節           |
| Adapter     | DTO、持久化、外部 API、錯誤轉譯     | 跨領域業務規則                 |
| Bootstrap   | client 建立、依賴注入、路由、啟停   | 業務判斷                       |
| Transport   | 共用 HTTP／LINE 接入                | 功能內部狀態                   |

## 跨領域合作

消費端定義所需的最小介面，由 composition root 注入提供端 adapter。不得匯入另一領域的 Firestore document、HTTP handler 或內部 entity 以繞過公開語意。跨領域 DTO 必須轉譯，避免形成 shared mutable model。

`platform/identity` 提供可信 actor。Repository 判定儲存庫所有者，Project 判定個人與組織的專案存取資格，另保留舊群組資料的相容讀取。Repository 核心驗證擁有者類型與識別碼，Project 在既有的 LINE 範圍使用 `platform/line/lineid` 驗證格式。HTTP 處理器經 Session 服務執行建立、讀取、續期與撤銷，Firestore 交易由持久化轉接器負責。[身分、平台與傳輸的套件位置](../standards/backend.md)

Repository、Organization、Team、Enterprise 與 Membership 透過具名查詢或操作契約合作，資源擁有者負責寫入。企業連結組織時，Enterprise 驗證企業擁有者，Organization 在同一筆交易驗證組織擁有者、現有歸屬並保存連結。企業目錄透過 Organization、Team 查詢可見項目，LINE 成員檢查在 Firestore 讀取交易結束後執行。

儲存庫內容寫入與重送會在同一筆交易讀取目前的 Repository、擁有者及組織成員資格，再執行業務操作。Team 啟用如需向 LINE 查驗群組資格，由應用層在交易外查驗，提交時重新確認團隊狀態、管理者及上層組織資格。

Repository 統計在同一份交易快照中向 Issue、Discussion 及 Project 取得各自的計數；Project 負責選擇擁有者的儲存路徑。

## 前端邊界

前端以 `business/<capability>` 組織功能。Shell 與 shared UI 不呼叫具體業務 API；Identity 擁有 Session 生命週期；平台 SDK 封裝於 `platform/`。頁面只組合功能，不重新實作授權或業務計算。

## 契約邊界

OpenAPI 定義跨 HTTP 邊界的資料與錯誤。Adapter 可轉換契約型別與領域型別，但 Domain 不依賴產生的傳輸 DTO。資料庫 schema 是 adapter 的保存契約，不是公開 API。

## 邊界檢查

[邊界測試](../../backend/architecture_test.go)掃描 `backend/internal/` 的 Go 生產程式碼，依領域擁有者與 Domain／Application 依賴方向判定同領域核心套件；跨領域例外以該目錄下的套件路徑登錄。[回歸測試](../../backend/architecture_regression_test.go)在暫存 Go module 執行同一支掃描器，驗證允許與拒絕案例。執行方式見[驗證流程](../workflows/verification.md#後端架構測試)。

審查影響架構邊界的變更時，以下問題可用來定位風險：

1. 規則由哪個 bounded context 擁有？
2. 消費端真正需要的最小能力是什麼？
3. 失敗、期限與一致性由哪一層處理？
4. 是否繞過了授權、版本或交易檢查？

## Context Map

現行單體內，下圖的箭頭由使用方指向提供事實或能力的一方。每條線代表業務合作，Go 的實際匯入另外見[依賴圖](dependencies.md#業務套件的實際匯入)。不同前端頁面、交易與部署單位均可跨越圖上的一條線。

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

HTTP 與 LINE 入口在啟動時接線。Group HTTP 與 Journal 的群組目錄使用 GroupCatalog；Team 的 LINE observer 寫 teams，Repository observer 獨立更新綁定。Organization 的建立對話可呼叫 Enterprise 的交易內開通能力。Repository 統計、Project 來源讀取則由 bootstrap 注入各自擁有者的交易函式，維持同一份快照。[啟動接線](../../backend/internal/bootstrap/server.go) · [Project](../../backend/internal/bootstrap/project.go) · [Repository](../../backend/internal/bootstrap/repository.go)

TeamActions 保存結果未知的原始操作供重試；OrganizationSelection 控制前端所選範圍。這些是介面責任。資料庫權限來自伺服器；可從組織切換器找到哪些候選項目，與已知 ID 能否通過授權，應分開驗收。[團隊操作](../../frontend/miniapp/src/business/team/TeamActions.tsx) · [組織選擇](../../frontend/miniapp/src/business/organization/OrganizationSelection.tsx)
