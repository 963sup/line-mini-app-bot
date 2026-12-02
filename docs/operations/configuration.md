# 設定管理

設定分為公開 runtime 值、秘密、建置參數與本機測試值。每個值必須有單一來源、明確型別、允許範圍與安全預設。

## Runtime 設定

主要群組如下：

| 類型           | 例子                                                                |
| -------------- | ------------------------------------------------------------------- |
| 服務           | `PORT`、`FRONTEND_DIR`                                              |
| Google Cloud   | `GOOGLE_CLOUD_PROJECT`、`FIRESTORE_DATABASE_ID`                     |
| LINE Messaging | channel ID、provider ID、channel secret、access token               |
| MINI App       | environment 及所選階段的 channel ID、provider ID、LIFF ID、endpoint |
| 摘要／Agent    | provider、model、queue、target、service account                     |
| 外部供應端     | OpenAI、Gemini、CWA keys                                            |
| 功能開關       | Pub/Sub topic、Rich Menu image directory 等                         |

啟動時的讀取條件見 [bootstrap](../../backend/internal/bootstrap/)，部署注入值見 [Cloud Build](../../cloudbuild.yaml)，本機範例見[環境設定範本](../../.env.example)。

群組貼圖選單需同時符合 `LINE_MENU_STICKER_PACKAGE_ID` 與 `LINE_MENU_STICKER_ID`。選單同步 Job 從 `LINE_RICH_MENU_IMAGES_DIR` 載入圖片，預設為 `/assets/line/richmenu`。[貼圖比對](../../backend/internal/transport/line/navigation/events.go) · [圖片載入](../../backend/internal/bootstrap/line_navigation.go)

`LINE_MINI_APP_ENV` 僅選擇 MINI App 的 LIFF／endpoint 設定；Messaging API 的目標由 channel access token 決定。選單同步前以 LINE 官方端點核對 `LINE_MESSAGING_API_CHANNEL_ID` 與該 token 所屬 channel；現行長效 token 走 `/v2/oauth/verify`。選單重置許可只注入同步 Job，預設為 `false`，不屬於常駐服務設定。

