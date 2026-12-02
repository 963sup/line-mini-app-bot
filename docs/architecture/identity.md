# 身分與信任邊界

| 入口              | 驗證憑據與範圍                                                                                                   | 交給用例的身分                                   |
| ----------------- | ---------------------------------------------------------------------------------------------------------------- | ------------------------------------------------ |
| LIFF／公開 HTTP   | Verifier 向 LINE 驗證 ID token，檢查 issuer、登入 channel audience、有效期及 subject                             | Identity 以 provider 與 subject 解析平台 UserID  |
| 瀏覽器 Session    | HTTP Authenticator 先採用可信 context；有 Session Cookie 時走 Session 驗證，其餘走 Bearer。瀏覽器寫入另核對 CSRF | 核對 Session 渠道後重新解析有效帳號              |
| Messaging Webhook | 使用設定渠道的 secret 驗證原始 body，再解析事件來源                                                              | 事件使用者解析為平台 UserID，Group ID 定位聊天室 |
| 背景工作入口      | Google OIDC verifier 驗 audience、指定 service account email 與 email_verified                                   | 受委派的服務身分，任務再核對工作及範圍           |

[HTTP 驗證器](../../backend/internal/business/identity/internal/adapter/http/identity.go) · [LINE 驗證器](../../backend/internal/platform/line/verify.go) · [Webhook](line.md) · [摘要工作 OIDC 驗證器](../../backend/internal/business/summary/internal/adapter/messaging/cloudtasks/token_verifier.go)

HTTP Adapter 解析 Bearer、Cookie、Origin 與 CSRF 標頭。Bootstrap 驗證部署設定並組裝驗證器；`platform/line/lineid` 驗證使用者及群組 ID 格式。

## Session 生命週期

建立 Session 時產生隨機 token 與 CSRF，store 以 token 雜湊定位紀錄；以新 Session 替換既有 Session 與續期是兩項操作。讀取核對頻道及效期，續期受更新間隔、剩餘期限與絕對期限限制。登出由 Firestore Adapter 在交易內核對渠道與 CSRF，再撤銷 Session。資料庫 TTL 的清理延遲不會延長可用期限。[Session 生命週期](../../backend/internal/business/identity/internal/application/session/) · [Session 儲存](../../backend/internal/business/identity/internal/adapter/firestore/session_store.go) · [公開契約](../../api/contract/identity/identity.yaml)

認證回答本次請求由誰提出。用例再依資源、操作與當前資格裁決；同一人切換導覽範圍不改變成員關係。已進入處理的請求與稍後登出沒有跨用例的全域提交順序。[授權設計](../design/authorization.md)

Bootstrap 核對並注入可信 provider。Identity 的 LINE adapter 將已驗證的 subject 解析為平台 Actor，查詢 LINE 群員時依同一 provider 反查外部 ID。LINE 平台 client 執行憑證與群員協定。[身分轉譯](../../backend/internal/business/identity/internal/adapter/line/accounts.go)

HTTP 與 Bot 以可信 provider 範圍解析 LINE subject。Identity 綁定決定對應的站內 UserID。新 Session 在 v2 儲存格式中分別保存該渠道的 LINE `subject` 和簽發時的站內 `accountId`。Cookie 的讀取與續期在 Firestore 交易內查詢既有綁定及帳號狀態。綁定若在 Session 建立後被改寫，即使仍指向原帳號，原 Cookie 也會失效。兩個時間點都取自 Firestore。新文件省略 `userID`，使舊版可撤銷該 Cookie，使用者需重新登入。僅含舊 `userID` 的文件無法登入或續期，仍可登出並刪除紀錄。新 Session 受簽發時最多八小時的絕對期限限制。[Identity 設計](../design/identity.md) · [Session 文件映射](../../backend/internal/business/identity/internal/adapter/firestore/session_store.go)

登出只讀取 Session 的渠道和 CSRF 雜湊。正確渠道及 CSRF 可撤銷版本未知或已過期的文件。回滾目標若仍以 Session 格式解析作為撤銷前置條件，對不支援的格式可能回報成功卻留下文件。發布前須驗證回滾目標具備相同的撤銷行為。[撤銷交易](../../backend/internal/business/identity/internal/adapter/firestore/session_store.go)

Project 與 Repository 的 Owner 以資源記錄上的類型與站內識別碼定位。個人 Owner 對應 Identity 的 UserID，組織 Owner 對應 Organization 的識別碼。兩個領域的公開 Owner ID 共用 UUID 格式，用例再依資源歸屬與 Membership 當前資格授權。LINE Group ID 用於互動綁定。[共用契約](../../api/contract/common/ownership.yaml) · [Project Owner](../../backend/internal/business/project/internal/domain/entity/project.go) · [Repository Owner](../../backend/internal/business/repository/internal/domain/entity/repository.go)
