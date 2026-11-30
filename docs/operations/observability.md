# 可觀測性

可觀測性用於回答哪個操作、在哪個版本、經過哪些邊界、以什麼結果結束。

## 訊號

- Log：結構化事件、穩定 severity、operation／correlation ID、bounded error class。
- Metric：請求量、延遲、失敗、重試、佇列與資源飽和；label 不使用個別 user 或 resource ID。
- Trace：HTTP、gRPC 與外部依賴的跨邊界時序。

Go service 使用 `log/slog` 與 OpenTelemetry；Google Cloud exporter 與實際啟用狀態以 bootstrap 及目標環境為準。

## 記錄邊界

不得記錄 access token、ID token、cookie、CSRF、secret、完整 LINE payload、文件內容或不必要個資。供應端原始錯誤先分類與遮罩，再記錄安全摘要。資源追查使用不可逆或受控 reference。

## 操作結果

重要操作至少能區分 success、rejected、conflict、retryable failure、permanent failure 與 unknown outcome。Webhook 接收、資料提交與外部送達是不同階段，metric 與 log 不應混成單一成功。

## 告警

告警需有 owner、門檻、觀察窗口與 runbook。優先涵蓋不可用、錯誤率、延遲、工作積壓、認證異常與部署回歸；避免只因單次錯誤或高基數 label 觸發。

## 正式環境證據與恢復

發布驗收或事故由承接者在發布 Issue 記錄觀察時間、專案、區域、來源 SHA、build、映像 digest、revision、流量與查詢窗口。對照實際 trigger 的建置步驟與檔案篩選，以及候選部署的停止條件；若平台直接切換流量，須在放行前揭露與[候選部署](../workflows/release.md#候選部署)的差異。記錄政策與通知管道是否啟用，使用核准的測試訊號確認通知送達；讀回設定與實際通知分別留證。

- 錯誤率、P95、流量、實例數與佇列深度用同一版本及觀察窗口對照。成本以帳單範圍、期間、服務與流量為基準；區分帳單、用量估算與 emulator 次數。超出已核准預算或量測超出既有容量時，記錄影響、負責人與下一個決策。
- Firestore 使用明確 project、database、location 查閱 PITR、備份排程、最近成功備份及保留期間。先取得業務可接受的資料遺失與恢復時間，再判定覆蓋範圍。索引、TTL、資料格式或遷移變更前，核對部署身分、現有索引就緒、舊版讀寫及回退條件。
- 復原演練須先核准資料範圍、隔離目標、費用與清除方式。在隔離資料庫復原，驗證索引、代表性查詢、權限及筆數，核對引用、唯一名稱占用、資格與已處理收據，記錄復原點、耗時與核對結果。缺少可用還原點或結果不符時，停止依賴復原能力的資料操作，在原 Issue 追蹤。
- 權限不足時保留命令類型及錯誤類別。安全與帳務明細保存在受控環境，公開 Issue 只放可公開的結論與待決事項。

對指定環境做唯讀盤點時，先依 [gcloud 共通流程](../workflows/gcloud.md)驗證 leaf help，再從以下有界輸出開始。保留範圍與時間，空清單、權限拒絕與未執行的演練分別記錄。帳務查詢另需明確授權。

```bash
gcloud monitoring policies list --project="$project" --limit=50 --format=json --quiet
gcloud firestore databases describe --project="$project" --database='(default)' --format=json --quiet
gcloud firestore backups schedules list --project="$project" --database='(default)' --limit=50 --format=json --quiet
gcloud firestore backups list --project="$project" --location="$region" --limit=50 --format=json --quiet
gcloud billing budgets list --billing-account="$billing_account" --billing-project="$quota_project" --limit=50 --format=json --quiet
```

## 首版維運候選與用量盤點

首次放行及用量明顯變動時，以相同時區與時間窗執行以下命令。Monitoring 的五分鐘分組逐序列 P95 最大值代表局部尖峰；空序列記為無樣本。專案層級的文件讀寫包含同專案其他流量。

```bash
python3 scripts/ops/usage_evidence.py --project "$project" --region "$region" --service "$service" --queue "$queue"
gcloud artifacts repositories list --project="$project" --location="$region" --limit=50 --format=json --quiet
```

每月以 Billing Reports 的專案、服務與 SKU 對照上述用量及 Registry 儲存量，保留期間、幣別、折抵與實際金額。優先沿用現有帳單讀者或既有匯出；跨專案帳單資料集需指定完整位置。模型費用另由供應商專案的 usage／cost 報表按模型比對輸入與輸出 token；使用受限帳務身分，保存彙總數字。預算通知只提示支出，金額上限與 50%、90%、100% 通知對象須由負責人核准。

低流量首版建議先用一個值班收件管道，設 Cloud Run 五分鐘至少三次 5xx、Cloud Tasks 積壓持續十五分鐘且無成功處理，以及週期性唯讀 HTTPS 探測連續失敗。初期用延遲和錯誤分類查原因，再依有樣本的窗口訂延遲門檻。排查從 revision 與 correlation ID 追 LINE 驗簽、重送及回覆、模型／外部 API 分類、Tasks 重試與 Firestore 交易中止／配額；受控 trace 只抽樣。用測試渠道送達通知與成功解除作為驗收。以真實帳單量測 log 量、指標與探測費用後再擴充。

出勤資料須區分可重新申報的工時、無法重建的原始打卡時間／定位，以及決定重送結果的交易收據。遺失最近一班資料會影響出勤月報、補卡與核准紀錄；補登只能形成新的可追溯更正。每日備份即使成功，仍可能遺失兩次備份間的整個班次。產品負責人依可接受的缺口與停機時間決定 RPO／RTO。

先按 Firestore 資料庫、區域與 edition 查 `firestore.googleapis.com/storage/data_and_index_storage_bytes`。從 [Firestore 計價](https://cloud.google.com/firestore/pricing)或 Cloud Billing Catalog 的 Cloud Firestore 服務查同區 Standard SKU；保留日期、幣別、單位與 GiB。每日備份保存七天，穩態月費用七份實際備份大小總和乘備份單價；PITR 用實際 PITR 儲存量乘 PITR 單價。隔離備份還原另計還原大小、演練資料庫存續時間與操作；時間點複製則依 clone SKU。首次估算可用現有資料與索引大小作代理，正式支出以帳單為準。

首選評估七日 PITR，以分鐘粒度回到出錯前的資料；若需在資料庫被刪除後仍能還原，再保留獨立排程備份。若業務接受以人工重新核對一班資料，才評估只做每日備份。核准後使用有已知交易時間的測試資料，在隔離資料庫還原；逐筆比對抽樣班次的打卡事件、定位證據存在性、補正／核准狀態、去重收據與月報合計，驗證資料隔離與應用 IAM，重送不得重複打卡。記錄最後可恢復交易與故障的時間差、從宣告到測試用戶可查詢的總耗時，均須達到核准目標；記錄實際 GiB 與費用後依授權清理。