服務程序必須設定 `RUNTIME_EXECUTION_ROLE`。本機靜態 smoke 使用 candidate。在隔離環境以 serving 驗證摘要復原或物件數量投遞時，設定 `DELIVERY_SCHEDULER_ACCOUNT` 與 `SUMMARY_TASK_URL`。服務以後者的 HTTPS 主機和 `/internal/delivery` 路徑驗證排程 OIDC audience。[排程驗證](../../backend/internal/bootstrap/delivery.go) · [部署與復原](cloud_run.md#執行角色與排程)

## Google Cloud 目標

正式環境使用 Google Cloud project `bubbly-area-513305-s0`。Firestore 使用該專案的 `(default)` database；部署與維運指令仍須明確指定 project ID，避免依賴本機 `gcloud` 預設值。

[Firestore 索引與欄位政策工具](../../scripts/db/ensure_firestore.py)優先使用環境變數 `GOOGLE_OAUTH_ACCESS_TOKEN`；未提供時向 Google Cloud metadata server 取得執行身分的 token。在無 metadata server 的本機執行時，須提供有效的短期 token；操作身分仍須具有目標資料庫對應的索引或欄位設定權限。

## 秘密

Token、channel secret 與 API key 只透過 Secret Manager 或受控本機環境注入。部署使用明確數字版本，不使用不受控的 `latest`。輪替流程先新增版本、建立 Ready revision、驗證後切流量，再依回退窗口停用舊版本。

## 驗證與優先序

設定在 bootstrap 邊界解析；缺少成組值、型別錯誤或不支援的 environment 必須啟動失敗並指出設定名稱。映像內預設只可用於非機密且安全的值。Cloud Run service configuration 可能與儲存庫部署檔不同，正式操作前依 [Cloud Run 流程](cloud_run.md)讀取目標 revision 的實際 metadata。

## 安全

不得把 secret payload、OAuth URL、驗證碼或 ADC 檔寫入文件、提交或一般 log。公開 channel／LIFF ID 雖非秘密，仍需按環境一致配置，不能當授權證據。

本機以 `DEV_ERROR_DETAILS=1` 診斷時，部分 HTTP 錯誤會向呼叫端回傳底層錯誤訊息。正式環境應保持關閉。[HTTP 錯誤處理](../../backend/internal/transport/http/json.go)

## 摘要啟用條件

沿用 GOOGLE_CLOUD_PROJECT、LINE_MESSAGING_API_CHANNEL_ID、LINE_MESSAGING_API_CHANNEL_SECRET、LINE_MESSAGING_API_CHANNEL_ACCESS_TOKEN、FIRESTORE_DATABASE_ID 與 runtime ADC。 以下 provider、選用的 API key、模型與三項 task 設定全部未設定時，摘要模組不啟用；設定任何一項後則檢查完整性。這是模組部署條件，群組使用時無需再逐一開啟。

| 環境變數                     | 值                                                                                                                                    |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| SUMMARY_PROVIDER             | openai 或 gemini；未設定時沿用 Gemini。                                                                                               |
| OPENAI_API_KEY               | 選用 OpenAI 時，由 Secret Manager 的 openai-api-key 注入。                                                                            |
| GEMINI_API_KEY               | 選用 Gemini 時，由 Secret Manager 注入。                                                                                              |
| SUMMARY_MODEL                | 該 key／專案可使用、支援對應 provider API 的文字模型名稱（OpenAI 使用 Chat Completions、Gemini 使用 generateContent）；不硬編碼版本。 |
| SUMMARY_TASK_QUEUE           | projects/PROJECT_ID/locations/REGION/queues/QUEUE_ID。                                                                                |
| SUMMARY_TASK_URL             | 本服務 https://HOST/internal/summary，不能有 query 或 fragment。                                                                      |
| SUMMARY_TASK_SERVICE_ACCOUNT | Cloud Tasks 發送 OIDC token 使用的專用服務帳戶 email。                                                                                |

[摘要服務設定](../../backend/internal/bootstrap/summary.go)

## 群組天氣查詢

- 部署環境注入 CWA_API_KEY（氣象資料開放平臺會員授權碼）；未設定時回覆尚未設定。 API Key 不放進前端或日誌。此功能不需要 Firestore，不影響出勤的設定。

[使用者分享位置的結果](../design/weather.md#領域規則) · [天氣供應端整合](../architecture/integration.md#ai-與外部資料)

## 聊天室設定人

`group-binding-admin` 是 Authorization 的營運 CLI，負責查詢、指派與撤回 LINE 群組資源綁定資格。實際綁定由 Team 或 Repository 的用例執行。

營運人員先透過獨立管道核實實際群組與使用者，取得驗證工單。USER_ID 使用 Identity 指派的平台 UUID。從 backend 使用受 Firestore IAM 控制的操作身分執行下列指令。查詢會顯示目前 revision，尚無指定時為 none。每次指派、更換或撤回都要使用查得的 revision、工單編號與新的 UUID；結果未知時以完全相同的參數重試。

```bash
../scripts/tooling/go.sh run ./cmd/group-binding-admin -project "$PROJECT" -channel "$CHANNEL" -group "$GROUP" -action inspect
../scripts/tooling/go.sh run ./cmd/group-binding-admin -project "$PROJECT" -channel "$CHANNEL" -group "$GROUP" -action nominate -user "$USER_ID" -expected "$REVISION" -ticket "$TICKET" -request "$REQUEST_ID"
../scripts/tooling/go.sh run ./cmd/group-binding-admin -project "$PROJECT" -channel "$CHANNEL" -group "$GROUP" -action revoke -expected "$REVISION" -ticket "$TICKET" -request "$REQUEST_ID"
```

撤回與更換影響尚未使用的指定。已完成的資源連結由資源管理者解除。稽核時以工單及請求編號關聯營運紀錄和 Firestore 稽核日誌。

## 物件數量事件

設定 `OBJECT_QUANTITY_PUBSUB_TOPIC=projects/<project>/topics/<topic>` 可啟用數量異動投遞。主題須已建立，執行身分須有發布權限。未設定時仍保存數量稽核。[事件設計](../design/object.md#物件數量異動的-pubsub-投遞)

## Identity 雙入口驗證

在 LINE Developers Console 核對所選 Mini App channel 與 Messaging API channel 的 provider ID。僅在兩者確實同屬一個 provider 時，設定所選環境的 `LINE_MINI_APP_DEVELOPING_PROVIDER_ID`、`LINE_MINI_APP_REVIEW_PROVIDER_ID` 或 `LINE_MINI_APP_PUBLISHED_PROVIDER_ID`，以及 `LINE_MESSAGING_API_PROVIDER_ID`。兩個值須為相同的數字識別，並須配置 Firestore。缺少任一值、Firestore 或兩項不符時，啟動會回報配置錯誤。

Cloud Build 以相對應的 `_MESSAGING_API_PROVIDER_ID` 和選用環境的 `_MINI_APP_<環境>_PROVIDER_ID` 傳入設定。在 LINE Developers Console 的 channel 頁面點選上層 Provider，從 Provider 頁網址的 `/provider/<ID>` 取得數字，並核對兩個 channel 都列在該 Provider 下。[實作與切換條件](../design/identity.md#實作進度與切換條件)
