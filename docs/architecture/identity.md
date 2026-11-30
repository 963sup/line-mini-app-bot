# 身分與信任邊界

| 入口              | 驗證憑據與範圍                                                                                                   | 交給用例的身分                                      |
| ----------------- | ---------------------------------------------------------------------------------------------------------------- | --------------------------------------------------- |
| LIFF／公開 HTTP   | Verifier 向 LINE 驗證 ID token，檢查 issuer、登入 channel audience、有效期及 subject                             | 經驗證的 subject 是本人 ID；顯示名稱供介面使用      |
| 瀏覽器 Session    | HTTP Authenticator 先採用可信 context；有 Session Cookie 時走 Session 驗證，其餘走 Bearer。瀏覽器寫入另核對 CSRF | Session 中的 user 與 channel                        |
| Messaging Webhook | 使用設定渠道的 secret 驗證原始 body，再解析事件來源                                                              | 需要本人的指令取事件 user ID；Group ID 只定位聊天室 |
| 背景工作入口      | Google OIDC verifier 驗 audience、指定 service account email 與 email_verified                                   | 受委派的服務身分，任務再核對工作及範圍              |

[HTTP 驗證器](../../backend/internal/transport/http/identity/identity.go) · [LINE 驗證器](../../backend/internal/platform/line/verify.go) · [Webhook](line.md) · [Google 驗證器](../../backend/internal/platform/google/verify.go)

HTTP Adapter 解析 Bearer、Cookie、Origin 與 CSRF 標頭。Bootstrap 驗證部署設定並組裝驗證器；`platform/line/lineid` 驗證使用者及群組 ID 格式。

## Session 生命週期

建立 Session 時產生隨機 token 與 CSRF，store 以 token 雜湊定位紀錄；以新 Session 替換既有 Session 與續期是兩項操作。讀取核對頻道及效期，續期受更新間隔、剩餘期限與絕對期限限制。登出由 Firestore Adapter 在交易內核對渠道與 CSRF，再撤銷 Session。資料庫 TTL 的清理延遲不會延長可用期限。[Session service 與 store](../../backend/internal/platform/authentication/session/) · [公開契約](../../api/contract/identity/identity.yaml)

認證回答本次請求由誰提出。用例再依資源、操作與當前資格裁決；同一人切換導覽範圍不改變成員關係。已進入處理的請求與稍後登出沒有跨用例的全域提交順序。[授權設計](../design/authorization.md)

目前傳遞的 LINE subject 在目標架構由 [Identity](../design/identity.md) 解析為平台 UserID。
