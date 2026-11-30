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

## 執行入口

- `backend/main.go` 啟動服務或具名維運命令。
- `backend/internal/bootstrap/` 建立外部 client、業務模組、路由與生命週期。
- `backend/internal/transport/http/` 提供 HTTP、瀏覽器靜態檔與診斷入口。
- `backend/internal/transport/line/` 接收已驗簽 LINE 事件。
- `frontend/miniapp/` 是 Pages Router 靜態 MINI App。
- `api/contract/` 是公開、內部與診斷 API 契約來源。

## 主要能力

後端按 attendance、discussion、enterprise、issue、journal、membership、object、organization、project、repository、summary、team 與 weather 等 bounded context 組織。Identity、LINE group、Firestore key、object storage 與 text generation 提供跨功能但有清楚邊界的能力。

## 權威文件

- [架構邊界與依賴方向](boundaries.md)
- [MINI App 前端架構](frontend.md)
- [身分與信任邊界](identity.md)
- [持久化與交易](persistence.md)
- [操作執行與交付](execution.md)
- [整合架構](integration.md)
- [LINE 整合](line.md)
- [部署架構](deployment.md)
- [OpenAPI 契約](../../api/contract/)
