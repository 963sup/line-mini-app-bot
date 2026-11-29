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

以下是 b224924a 中 backend/internal/business 下 271 個非測試 Go 檔案的直接跨目錄匯入，以業務目錄合併節點。共 145 個有生產碼的套件，其中 96 個只有一個生產檔；檔案數只用於定位，不能據此認定應合併。執行期合作也可能完全透過 bootstrap 注入，參見 [Context Map](boundaries.md#context-map)。

```mermaid
flowchart LR
  discussion --> repository
  issue --> repository
  repository --> issue
  enterprise --> organization & team & sharedDoc
  organization --> membership & enterprise & sharedDoc
  team --> membership & enterprise & organization & sharedDoc
  sharedDoc["business/internal 共用持久化"] --> organization
  journal --> repository & project & team & object
  object --> repository
  project --> repository & team & object
  explore --> repository
  attendance
  summary
  weather
```

此圖的雙向邊表示不同套件在業務層級互相認識。Go 套件本身仍可無環編譯。以 Repository 與 Issue 為例，Issue 使用庫範圍與標籤型別，反向則使用 Issue 的計數結果。基準版 Journal 直接匯入 Object 與 Space 的 Firestore adapter。後續修正已改由 bootstrap 提供兩個交易內名稱查詢；Object 的 Space 指派檢查亦採相同接線。[Journal 快照](../../backend/internal/business/journal/adapter/firestore/store.go) · [架構檢查範圍](../../backend/architecture_test.go)

從基準提交重算時，用 `git ls-tree -r --name-only b224924a -- backend/internal/business` 列出以 .go 結尾且非 _test.go 的檔案；以父目錄計算套件。從該版每檔的 import 中擷取 module/internal/business/ 之後第一個目錄，排除自身，對來源與目標目錄去重。此口徑不包含平台、測試、前端或執行期注入。
