# 天氣查詢（Weather）

## 目標、需求與範圍

- **Objective**。依 LINE 群組分享的位置或 MINI App 使用者主動提供的定位查詢官方縣市預報。
- **Requirements**。回覆有效時段的溫度、降雨與官方描述，明示鄰近縣市的近似結果。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                                          |
| -------- | ------------------------------------------------------------------------------------- |
| 業務目的 | 依 LINE 群組分享的位置或 MINI App 使用者主動提供的定位查詢官方縣市預報。              |
| 責任分界 | Weather 提供預報估算，LINE 群組或 MINI App 提供位置輸入，定位診斷和打卡是另外的流程。 |

用例流程：查詢位置預報。

```mermaid
flowchart TD
  input["位置與目前時間"] --> decision{"可對應預報區域且有有效預報？"}
  decision -->|是| accept["回覆適用時段與預報"]
  decision -->|否| reject["回覆位置無法比對或預報不可用"]
```

MINI App 的「工具 → 天氣查詢」在登入者點選查詢後才要求裝置定位。瀏覽器只送出經緯度，後端以相同的 CWA 查詢比對鄰近縣市，回傳適用時段及官方描述。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語     | 在本頁的意思                   |
| ------------ | ------------------------------ |
| 代表點       | 定位到預報區域時使用的參考位置 |
| 預報時段     | 預報資料適用的時間區間         |
| 標準縣市名稱 | 連結位置與官方預報的區域名稱   |
| 有效預報     | 目前時間落在適用時段的資料     |

- **Actor**。分享位置的 LINE 群組使用者、負責回覆的 Bot，以及主動定位的 MINI App 登入者。
- **Resource**。單次位置輸入、標準縣市名稱、代表點與目前預報時段。

## 操作、流程與授權

- **Behavior**。比對縣市或鄰近代表點，查詢有效預報後回覆。
- **Workflow**。使用者在群組分享內建位置，Bot 將查詢結果回傳同一群組。
- **Authorization**。LINE 入口只接已驗證 Webhook 的群組位置事件，私聊位置與一般訊息不進入預報用例。

### 操作與責任邊界

可辨識的縣市地址優先用於比對。找不到相符地址時，在規則指定的距離內找最近的代表點並標示鄰近縣市。查詢直接回覆群組，未保存位置或建立訂閱。

[領域規則](#領域規則) · [LINE 群組入口](model/line_interaction_model.md#群組)

## 業務規則、狀態與例外

- **Business Rules**。優先比對地址縣市，否則使用代表點距離及規定門檻。
- **State**。沒有保存的業務狀態。單次查詢分為收到事件、查得結果或無法回覆。
- **Lifecycle**。查詢從事件到單次回覆結束，無持續訂閱或排程。
- **Exception**。遠端位置無法比對、預報過期或來源錯誤時回覆相應資訊。

### 領域規則

- Bot 在群組收到 LINE 內建「分享位置」訊息後，直接回覆目前有效時段的縣市天氣預報。 私訊位置、地圖網址、一般文字不觸發。沒有名單、訂閱、排程或位置儲存。

- 使用 F-D0047-091 縣市未來一週預報，讀取目前有效的「天氣預報綜合描述」，直接呈現官方溫度、降雨及天氣文字。 先用 LINE 位置地址中的縣市名稱比對（兼容台／臺），代表點距離不得超過 100 公里。 沒有相符地址時，以球面距離選最近的官方代表點，最多 60 公里，回覆明確標示「鄰近縣市預報」。 這是基礎區域近似，不是行政區邊界判定、鄉鎮定位或座標即時觀測；山區與縣市邊界尤其需注意。 不支援的遠端位置、過期預報或上游錯誤不回傳虛構天氣。

[Weather 實作](../../backend/internal/business/weather/)

## 資料、事件與一致性

- **Data**。位置僅用於當次查詢，沒有位置資料庫或訂閱清單。
- **Event**。LINE 位置是輸入事件，預報回覆為交付結果。
- **Consistency**。每次依供應端目前有效資料回覆。沒有領域寫入交易。

## 介面、依賴與時序

- **Interface**。weather.forecast 的 MINI App HTTP 操作與 LINE 分派見清冊。
- **Sequence**。接收群組位置 → 比對代表點及時間 → 取得當前預報 → 回覆適用結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["LINE"]
  n1["Weather"]
  n2["氣象署"]
  n0 -->|"位置輸入"| n1
  mini["MINI App"] -->|"使用者授權定位"| n1
  n1 -->|"目前有效預報"| mini
  n2 -->|"官方預報"| n1
  n1 -->|"對應位置的預報回覆"| n0
```

| 提供方  | 使用方  | 交換的資料或決策   |
| ------- | ------- | ------------------ |
| LINE    | Weather | 位置輸入           |
| 氣象署  | Weather | 官方預報           |
| Weather | LINE    | 對應位置的預報回覆 |

[領域實作](../../backend/internal/business/weather/)

### 實作與驗證入口

[實作與測試](../../backend/internal/business/weather/internal/adapter/line/forecast/)

### 操作與呼叫端清冊

`weather.forecast` 從群組位置事件進入。查 `lineDispatch` 的一般指令及 `events` 的事件契約。MINI App 使用登入保護的 `POST /api/v1/weather/forecasts`，Cookie Session 須通過 CSRF 驗證。座標僅放在 JSON 請求本文，CWA 憑證由伺服器管理。詳見[天氣查詢契約](../../api/contract/weather/forecasts.yaml)。

能力鍵為 `weather.forecast`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

核對群組位置、私聊或地圖 URL 的過濾，以及無效位置與來源失敗。[LINE 天氣測試](../../backend/internal/business/weather/internal/adapter/line/forecast/forecast_test.go)

### 規則驗收對照

| 情境            | 預期結果                                                                             | 證據或完成條件                                                                                                                                                          |
| --------------- | ------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| LINE 事件與例外 | 只處理可回覆的群組位置訊息，無法比對及上游錯誤回傳相應訊息。                         | [測試原始碼](../../backend/internal/business/weather/internal/adapter/line/forecast/forecast_test.go)中的 `TestWeatherOnlyGroupLocation`、`TestWeatherFailureReplies`   |
| 資料來源與時段  | 以當下有效的區域預報回覆。無效座標、無適用資料或過期預報不得當作有效結果。           | [測試原始碼](../../backend/internal/business/weather/internal/adapter/cwa/forecast/cwa_test.go)中的 `TestLookupRejectsInvalidCoordinates`、`TestSelectRegionalForecast` |
| MINI App 查詢   | 從工具選單進入，主動定位後顯示縣市、近似標記、臺灣時間與官方描述。拒絕定位時可重試。 | [頁面測試](../../frontend/miniapp/tests/weather.test.tsx) · [HTTP 測試](../../backend/internal/business/weather/internal/adapter/http/forecast_test.go)                 |
| 正式整合        | 在正式 LINE 測試群組分享支援區域及區域外的位置，對照正式預報內容。                   | **待正式驗收**。須有 LINE 測試群組及已設定的天氣來源。                                                                                                                  |
