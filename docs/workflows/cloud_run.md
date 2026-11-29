# Cloud Run 執行環境流程

Cloud Run 承載單一 Go service。部署由核准的 Cloud Build trigger 執行；日常操作不直接執行 `gcloud run deploy`。共通 CLI、身分與授權規則依 [gcloud 流程](gcloud.md)，端到端放行與回退依[發布流程](release.md)。

## 候選與流量

候選 revision 使用不可變映像 digest，先保持零正式流量。切流量前核對 runtime service account、環境變數、Secret 明確版本、CPU、最小實例、資料相容、背景工作與回退 revision。候選仍可能執行背景副作用，必須先確認 Pub/Sub、Cloud Tasks、LINE Job、去重鍵及舊版重試可共存。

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
