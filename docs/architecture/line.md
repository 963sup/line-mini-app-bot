# LINE 技術整合架構

Messaging API 將聊天室事件送入後端，也接受回覆與推送。LINE MINI App 是另一個輸入端：使用者從私聊 Rich Menu 或群組訊息的深層連結開啟頁面，透過同一套公開 HTTP API 操作資源。兩個入口各自驗證輸入，再由負責該能力的業務用例決定結果。[使用者旅程](../design/line_interaction_model.md) · [互動規範](../standards/line_interactions.md) · [使用者指令](../references/line_commands.md)

## 入口與信任邊界

- **Webhook。** `POST /webhooks/line/{channel}` 由 Bootstrap 按 Messaging channel 設定註冊。Transport 限制原始請求為 1 MiB，以該渠道的 secret 驗證簽章後才分派事件。簽章證明事件來源；需要操作者的指令另從事件的使用者來源取 ID。[Webhook](../../backend/internal/transport/line/webhook.go)
- **MINI App。** LIFF ID 用於啟動前端。後端向 LINE 驗證 ID token，核對 issuer、登入渠道 audience、到期時間與 subject；驗證後的 subject 成為 `identity.User.ID`。HTTP Identity 處理 Bearer、Session 建立、更新與登出。瀏覽器使用 Session Cookie，變更操作另驗 CSRF。前端傳入的名稱、群組參數與導覽偏好僅提供顯示或查詢情境。[Verifier](../../backend/internal/platform/line/verify.go) · [HTTP Identity](../../backend/internal/transport/http/identity/) · [身分契約](../../api/contract/identity/identity.yaml)
- **識別與資格。** Messaging Channel ID 界定渠道設定與聊天室資料範圍；LINE Group ID 定位外部聊天室及群員查詢。該查詢比對回傳的 LINE User ID，區分非成員與供應端不可用。Binding 將聊天室解析為獨立 Team ID 或 Repository ID。用例依正式 Membership、Ownership 與具名操作檢查資源資格，群員查詢只能回答指定使用者是否仍在聊天室。[群員查詢](../../backend/internal/platform/line/membership.go) · [資源關係](../design/resource_model.md) · [授權](../design/authorization.md)

## 依賴方向與用例接入

Bootstrap 組裝 SDK client、設定、Handler 與用例。Transport 擁有通訊協定；各領域的 LINE 或 HTTP 輸入 Adapter 將來源、參數與請求識別轉成 Application 呼叫。Application 協調 Domain 規則與消費端所需的 Port，由 Firestore Adapter 或平台實作提供交易、查詢與交付。SDK 的事件與訊息型別留在邊界，核心接收自己的命令與值。[組裝入口](../../backend/internal/bootstrap/line.go) · [領域與 Adapter](../../backend/internal/business/) · [架構邊界](boundaries.md)

私聊指令可直接呼叫用例，例如 Membership 的 LINE Handler 將來源使用者、事件 ID 與邀請碼傳給 `Accept`。導覽型入口則只回傳連結。群組 Flex 帶入聊天室情境，Rich Menu 提供個人入口，兩者都可開啟同一個 MINI App 資源畫面，再由 HTTP Handler 驗證本人並執行同一項資源操作。[Membership 用例](../../backend/internal/business/membership/application/invitations.go) · [導覽](../../backend/internal/transport/line/navigation/) · [公開契約](../../api/contract/openapi.yaml)

## 事件分派與群組觀測

每批已驗簽事件共用五秒期限，逐件依下列順序處理。[分派實作](../../backend/internal/transport/line/webhook.go)

1. 優先 Handler 認領事件後結束該事件的處理。
2. 其餘事件解析一次共用 GroupEvent。Team 與 Repository Observer 各自提交連線狀態與事件水位，Bot 離群保留業務資源及既有連結。
3. 一般 Handler 依註冊順序匹配，將用例結果轉成回覆或導覽入口。

收到 Join、一般訊息或重新加入，只提供平台觀測。Team 可獨立建立；Repository 建立指令明選 User 或 Organization Owner。連結走明確的資源操作，由後端驗證聊天室側證據及資源管理資格，再於交易中核對目前狀態。解除由現任資源管理者提出，Bot 離群後仍可執行。[群組事件](../../backend/internal/transport/line/group.go) · [資料模型](../design/data_model.md) · [設定人操作](../operations/configuration.md#聊天室設定人)

## 訊息交付與重送

Webhook Handler 或 Observer 失敗可回傳 503，先前已處理的事件也可能隨整批重送。寫入用例須使用自己的交易、事件水位或收據辨識重放。業務提交與 LINE 回覆是兩個不同結果；回覆失敗是否要求重送取決於 Handler 的 `RetryOnSendFailure`，重送時已失效的 reply token 無法再完成回覆。[Webhook](../../backend/internal/transport/line/webhook.go)

平台封裝 SDK 的 Reply 與 Push，傳遞呼叫端 context。背景摘要交付沿用同一操作的 retry key，LINE 回傳重複接受的 409 時視為已接受；此結果只描述供應端接受請求。[Messaging](../../backend/internal/platform/line/messaging.go) · [摘要交付](../../backend/internal/business/summary/adapter/line/summary_delivery.go)

## Rich Menu 發布

Navigation 定義選單及 alias 動作。獨立發布工作比對遠端定義與圖片、上傳並切換 alias 或預設選單；重置限於受管理的選單。發布使用自己的憑證設定與期限，與常駐 Webhook 的事件處理分開。點選 URI 開啟 MINI App；切頁 postback 只帶導覽狀態。[選單定義](../../backend/internal/transport/line/navigation/rich_menu.go) · [發布實作](../../backend/internal/platform/line/richmenu/)

## 擴充與持續驗收

新增業務指令時，在領域 Adapter 轉譯輸入並呼叫用例，由 Bootstrap 注入依賴並註冊 Handler。宣告 Owner、固定指令、別名與 postback action 供啟動時檢查衝突；帶參數的實際匹配仍由 Handler 負責。以簽章請求驗證路由、回覆與未知輸入。[擴充測試](../../backend/internal/bootstrap/line_extension_test.go)

架構測試約束 SDK、訊息發送與 postback 解析的位置，並檢查 Platform、Transport 和跨領域 Adapter 的 import 方向。交易、瀏覽器與真實渠道分層驗收，實機確認 LIFF 登入、Rich Menu 與訊息交付。[架構測試](../../backend/line_interaction_architecture_test.go) · [驗證流程](../workflows/verification.md)
