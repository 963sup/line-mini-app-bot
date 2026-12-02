# 工作日誌

## 目標、需求與範圍

- **Objective**。保存以工作庫或歷史群組為範圍的工作日誌。
- **Requirements**。支持建立與查閱，並保有可辨認的工作名稱快照。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                         |
| -------- | ---------------------------------------------------- |
| 業務目的 | 保存以工作庫或歷史群組為範圍的工作日誌。             |
| 責任分界 | 新版寫入以儲存庫為主，歷史群組資料留在既有讀取範圍。 |

用例流程：發布庫內工作日誌。

```mermaid
flowchart TD
  input["操作者、主庫與工作列引用"] --> decision{"主庫可寫且來源引用符合範圍？"}
  decision -->|是| accept["保存日誌及來源名稱快照"]
  decision -->|否| reject["拒絕不合格的寫入"]
```

Journal 擁有發佈後的工作日誌。新稿以儲存庫為主範圍，舊群組日誌保留歷史讀取入口。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| 工作列   | 日誌中記錄工作的一項明細     |
| 來源引用 | 明細所連結的專案、空間或物件 |
| 主庫     | 日誌發布時的歸屬工作庫       |
| 名稱快照 | 提交時保存的來源顯示名稱     |

- **Actor**。有庫權的撰寫者及讀者，或符合歷史群組讀取資格者。
- **Resource**。已發布日誌、工作列與引用的 Repository、Project、Object 或 Space。

## 操作、流程與授權

- **Behavior**。發佈日誌、列出及讀取日誌，讀取時重查來源。
- **Workflow**。選主庫和工作日期、準備工作列、提交並在 Feed 或 Dashboard 切換範圍。
- **Authorization**。提交需主庫寫權，讀取舊群組及內容引用各自檢查。

### 操作與責任邊界

發佈交易核對主庫寫權並保存名稱快照。讀取時核對當前來源存取權，來源不可見時保留工作列並遮蔽相關資訊。

[領域規則](#領域規則) · [持久化與交易](../architecture/persistence.md)

## 業務規則、狀態與例外

- **Business Rules**。發佈交易保存名稱快照，來源不可見時遮蔽引用資訊。
- **State**。撰寫表單由前端維護，已發布資料依現行讀取契約使用。
- **Lifecycle**。新稿完成後建立日誌。既有群組日誌可歷史查閱。
- **Exception**。缺少主庫或使用 groupId 建立時拒絕，引用失去讀權時保留工作列。

### 領域規則

新版已支援從儲存庫建立與查閱。發表時，Firestore 交易核對主庫啟用狀態、擁有者與操作者當前的 Write 以上權限。單獨的組織會員資格不足以發表。歷史群組日誌在讀取資料的交易內核對聊天室綁定、Team 狀態與正式會員資格，跨群組清單逐群核對。含專案引用的發表與重送在寫入交易內核對來源專案與目前歸屬資格。建立 API 只接受 `repositoryId`，傳入 `groupId` 或缺少主庫會被拒絕。Feed 與 Dashboard 可切換為儲存庫和工作日期。日誌可複製僅含入口的連結，直接發送群組摘要與正式渠道驗收仍待接線。撰寫時可另選群組查詢[出勤參考](attendance.md#領域規則)。

[Journal 實作](../../backend/internal/business/journal/)

## 資料、事件與一致性

- **Data**。Journal 保存日誌與快照，來源領域保存原資源。
- **Event**。現有發佈操作保存日誌與收據。直接發送群組摘要仍待接線。
- **Consistency**。交易核對主庫與名稱快照，舊資料的 payload 讀取沿用相容處理。

## 介面、依賴與時序

- **Interface**。建立、清單和詳情操作與前端入口見清冊。
- **Sequence**。選主庫 → 驗權 → 交易讀取名稱及保存 → 查閱時再次過濾引用。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Attendance"]
  n1["日誌撰寫者"]
  n2["Project"]
  n3["Journal"]
  n4["Object"]
  n5["Repository"]
  n6["GroupCatalog"]
  n0 -->|"出勤參考"| n1
  n2 -->|"CheckReference 專案引用查驗"| n3
  n4 -->|"ReferenceName 物件名稱"| n3
  n5 -->|"主庫存取資格與 Space 名稱"| n3
  n6 -->|"歷史群組目錄與群組資格"| n3
```

| 提供方       | 使用方     | 交換的資料或決策            |
| ------------ | ---------- | --------------------------- |
| Attendance   | 日誌撰寫者 | 出勤參考                    |
| Project      | Journal    | CheckReference 專案引用查驗 |
| Object       | Journal    | ReferenceName 物件名稱      |
| Repository   | Journal    | 主庫存取資格與 Space 名稱   |
| GroupCatalog | Journal    | 歷史群組目錄與群組資格      |

[公開業務契約](../../backend/internal/business/journal/operations.go) · [來源查詢介面](../../backend/internal/business/journal/internal/application/query/references.go) · [服務接線](../../backend/internal/bootstrap/journal.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/journal/journals.yaml) · [實作與測試](../../backend/internal/business/journal/internal/adapter/firestore/)

### 操作與呼叫端清冊

`journal` 對應建立、清單與詳情。撰寫與內容工作區的直接呼叫各自列入 `consumers`，使用端也可從清冊找到歷史群組日誌的同一讀取入口。

能力鍵為 `journal`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力      | 契約                                                   | 傳輸介面                                                                        | 業務規則或用例                                                |
| --------- | ------------------------------------------------------ | ------------------------------------------------------------------------------- | ------------------------------------------------------------- |
| `journal` | [請求與回應](../../api/contract/journal/journals.yaml) | [入口](../../backend/internal/business/journal/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/journal/operations.go) |

## 驗收案例與待決事項

驗收涵蓋發佈、範圍分頁與今日及明日的引用遮蔽。[日誌整合測試](../../backend/internal/business/journal/internal/adapter/firestore/store_test.go)

### 規則驗收對照

| 情境           | 預期結果                                                                             | 證據或完成條件                                                                                                                            |
| -------------- | ------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------- |
| 新稿發佈與分頁 | 在主庫發佈後按範圍與工作日期查閱，不混入其他範圍。                                   | [測試原始碼](../../backend/internal/business/journal/internal/adapter/firestore/store_test.go)中的 `TestPublishingAndScopedPagination`    |
| 舊群組資料相容 | 舊與新版 payload 均能解碼並保留正確的識別。                                          | [測試原始碼](../../backend/internal/business/journal/internal/adapter/firestore/payload_test.go)中的 `TestPayloadCompatibility`           |
| 引用遮蔽       | 沒有來源資格時，今日與明日工作列皆不洩露受限引用。                                   | [測試原始碼](../../backend/internal/business/journal/internal/adapter/firestore/store_test.go)中的 `TestReferenceRedactionCoversBothDays` |
| 正式渠道       | 由 LINE 啟動撰寫並確認現行發布結果與可分享入口。群組摘要發送依上文的待接線範圍處理。 | **待正式驗收**。需測試群組及正式渠道。                                                                                                    |
