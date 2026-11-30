# 依賴方向

箭頭表示來源依賴目標。依賴規則見[架構規範](../standards/architecture.md)。

```mermaid
flowchart LR
  HTTP["HTTP / LINE / Jobs"] --> Adapter
  Adapter --> Application
  Application --> Domain
  Adapter --> DB["Firestore / Cloud APIs"]
  Bootstrap --> HTTP
  Bootstrap --> Adapter
  Bootstrap --> Application
```

## 允許方向

- Domain 以標準庫與同一 bounded context 的純核心為主。跨領域依賴須符合[架構規範](../standards/architecture.md#架構與所有權)的具名契約。既有例外以架構檢查的明列清單為準，例如 Issue 目前使用 Repository 擁有的範圍與標籤型別；新增依賴前先驗證所有權與實際語意。
- Application 可以依賴 Domain，並定義自身需要的 port。
- Adapter 可以依賴 Application／Domain 契約及供應端 SDK。
- Bootstrap 可以依賴所有組裝目標。
- 共用 transport 依賴產生型別與抽象 handler，不反向匯入功能內部。

## 禁止方向

- Domain 匯入 Firestore、HTTP、LINE、OpenTelemetry exporter 或生成路由。
- HTTP handler 自行建立資料庫 client。
- 一個業務 adapter 直接呼叫另一業務 adapter。
- 前端 shared 元件擁有具體業務 API 或授權判斷。
- 為共用而建立沒有明確擁有者的全域 service 或資料模型。

## 技術依賴

Go 模組版本以 `backend/go.mod`／`go.sum` 為準；Node 套件以各 `package.json` 與 `pnpm-lock.yaml` 為準。重要技術包含 Firestore、Cloud Storage、LINE Bot SDK、OpenAPI middleware、OpenAI SDK 與 OpenTelemetry；版本文件不能取代 manifest。

## 變更依賴

有意更新依賴時，必須檢查 changelog、契約相容性、產生碼差異、執行環境與鎖檔。下載成功只證明套件可取得，不證明整合行為正確。

## 業務套件的實際匯入

以下依 S5 生產碼的 Go AST 計算直接匯入。一條邊代表至少一個來源套件匯入目標業務目錄中的套件。執行期透過 bootstrap 注入的協作另見 [Context Map](boundaries.md#context-map)。

```mermaid
flowchart LR
  discussion --> repository
  issue --> repository
  repository --> issue
  enterprise --> organization & sharedDoc
  organization --> membership & enterprise & sharedDoc
  team --> membership & enterprise & organization & sharedDoc
  sharedDoc["business/internal 持久化及交易"] --> enterprise & organization
  journal --> repository & project & team
  object --> repository
  project --> repository & object
  explore --> repository
  attendance
  summary
  weather
```

S4 基準 `f30f1dff` 與 S5 生產碼修改後的 `0617613e` 均有 272 個業務 Go 檔案、21 條跨業務目錄直接依賴。Go 套件可無環編譯。圖中的雙向邊彙總了不同套件，例如 Issue 使用庫範圍與標籤，Repository 統計使用 Issue 計數結果。

| 同範圍的生產碼量測           |    S4 |    S5 |
| ---------------------------- | ----: | ----: |
| Backend Go 行數              | 27134 | 27062 |
| MINI App src 的 TS／TSX 行數 | 24463 | 24463 |
| Backend Go 套件              |   165 |   165 |
| Backend Go 函式與方法宣告    |  1085 |  1084 |

行數計算換行字元；排除 generated、testutil、testdata、Go 測試及 AST 標記為生成的 Go 檔案。跨業務依賴按 `internal/business` 下首層目錄去重。首次 LINE follow 原需讀取個人綁定並寫入綁定、儲存庫與候選索引；現在這三類文件的讀寫均為零。這是程式路徑的文件操作數，實際帳單與延遲未量測。使用者可直接進入個人導覽，需要儲存庫時再明確送出建立表單。
