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

## Rich Menu 發布與重試

選單同步只由受控發布工作執行；Cloud Build 的發布鎖涵蓋 LINE Job，避免同一服務的並行發布。獨立執行 `sync-line-navigation` 前須確認沒有其他發布工作。Job 最多運行八分鐘，每次 LINE 請求另有二十秒上限。

同步依選單定義與圖片的 SHA-256 判定是否需要寫入，並讀取遠端圖片、Alias 與預設選單以偵測外部變更。重複同步行為由[發布測試](../../backend/internal/platform/line/richmenu/publication_test.go)驗證。

單次工作最多重試一次，每次皆重新核對遠端內容。發布器先建立並核對選單定義與圖片，再更新 Alias 和預設頁。確認候選承載正式流量後，允許重置的發布會再執行一次同步，刪除過時 managed 選單並讀回清單。發生部分切換時須核對流量與 LINE 入口，再決定重跑或回退。不同 Build 仍可能先後發布不同版本，發布鎖只保證同時一個發布者，不保證提交順序。

## Rich Menu 舊選單清理

`rich-menu-compact`、`rich-menu-clock-in`、`rich-menu-support` 與 `rich-menu-clock-out` 是現行出勤選單。同步器依目前定義辨識過時的 managed 選單與 Alias；無內容變更時不重建或上傳。需刪除時先確認目標 Messaging channel 與使用者綁定保留需求。只有獲准重置，才在 Cloud Build 手動觸發時設定 `_ALLOW_RICH_MENU_RESET=true`；預設值為 `false`，未授權的重置會在寫入前停止。重置不遷移個別使用者連結。

圖片由根目錄執行 `pnpm rich-menu:generate TC_FONT_OTF_OR_TTF` 重新產生。腳本以 `rich_menu.json`、MINI App 共用主題 Token 與指定繁中字型為輸入，直接覆寫 `assets/line/richmenu/` 的四張 PNG；Go 使用同一份 JSON 組裝 LINE SDK 點擊區域。預設為 2500 × 250 Compact，左側展開上班頁，右側開啟 MINI App；上方在上班、支援、下班情境間切換，中間執行當前情境的唯一主要操作；點當前分頁回覆個人功能 Quick Reply，底部左側收合，右側開啟 MINI App 首頁。當前情境不建立無效的自我切換區域。

回滾時以目標版本的選單定義重新發布，讀回預設選單與全部現行 alias；已清除的舊選單及其個別使用者連結不會復原。
