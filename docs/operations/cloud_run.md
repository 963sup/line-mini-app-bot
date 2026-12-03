# Cloud Run 執行環境流程

Cloud Run 承載單一 Go service。部署由核准的 Cloud Build trigger 執行；日常操作不直接執行 `gcloud run deploy`。共通 CLI、身分與授權規則依 [gcloud 流程](../workflows/gcloud.md)，端到端放行與回退依[發布流程](../workflows/release.md)。

## 正式 trigger 一次性切換

日常使用符合檔案條件的 main 推送部署。讀回 trigger 的 repository、branch filter、檔案條件及 build 帳戶。Cloud Build 等待同一 SHA 的 push CI 成功，並檢查候選仍是 main。維持建置來源與 `cloudbuild.yaml` 使用同一 Git revision。手動重跑依 [Cloud Build 流程](../workflows/cloud_build.md#執行既有-trigger)。

修改 trigger 前核對 Artifact Registry、runtime 帳戶、Secret 數字版本、公開設定、背景工作及 LINE environment。各發布入口使用同一 `_RELEASE_LOCK_BUCKET` 與服務鎖。建置帳戶只需操作對應鎖物件，鎖的生命週期須涵蓋發布時間。

## 候選與流量

候選 revision 使用不可變映像 digest，先保持零正式流量。切流量前核對 runtime service account、環境變數、Secret 明確版本、CPU、最小實例、資料相容、背景工作與回退 revision。切換到 serving 前，核對所有可產生或重送任務的 revision、排程及佇列。摘要任務只接受大小寫完全相符的 `group`、`id` 字串。停止不合規生產者後，依佇列保留與重試期限確認在途任務已處理或經授權退役；另核對 Pub/Sub 待投遞事件的去重鍵。

### 執行角色與排程

建置將 tagged revision 的 RUNTIME_EXECUTION_ROLE 固定為 candidate。它只組裝靜態頁、LIFF 設定與拒絕登入的 me 入口；新的業務、Webhook 與 worker 路由須放在 serving 分支。兩個角色都沒有常駐復原輪詢。空白或未知角色會停止啟動。完整交付整合測試使用獨立測試 project 的 serving 部署、測試 LINE channel、Firestore、queue、topic、模型與限定身分；先確認這個身分無正式資源存取，測試環境的 task 或 scheduler URL 只能指向該服務。

正式晉升使用同 project、region 的專用 Cloud Scheduler HTTP job，名稱為服務名稱加上 `-delivery`。每分鐘以 POST 呼叫 canonical URL 的 `/internal/delivery`，OIDC audience 等於完整 URL，已驗證 email 限專用 Scheduler 帳戶。每次請求核對 Google 簽章、issuer、audience 與期限。Cloud Tasks 以專用身分呼叫 `/internal/summary`，本文依 [Worker 契約](../../api/contract/summary/worker.yaml)。排程採 UTC，額外 retry 次數與期間為零，失敗工作可由下一次掃描接手。attemptDeadline 為 95 至 180 秒，服務 timeout 100 秒時採 95 秒。

取得建立授權後，先用無憑證、與正式資源隔離的空目標及遠於維運窗口的首次觸發時刻建立 job。確認該目標無法派送正式工作，再 pause 並讀回 PAUSED。只有在 PAUSED 才更新每分鐘頻率、正式 URI 與 OIDC，更新後重驗 PAUSED、目標、SA、audience、retry 與 deadline。若無法先證明初始目標隔離，須停止建立。正式排程啟用與切流須另有核准。

依[只晉升既有候選](../workflows/cloud_build.md#只晉升既有候選)先準備同 digest、無 tag、零流量的 serving。兩個角色只容許 `RUNTIME_EXECUTION_ROLE` 和經驗證的 `DELIVERY_SCHEDULER_ACCOUNT` 差異。切流前再次驗兩個 revision、Ready、全部 runtime spec、執行 annotations、固定 secret、相容性、tags、main 與 CI。讀回 serving 100%、公開 smoke 與匿名 worker 拒絕後才 resume。兩分鐘內核對同 job 的成功完成紀錄與同 serving revision 的實際 POST 204，再移除本次候選 tag。可信請求在原 revision 完成或逾時，重送沿用 job、LINE retry key 或 Pub/Sub eventId。

回退點須為具正式 serving 角色與核准 Scheduler 身分的 Ready revision。若現役 revision 缺少角色，先停止發布準備，由發布責任人另行驗收可用的回退環境。失敗時先暫停 Scheduler，依核准範圍切回已驗證的 revision 與 digest，核對 100% 流量、候選 tag、LIFF、HTML、匿名 me 及未授權 delivery 回應 401，並確認暫停期間的積壓與恢復排程授權。遇到控制面寫入結果未知、第三方流量或回退未能復驗，保留發布鎖，先查 operation、job、在途請求與實際流量。歷史完整角色 tag 的移除須另批。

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
