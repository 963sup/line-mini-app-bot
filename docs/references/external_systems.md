# 外部系統

查詢供應商能力與限制時使用下列入口。專案的接入方式見[整合架構](../architecture/integration.md)，版本核對依[第三方文件查證](../standards/documentation.md#第三方文件查證)。

| 系統                                                                          | 主要邊界                                    |
| ----------------------------------------------------------------------------- | ------------------------------------------- |
| [LINE Messaging API](https://developers.line.biz/en/reference/messaging-api/) | 簽章、token、重送、reply token 期限         |
| [LINE MINI App／LIFF](https://developers.line.biz/en/docs/line-mini-app/)     | 後端 token 驗證、channel 對應、真實裝置     |
| [Cloud Run](https://cloud.google.com/run/docs)                                | revision、service account、traffic、timeout |
| Cloud Build／Artifact Registry                                                | immutable image、build identity、供應鏈     |
| [Firestore](https://cloud.google.com/firestore/docs)                          | transaction、index、TTL、IAM                |
| [Cloud Storage](https://cloud.google.com/storage/docs)                        | object name、IAM、版本、保存                |
| [Cloud Tasks](https://cloud.google.com/tasks/docs)                            | OIDC、audience、重試、operation ID          |
| [Secret Manager](https://cloud.google.com/secret-manager/docs)                | 明確版本、最小存取、輪替                    |
| OpenAI／Gemini                                                                | 資料最小化、模型輸出驗證、timeout           |
| CWA                                                                           | API key、供應端錯誤與資料時效               |
| OpenTelemetry／Google Cloud Observability                                     | 敏感資料、label cardinality、版本           |

## 其他官方入口

- LINE 身分與入口：[LIFF 身分資料與後端驗證](https://developers.line.biz/en/docs/liff/using-user-profile/)、[provider 對使用者 ID 的影響](https://developers.line.biz/en/docs/messaging-api/getting-user-ids/)及[開啟 LIFF 與 liff.state](https://developers.line.biz/en/docs/liff/opening-liff-app/)。
- LINE 聊天互動：[Rich Menu](https://developers.line.biz/en/docs/messaging-api/using-rich-menus/)、[群組對話與 Bot 設定](https://developers.line.biz/en/docs/messaging-api/group-chats/)及[Webhook 簽章驗證](https://developers.line.biz/en/docs/messaging-api/verify-webhook-signature/)。
- 建置與映像：[Cloud Build](https://cloud.google.com/build/docs)及[Artifact Registry](https://cloud.google.com/artifact-registry/docs)。
- 模型介面：[OpenAI API](https://platform.openai.com/docs/)及[Gemini API](https://ai.google.dev/gemini-api/docs)。
- 天氣資料：[中央氣象署開放資料平台](https://opendata.cwa.gov.tw/)。
- 可觀測性：[OpenTelemetry](https://opentelemetry.io/docs/)及[Google Cloud Observability](https://cloud.google.com/stackdriver/docs)。
