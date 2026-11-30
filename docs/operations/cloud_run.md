# Cloud Run 執行環境流程

Cloud Run 承載單一 Go service。部署由核准的 Cloud Build trigger 執行；日常操作不直接執行 `gcloud run deploy`。共通 CLI、身分與授權規則依 [gcloud 流程](../workflows/gcloud.md)，端到端放行與回退依[發布流程](../workflows/release.md)。

## 正式 trigger 一次性切換

1. 經核准後，匯出現行 trigger 的非機密設定，停用舊 push trigger，等待既有正式建置到終態。列出所有相關專案／區域的 trigger，確認 main push 已無部署路徑。在此條件成立後才推送候選；用該 SHA 核對有 GitHub push CI 且未產生自動部署。
2. 建立手動 Cloud Build trigger，使用相同 GitHub repo 的 Git source、根目錄 cloudbuild.yaml 與核准的 build 帳戶。以實際服務逐項比對 Artifact Registry、runtime 帳戶、Secret 數字版本、公開設定、CPU、最小實例、背景工作與 LINE environment；空字串可能清除有效設定。先確認目標資料索引與保留策略具相容性。資源缺少或有未核准的差異時停在此階段。
3. 指定受控 Storage bucket 的 `_RELEASE_LOCK_BUCKET`，核對建置帳戶僅對相應鎖物件有 create/get/delete，沒有其他寫入者或生命週期規則提前刪鎖。所有正式發布使用相同 bucket、project、region、service；限制直接 deploy、build submit 與替換 substitutions 的能力。鎖與候選可能產生 Storage、Build、Run 費用。
4. 固定 GitHub push run、完整 main SHA、變更範圍與回退前提。手動 trigger 的執行授權須涵蓋候選、LINE 同步與切流量，再依 [Cloud Build 流程](../workflows/cloud_build.md#執行既有-trigger)執行。CI 查不到、失敗、仍在跑、來源不可驗或 main 已前進時，停止發布。首版需先有測試 channel／裝置及資料相容證據。選單若需重置，另核對 Messaging channel 與使用者綁定，取得重置授權後才覆寫 `_ALLOW_RICH_MENU_RESET=true`；預設 `false` 不會刪除。產品 Tag 仍依產品 Release 階段處理。

單次發布決策需指定完整 SHA、同一 SHA 的 CI、影響範圍、候選及正式環境、外部副作用、回退目標、停止條件與允許的補償操作。手動 trigger 的 Build 核准是該決策的執行點。維持 `gitFileSource.path=cloudbuild.yaml` 並省略 `gitFileSource.revision`，讓發布設定與指定來源解析到相同 revision。若另一筆推送取消 CI，等同分支建置結束後重跑原 run，讀回 head SHA、attempt 與結論。若 main 已前進，仍可驗收原提交；正式發布依來源檢查停止，改採其他 SHA 需重新確認範圍。

首次發布前先建立固定的 `line-navigation-publisher` Cloud Run Job，並將部署帳戶的 Job 權限限於此 Job。正式發布持鎖更新 Job、核對映像 digest，再執行一次；重置旗標只對該次執行生效。

切流量前記錄既有 LINE alias、預設選單及舊用戶綁定的可恢復狀態。新舊服務須能處理同步期間的選單動作。零流量候選仍可能啟動背景工作：確認 Pub/Sub topic、Cloud Tasks 目標、重送鍵、租約及舊版重試相容性。停用的 worker 保持停用。有發送成功但確認遺失、版本不能共存或不可逆清理時，停止後續步驟，依同一發布決策核對外部結果並補償。

## 候選與流量

候選 revision 使用不可變映像 digest，先保持零正式流量。切流量前核對 runtime service account、環境變數、Secret 明確版本、CPU、最小實例、資料相容、背景工作與回退 revision。候選仍可能執行背景副作用，必須先確認 Pub/Sub、Cloud Tasks、LINE Job、去重鍵及舊版重試可共存。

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

鎖從讀回前版流量起持有到確認指定 revision 承接 100% 流量。競爭者的 generation=0 建立失敗即停止。持鎖建置中止時從 Issue 與 Cloud Build 核對 build ID、當時 main SHA、鎖 owner、LINE job 是否仍執行、實際 aliases、流量與 digest。先等所有寫入停止；LINE 若已變更而服務仍舊，依[選單回退](troubleshooting.md#rich-menu-舊選單清理)用相容的前版映像恢復並讀回。若已切換則依核准的回退決策還原流量並驗證外部操作。核對 owner、generation 與清理授權後，以 `gcloud storage rm "$lock" --if-generation-match="$generation" --project="$project" --quiet` 清理。禁止按時間強制搶鎖。回退與緊急操作同樣排除其他發布者；只重試已確認尚未完成的階段。

若只有舊選單清理失敗，保留已上線 revision，查閱 Cloud Build 的 Job 結果後依[選單清理流程](troubleshooting.md#rich-menu-舊選單清理)處理。
