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
- 復原演練須先核准資料範圍、隔離目標、費用與清除方式。在隔離資料庫復原，驗證索引、代表性查詢、權限及筆數，記錄復原點、耗時與核對結果。缺少可用還原點或結果不符時，停止依賴復原能力的資料操作，在原 Issue 追蹤。
- 權限不足時保留命令類型及錯誤類別。安全與帳務明細保存在受控環境，公開 Issue 只放可公開的結論與待決事項。

對指定環境做唯讀盤點時，可從以下命令開始。保留範圍與時間，空清單、權限拒絕與未執行的演練分別記錄。

```bash
gcloud monitoring policies list --project="$project"
gcloud firestore databases describe --project="$project" --database='(default)'
gcloud firestore backups schedules list --project="$project" --database='(default)'
gcloud firestore backups list --project="$project" --location="$region"
gcloud billing budgets list --billing-account="$billing_account" --billing-project="$quota_project"
```
