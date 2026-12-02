# Cloud Run 執行環境流程

Cloud Run 承載單一 Go service。部署由核准的 Cloud Build trigger 執行；日常操作不直接執行 `gcloud run deploy`。共通 CLI、身分與授權規則依 [gcloud 流程](../workflows/gcloud.md)，端到端放行與回退依[發布流程](../workflows/release.md)。

## 正式 trigger 一次性切換

日常使用符合檔案條件的 main 推送部署。讀回 trigger 的 repository、branch filter、檔案條件及 build 帳戶。Cloud Build 等待同一 SHA 的 push CI 成功，並檢查候選仍是 main。維持建置來源與 `cloudbuild.yaml` 使用同一 Git revision。手動重跑依 [Cloud Build 流程](../workflows/cloud_build.md#執行既有-trigger)。

修改 trigger 前核對 Artifact Registry、runtime 帳戶、Secret 數字版本、公開設定、背景工作及 LINE environment。各發布入口使用同一 `_RELEASE_LOCK_BUCKET` 與服務鎖。建置帳戶只需操作對應鎖物件，鎖的生命週期須涵蓋發布時間。

## 候選與流量

候選 revision 使用不可變映像 digest，先保持零正式流量。切流量前核對 runtime service account、環境變數、Secret 明確版本、CPU、最小實例、資料相容、背景工作與回退 revision。候選仍可能執行背景副作用，必須先確認 Pub/Sub、Cloud Tasks、去重鍵及舊版重試可共存。

### 執行角色與排程

建置將 tagged revision 的 RUNTIME_EXECUTION_ROLE 固定為 candidate。它只組裝靜態頁、LIFF 設定與拒絕登入的 me 入口；新的業務、Webhook 與 worker 路由須放在 serving 分支。兩個角色都沒有常駐復原輪詢。空白或未知角色會停止啟動。完整交付整合測試使用獨立測試 project 的 serving 部署、測試 LINE channel、Firestore、queue、topic、模型與限定身分；先確認這個身分無正式資源存取，測試環境的 task 或 scheduler URL 只能指向該服務。

正式晉升需要一個與服務同 project、region 的 Cloud Scheduler HTTP job，名稱為服務名稱加上 `-delivery`，每分鐘執行一次。由維運另行核准建立並啟用。以 POST 呼叫 Cloud Run 預設服務 URL 加上 `/internal/delivery`，OIDC audience 等於完整 URL，email 等於 `_DELIVERY_SCHEDULER_ACCOUNT` 指定的排程服務帳戶。attemptDeadline 配置 95 至 180 秒。此身分只需呼叫權，建置身分需要讀回指定 job；驗證使用 Google 簽章、issuer、audience、已驗證 email 及期限。Cloud Tasks 的既有 /internal/summary URL、payload、專用身分與 audience 保持有效。隔離演練應記錄 Scheduler 發送、錯誤身分拒絕、兩種交付、去重及回退。缺少對應 job、身分、讀取權或驗收證據時停止正式晉升。告警追蹤 job 投遞與應用回應，排程停用期間待送工作持久保存。

在同服務鎖內，晉升為同一 digest 建立另一個未帶 tag、零流量、角色 serving 的 revision；核對兩者 Ready、commit、完整 runtime spec 與執行相關 annotations，容許的應用設定差異只有角色。Cloud Build 重新核對 main 與 CI 後才切至 serving，日誌列出兩個 revision、SHA、digest 與角色差異。成功後移除當次候選 tag。進行中的可信請求在原 revision 完成或逾時；重送沿用 job、LINE retry key 或 Pub/Sub eventId。新請求透過服務預設 URL 路由，候選 tag 永遠無法執行。日後切回前版前核對相同 queue、身分、資料庫、頻道及 topic，保留工作收據；確認中斷時以同一識別重試。

第一次從既有 00365-qip 遷移時，以已驗 digest 識別舊程式。舊程式持續按原 lease 和 LINE retry key 處理現有摘要，直到實例退出；其 quantity topic 必須為空。切回時舊版恢復自己的輪詢，Scheduler 會收到 404，應依維運授權暫停並保留設定。舊版與 tagged serving 可能繼續接受直接請求，正式切換前應另行核准處理既有完整功能或未知角色的 tag，再讀回驗證。僅建立零流量 candidate 無須調整歷史 tag 或排程。

首次建立服務需先有可回退且能承接流量的 revision。涉及背景處理時，核對 Cloud Tasks 佇列與 OIDC 身分、Pub/Sub 接收與去重、Firestore TTL／索引、積壓告警與實例閒置時的 CPU；常駐實例的閒置成本需先獲核准。Firestore 索引、TTL 與 IAM 變更依專項授權處理。

讀取服務與 revision 時明確指定 project 和 region，並保留完整 JSON 作為同一觀察時間的證據。

```bash
gcloud run services describe "$service" \
  --region="$region" \
  --project="$project" \
  --format=json \
  --quiet

gcloud run revisions describe "$revision" \
  --region="$region" \
  --project="$project" \
  --format=json \
  --quiet
```

## 驗收與回退

逐筆核對 service 的 traffic、revision name、percent 與 tag，再從承接流量的 revision 核對映像 digest、來源 SHA、service account、Secret reference 與 Ready 狀態。健康、API、LINE、Firestore 與背景工作依發布範圍分別驗收；tag 可達不能證明該 revision 承接預設流量。

切流量與回退都是正式環境變更，必須由同一發布決策指定目標 revision、比例、停止條件與可接受的資料相容窗口。失敗時先停止其他發布者與外部寫入，再恢復既有流量配置並重跑核心驗收。回退完成後讀回 service 和 revision，記錄實際流量、時間與結果。

## 發布鎖中斷恢復

鎖從讀回前版流量起持有到候選或流量驗收完成。競爭者的 generation=0 建立失敗即停止。建置中斷時核對 build ID、SHA、鎖 owner、實際流量與 digest。若已切流量，依核准的回退決策還原並復驗。確認所有寫入停止並取得清理授權後，以 `gcloud storage rm "$lock" --if-generation-match="$generation" --project="$project" --quiet` 清理對應 generation。只重試已確認尚未完成的階段。
