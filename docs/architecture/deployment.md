# 部署架構

正式形態是單一容器部署至 Cloud Run。映像包含 Go server、Next.js 靜態輸出、Rich Menu 圖片與必要的系統工具。

## 建置階段

```mermaid
flowchart LR
  Source --> Frontend["Node / pnpm build"]
  Source --> Backend["Go build"]
  Frontend --> Image
  Backend --> Image
  Assets["Static assets"] --> Image
  Image --> Registry["Artifact Registry"]
  Registry --> Revision["Cloud Run revision"]
```

`Dockerfile` 固定 Node、pnpm、Go 與基底映像；Go 以 `GOTOOLCHAIN=local`、唯讀模組模式及 `CGO_ENABLED=0` 建置。Runtime 以非 root 使用者執行。

## 部署路徑

正式發布沿用 [cloudbuild.yaml](../../cloudbuild.yaml) 與 Dockerfile。GitHub 的 main push 啟動 Repository checks，Cloud Build 的 GitHub trigger 等待同一個完整 SHA 通過 CI，並確認仍是 main 最新提交，才建置映像及部署零流量候選。操作分別依 [Cloud Build](../workflows/cloud_build.md) 與 [Cloud Run](../workflows/cloud_run.md) 流程，端到端決策依[發布流程](../workflows/release.md)。日常開發的發布目標為 Published。候選及正式網址都須回傳設定的 Published LIFF ID。

發布鎖涵蓋候選、LINE 選單及切流。發布前保存舊版 Job 設定與 revision。入口切換失敗時回切流量並還原舊版選單。正式流量與服務驗證完成後才清除舊選單；清理失敗時保留已上線版本，從 Cloud Build 的 Job 結果追查。Firestore 索引、TTL 與 IAM 依專項授權管理。

## Runtime 設定

非機密值以環境變數注入，秘密以 Secret Manager reference 注入。新 revision 必須在服務設定、Secret version、service account、資料庫與外部 endpoint 均正確後才接流量。

## 發布安全

發布前取得目標 project、region、service、revision、執行身分、目前流量與回退 revision。候選 revision 先做健康與核心流程驗證，再逐步切流量並觀察錯誤、延遲和未授權結果。資料格式變更必須先確認舊、新版本可同時運作。

## 證據界線

映像建置、設定解析與 mock 通過不代表部署成功；revision Ready 不代表 LINE、Firestore、任務與真實裝置流程通過。正式結果需記錄目標環境、revision、時間、檢查與回退狀態。

## 背景投遞與候選驗收

使用版本控制的 cloudbuild.yaml 更新既有服務時，候選以獨立 tag 建立、暫不切換流量。驗證候選的公開 LIFF 設定、靜態物件辨識頁及匿名存取本人端點的 401，確認通過才更新導航並將流量切到已驗證的 revision。首次建立服務需先有可承接流量的 revision。候選失敗須保存先前 revision、流量與 LINE 選單識別供回復。

部署沿用服務目前的最小實例及 CPU 配置。依賴閒置期間持續處理背景事件的功能，放行前需驗證 CPU 配置、重送與去重；若要保留常駐實例，先核准閒置成本。需發布數量事件的環境必須設定 OBJECT_QUANTITY_PUBSUB_TOPIC 及發布權限。正式驗收應核對實際 trigger 使用此配置、revision 的 CPU／流量、Cloud Tasks 佇列及 OIDC 身分、Pub/Sub 接收與去重、Firestore TTL／index 和積壓告警；記錄具名 revision 與去識別化結果。
