# 疑難排解

## 診斷順序

1. 記錄時間、環境、revision、入口、actor／resource 範圍與預期結果。
2. 重現最小案例，區分客戶端、契約、後端、資料庫與外部供應端。
3. 以 correlation ID 串起 request、transaction、task 與外部呼叫。
4. 檢查最近部署、設定、Secret reference、IAM、索引與資料版本。
5. 確認失敗是否可重試，以及重試是否需沿用 operation ID。

## 常見分類

| 症狀           | 優先檢查                                                |
| -------------- | ------------------------------------------------------- |
| 401／403       | token／Session、Origin／CSRF、audience、資源授權        |
| 409            | 資源版本、idempotency key、狀態轉換                     |
| 5xx            | 下游分類、timeout、Firestore、設定缺失                  |
| LINE 無回覆    | Webhook 簽章、事件處理、reply token、重送               |
| 前端顯示舊資料 | 身分世代、取消、遲到回應、BFCache                       |
| 部署後異常     | revision、traffic、runtime env、secret、service account |

## 安全處理

排查過程不輸出 token、cookie、secret payload 或使用者內容。需要檢查憑證時，只驗證能否取得或使用，將敏感 stdout 丟棄。正式資料修復、重新部署、IAM 或流量變更都需要獨立授權。

## 完成條件

依[工程規範](../standards/engineering.md#第一性原理與根因修復)與[驗證流程](../workflows/verification.md)處理。若目前只有暫時緩解措施，記錄尚未解決的問題、移除條件與適用環境。

## Firestore 唯讀連線檢查

設定 `GOOGLE_CLOUD_PROJECT`；`FIRESTORE_DATABASE_ID` 預設為 `(default)`。本機依 [gcloud 憑證流程](../workflows/gcloud.md#憑證)使用 ADC，Cloud Run 使用執行服務帳戶。從儲存庫根目錄執行，將 `COLLECTION/DOCUMENT` 換成一份已存在的文件：

```bash
go -C backend run . check-firestore -document COLLECTION/DOCUMENT
```

[檢查程式](../../backend/internal/bootstrap/firestore_check.go)對指定文件執行一次 `Get`。成功代表目前身分可讀該文件；程式不印出文件內容，也不寫入資料。若收到 `NotFound`，請核對資料庫和文件路徑，讀取權限仍待確認。

## 出勤帳、建立收據與摘要任務的發布條件

出勤帳使用 `schemaVersion=3`。月報與出勤明細以原始打卡事件或有效補正證據計算。讀到缺少版本、舊版或未知版本時，受影響的查詢回報資料不可用。發布前須確認目標環境的出勤帳符合版本要求、原始事件可重建或補正證據可驗證。使用乾淨隔離環境驗收；正式資料條件未確認時應暫緩發布。

Object 建立收據使用 `schemaVersion=2`，由正規化後的完整建立內容計算 `payloadHash`。同一 actor、儲存庫與重試鍵必須對應同一份建立意圖。遇到版本 1 收據時系統會拒絕重播。發布前須確認所有仍可能重試的呼叫都使用現行收據；舊鍵仍可能送達時應阻擋切換，避免使用新鍵重送造成重複建立。

摘要任務已保存的結果必須有與 `Sources` 逐項對應的 `SourceEdits` 陣列；無來源的結果使用空陣列。發布前確認既有待投遞結果符合此契約，並確認舊任務生產者已停止。證據不足時暫緩發布。正常的未完成任務仍由原有租約與重試流程處理。上述檢查使用唯讀證據，資料與佇列處置需另行授權。

## Rich Menu 發布與重試

有 Rich Menu、Alias 或 LIFF 入口變更時，才執行 `line-navigation-publisher` Cloud Run Job。先確認沒有其他發布或選單寫入，核對目標 channel、Job 身分、環境值和 Secret 版本，將 Job 映像更新到已驗收的 Cloud Run digest，讀回後再執行。一般同步保持 `LINE_RICH_MENU_RESET_ALLOWED=false`。

```bash
scripts/tooling/gcloud.sh run jobs update line-navigation-publisher \
  --project="$project" --region="$region" --image="$image_digest"
scripts/tooling/gcloud.sh run jobs execute line-navigation-publisher \
  --project="$project" --region="$region" --wait \
  --update-env-vars=LINE_RICH_MENU_RESET_ALLOWED=false
```

同步依選單定義與圖片的 SHA-256 判定是否需要寫入，並讀回圖片、Alias 與預設選單。重複同步由[發布測試](../../backend/internal/platform/line/richmenu/publication_test.go)驗證。部分失敗時先讀回 LINE 實際狀態，再判定要重跑或恢復前版選單。

## Rich Menu 舊選單清理

`rich-menu-compact`、`rich-menu-clock-in`、`rich-menu-support` 與 `rich-menu-clock-out` 是現行出勤選單。同步器依目前定義辨識過時的 managed 選單與 Alias；無內容變更時不重建或上傳。需刪除時先確認目標 Messaging channel 與使用者綁定保留需求。只有獲准重置，才對該次 Job 執行設定 `LINE_RICH_MENU_RESET_ALLOWED=true`；預設值為 `false`，未授權的重置會在寫入前停止。重置不遷移個別使用者連結。

回滾時以目標版本的選單定義重新發布，讀回預設選單與全部現行 alias；已清除的舊選單及其個別使用者連結不會復原。

## 數量事件積壓

可依「quantity event pending」的事件識別碼定位積壓，修復資料或 IAM 後觀察該筆成功移除。[投遞與重試](../architecture/execution.md#數量事件投遞)
