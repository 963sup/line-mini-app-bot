# 事件模型

事件表示已發生且值得其他流程知道的事實；Command 表示意圖。兩者不得用相同名稱或 payload 混用。

物件修訂是業務事實，對外發布的數量異動是整合契約。LINE 入群是平台觀測，摘要排程是工作命令，推送是通知。稽核保存誰做過哪個操作，收據用於核對重送；各自依用例需求保存。

## 探索可見性與主題異動（提案）

Identity 記錄個人檔案可見性異動，Repository 記錄儲存庫可見性及主題關聯異動。稽核保存資源、行為人、時間及前後狀態。有效變更與稽核在同一交易保存。相同請求重送不得產生第二筆異動，寫入失敗不得留下成功紀錄。

若日後使用非同步索引，索引依資源版本處理重複及亂序事件。搜尋回應仍以來源領域當下的讀權為準。 [Search](search.md) · [狀態轉換](state_transition.md)

## 提交與發布

Object 的 `object.quantity_changed` 以 Pub/Sub 屬性傳遞 `eventId`、`type` 與 `schemaVersion=1`。payload 的 `Version` 是物件版本，`OccurredAt` 是該次修訂時間。舊待送紀錄缺少時間時使用與修訂同一交易建立的 outbox 文件建立時間。既有訊息可能缺少版本屬性與時間，讀取端應按舊格式處理。訂閱者依事件 ID 去重；需要追查操作者時，依資源與版本查閱受授權的變更歷程，事件本身省略個人身分。

啟用外部投遞時，物件、版本歷史與待送事件在同一筆交易提交。[設定](../operations/configuration.md#物件數量事件) · [投遞與恢復](../architecture/execution.md#數量事件投遞) · [整合事件規範](../standards/backend.md#事件契約)

## 物件數量異動的 Pub/Sub 投遞

發布端將一筆事件序列化為 UTF-8 JSON，再以標準 Base64 編碼，放入 Pub/Sub REST 發布請求的 `messages[].data`。同一則訊息的 `attributes.type` 固定為 `object.quantity_changed`，`attributes.eventId` 是該次異動的穩定防重鍵。直接處理 REST 資料時先解 Base64；若訂閱端 SDK 已提供訊息本文的 bytes，直接解析 JSON 即可。[發布實作](../../backend/internal/business/object/adapter/messaging/publisher.go)

以下是解碼後的完整本文範例。欄位名稱大小寫須與範例一致；`Version` 是物件修訂版號，型別為整數，異動前後數量則為字串。[事件型別](../../backend/internal/business/object/domain/event/quantity_changed.go)

```json
{
  "OccurredAt": "2026-11-30T01:02:03Z",
  "ChannelID": "1234567890",
  "RepositoryID": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "ObjectID": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
  "Version": 2,
  "Change": {
    "BeforeQuantity": "10",
    "BeforeUnit": "組",
    "AfterQuantity": "12.5",
    "AfterUnit": "組"
  }
}
```
