# 架構總覽

本專案是一個部署於 Cloud Run 的模組化單體。Go 程序同時提供 HTTP API、LINE Webhook、MINI App 靜態檔案與內部工作端點；前端由 Next.js 在映像建置階段輸出靜態內容。

## 系統上下文

```mermaid
flowchart LR
  User["LINE 使用者"] --> LINE["LINE Platform"]
  User --> Web["MINI App"]
  LINE --> App["Go service on Cloud Run"]
  Web --> App
  Tasks["Cloud Tasks / jobs"] --> App
  App --> Firestore
  App --> Storage["Cloud Storage"]
  App --> AI["OpenAI / Gemini"]
  App --> Weather["CWA"]
```

## 容器與執行位置

```mermaid
flowchart LR
  Browser["使用者裝置：靜態 Next.js／React"] -->|HTTPS API| Go["Cloud Run：Go 模組化單體"]
  Go -->|提供頁面及資產| Browser
  Bot["LINE Platform"] -->|簽章 Webhook| Go
  Go -->|讀寫／交易| DB[(Firestore)]
  Go -->|檔案內容| GCS[(Cloud Storage)]
  Go -->|排程工作| Queue[Cloud Tasks]
  Queue -->|OIDC 工作請求| Go
  Go -->|發布已提交的數量異動| Topic[Pub/Sub]
```

OpenAPI 定義跨程序契約；前端與後端各自使用生成型別。Business 擁有用例，Platform 提供身分驗證、儲存及外部服務能力，Bootstrap 在同一程序接線。

Identity 解析使用者帳號，Authorization 裁決 Repository 的讀取、協作與管理資格。Label、Milestone、Wiki 各有獨立的用例與儲存 Adapter，資源歸屬 Repository。組裝與跨域交易見[架構邊界](boundaries.md#目標模組與資料所有權)。

## 執行入口

- `backend/main.go` 啟動服務或具名維運命令。
- `backend/internal/bootstrap/` 建立外部 client、業務模組、路由與生命週期。
- `backend/internal/transport/http/` 提供 HTTP、瀏覽器靜態檔與診斷入口。
- `backend/internal/transport/line/` 接收已驗簽 LINE 事件。
- `frontend/miniapp/` 是 Pages Router 靜態 MINI App。
- 各 HTTP 入口的[契約位置](../standards/api.md#契約與產物)按業務、內部工作與公開診斷區分。

## 主要能力

業務模組依[能力與契約索引](../design/business_capability_model.md)分工。Identity、LINE group、Firestore key、object storage 與 text generation 提供跨功能但有清楚邊界的能力。

## 權威文件

- [架構邊界與依賴方向](boundaries.md)
- [MINI App 前端架構](frontend.md)
- [身分與信任邊界](identity.md)
- [持久化與交易](persistence.md)
- [操作執行與交付](execution.md)
- [整合架構](integration.md)
- [LINE 整合](line.md)
- [部署架構](deployment.md)
- [HTTP 契約入口](../standards/api.md#契約與產物)

目標模組、資料寫入權威及跨域 Port 見[目標業務邊界](boundaries.md#目標模組與資料所有權)。
