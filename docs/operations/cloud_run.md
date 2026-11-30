# Cloud Run 執行環境流程

Cloud Run 承載單一 Go service。部署由核准的 Cloud Build trigger 執行；日常操作不直接執行 `gcloud run deploy`。共通 CLI、身分與授權規則依 [gcloud 流程](../workflows/gcloud.md)，端到端放行與回退依[發布流程](../workflows/release.md)。

## 正式 trigger 一次性切換

日常使用符合檔案條件的 main 推送部署。讀回 trigger 的 repository、branch filter、檔案條件及 build 帳戶。Cloud Build 等待同一 SHA 的 push CI 成功，並檢查候選仍是 main。維持建置來源與 `cloudbuild.yaml` 使用同一 Git revision。手動重跑依 [Cloud Build 流程](../workflows/cloud_build.md#執行既有-trigger)。

修改 trigger 前核對 Artifact Registry、runtime 帳戶、Secret 數字版本、公開設定、背景工作及 LINE environment。各發布入口使用同一 `_RELEASE_LOCK_BUCKET` 與服務鎖。建置帳戶只需操作對應鎖物件，鎖的生命週期須涵蓋發布時間。

## 候選與流量

候選 revision 使用不可變映像 digest，先保持零正式流量。切流量前核對 runtime service account、環境變數、Secret 明確版本、CPU、最小實例、資料相容、背景工作與回退 revision。候選仍可能執行背景副作用，必須先確認 Pub/Sub、Cloud Tasks、去重鍵及舊版重試可共存。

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
