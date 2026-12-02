# Cloud Build 操作流程

Cloud Build 負責從核准的 Git SHA 建立不可變映像並執行發布 trigger。共通 CLI、身分與授權規則依 [gcloud 流程](gcloud.md)，正式放行條件依[發布流程](release.md)。

## 權威來源

- 建置步驟以儲存庫根目錄的 [cloudbuild.yaml](../../cloudbuild.yaml) 為準。
- Trigger 的 source、region、service account、substitutions 與啟用狀態以 Google Cloud 讀回值為準。
- GitHub push CI 證明工程檢查；Cloud Build 結果、映像 digest 與 Cloud Run revision 才能證明候選產物。

## 執行既有 trigger

開始前固定完整 `main` SHA，確認同一 SHA 的 push CI 成功、仍符合發布範圍，並核對 project、trigger region、trigger、build service account 與回退前提。`gcloud builds triggers run` 沒有 dry-run 或 validate-only；執行本身會建立 build，因此必須已有涵蓋該候選及其外部副作用的發布授權。

```bash
gcloud builds triggers run "$trigger" \
  --sha="$sha" \
  --region="$trigger_region" \
  --project="$project" \
  --quiet
```

只有 trigger 已定義的 substitution 可在執行時覆寫。LINE 選單更新與清理依[導航同步流程](../operations/troubleshooting.md#rich-menu-發布與重試)執行。

手動 Published 候選的 trigger 應保留原 build identity、approvalRequired 及同服務鎖。以正式 Published 設定補上 `_MINI_APP_ENV=published`、`_MESSAGING_API_PROVIDER_ID=2005688045`、`_MINI_APP_PUBLISHED_PROVIDER_ID=2005688045` 並固定 `_PROMOTE=false`。執行前重讀實際值；此入口僅產生 candidate。只有後續經核准的晉升建置需要 Scheduler 與身分。每次建置驗收自己產出的不可變 digest；不同建置的候選證據不能互換。

## 只晉升既有候選

[候選建置](../../cloudbuild.yaml)只接受 `_PROMOTE=false`。正式晉升使用另外核准的手動 trigger，Git source 與 config 都固定至受審的完整提交，config path 為 [cloudbuild-promote.yaml](../../cloudbuild-promote.yaml)。此入口直接取已完成候選建置的 registry digest。建立 trigger、兩次執行與各次 approval 依治理分別核准。

1. 核准參數指定 `_CANDIDATE_BUILD_ID`、`_APP_SHA`、`_IMAGE_DIGEST`、`_CANDIDATE_REVISION`、`_ROLLBACK_REVISION`、`_ROLLBACK_DIGEST`、`_SCHEDULER_ACCOUNT`，及隔離驗收收據。候選與晉升 trigger 位於同一 Build location。服務、region、固定 lock bucket、LIFF 均從原候選 Build 讀回。兩次 Build 的來源和 main push CI 分別核對；依現有 main 最新性規則，只要 main 已前進，舊 SHA 即停止，改以最新已驗 SHA 按候選流程取證。執行工具版本採晉升 Build 的 resolved source，映像以候選 Build 的 results 為準。
2. 隔離驗收收據可直接將不含機密的 JSON 放入 `_ACCEPTANCE_RECORD`，或以 `_ACCEPTANCE_OBJECT=gs://bucket/object#generation` 引用已保存的檔案，兩者擇一。以 `_ACCEPTANCE_SHA256=sha256:…` 綁定其 UTF-8 位元組。審批者先查原始環境證據，再核准該筆收據及摘要。JSON 頂層含 `candidateBuild`、`appSHA`、`imageDigest`、`testProject`、`results`。results 各項填寫 `outcome` 與可追溯的 `evidence`，只有 passed 可放行。項目為 productionAccessDenied、isolatedTargets、schedulerOidc、schedulerDenied、taskRedelivery、summaryLeaseAndLineDelivery、objectClaimTakeover、pubsubSubscriberDedup、mixedRevisionRollback、lineLoginAndMembership。無授權時維持待驗，保留實測與本機證據的區別。
3. `_STAGE=prepare` 取得同服務 generation 鎖，驗證 PAUSED job 與身分，拒絕可直達的舊角色 tag。在已核對的 service etag 上只更新 template，維持原 traffic。相同 serving 已存在時複驗其完整配置。建置記錄準備後的 service etag、排程配置摘要、Build IDs、SHAs、digest、兩個 revision 與回退點。準備成功後鎖繼續存在。
4. `_STAGE=activate` 另需 `_PREPARE_BUILD_ID` 與對應的切流、啟用及回退授權。其餘核准參數、工具版本、trigger、建置身分須與成功準備一致。以精確的原 owner 及 generation 原子移交同一把鎖，讀回準備收據及實際控制面。依[執行角色與排程](../operations/cloud_run.md#執行角色與排程)切流、驗收、必要時回退。控制面寫入帶 service etag；排程操作期間由同一維運流程獨占，管理員另行更動會使狀態核對失敗。成功或已復驗的回退才結束該次切換。已完成的切換重試僅驗證既有流量及新的投遞紀錄。
5. 完成準備後若決定暫緩，保留鎖並記錄 owner/generation，由維運依中斷恢復程序另行核准處理。收到不確定的寫入結果時先查 Cloud Run operation 與 Scheduler 狀態。確認沒有延遲生效的寫入後才執行補償；核對 PAUSED、回退流量及營運狀態後才釋放對應 generation。

晉升身分需要既有 Run service 與 revisions 讀取、service 更新、operation 讀取、候選與準備 Build 讀取、對應 registry 映像及單一發布鎖權限。額外核對指定 job 的 get/pause/enable、指定 Scheduler SA metadata 讀取、核准收據物件讀取及 Scheduler／Run／Build 日誌查詢。可將 `_LOG_VIEW` 固定為同專案已授權的完整 Log View 資源名，只授予該 view 的讀取權。job 建立與設定更新另由維運身分執行，actAs 只限指定 Scheduler SA。使用既有 Scheduler service agent 簽發 OIDC。資源層級或條件綁定須先以目標服務支援的 IAM 範圍驗證。

## 驗收證據

等待 build 到終態，記錄 build ID、project、region、trigger、完整來源 SHA、builder identity、實際 substitutions、映像完整 digest 與日誌連結。核對 build 使用的 `cloudbuild.yaml` 來自相同 SHA，產出 digest 與候選 revision 使用的 digest 一致。失敗、取消、來源不符或 main 已前進時停止發布決策，不以重新執行掩蓋原因。

建立、修改、啟停 trigger 或 IAM 不屬於日常執行。需要變更時先用對應 leaf help 驗證命令，讀回現況並依治理取得授權。
