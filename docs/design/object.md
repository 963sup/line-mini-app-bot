# 工程物件

庫內物件詳情、列表（含子物件）、數量歷史及庫內範本列表與詳情均以讀取資料的 Firestore 交易重新驗證該庫 Read。物件列表及詳情回傳的編輯能力同時要求建立者身分與目前庫 Write。個人範本依使用者身分定界。

## 目標、需求與範圍

- **Objective**。管理同庫工程物件、階層、數量及可套用範本。
- **Requirements**。提供物件建立與更新、範本套用、文件覆核與數量異動投遞。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                            |
| -------- | ----------------------------------------------------------------------- |
| 業務目的 | 管理同庫工程物件、階層、數量及可套用範本。                              |
| 責任分界 | Object 擁有物件及範本。Project 和 Journal 僅引用，Space 歸 Repository。 |

用例流程：調整物件數量。

```mermaid
flowchart TD
  input["庫、物件、版本及數量異動"] --> decision{"資格與目前版本符合？"}
  decision -->|是| accept["提交數量與歷史，啟用發布時同存待送事件"]
  decision -->|否| reject["拒絕更新並保留原數量"]
```

Object 擁有儲存庫內的物件及子物件，也管理個人與庫內範本。父子物件各自維護識別、數量、完成數及版本。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| 工程物件 | 庫內可記錄數量並被引用的項目 |
| 範本     | 用於建立物件結構的定義       |
| 數量歷史 | 物件歷次已提交的數量異動     |
| eventId  | 同一數量事件重送時沿用的識別 |

- **Actor**。庫協作者、具資格的物件操作者、個人範本持有人及整合訂閱者。
- **Resource**。物件樹、數量、版本、範本及套用收據。

## 操作、流程與授權

- **Behavior**。建立更新物件、建立或使用範本，覆核文件後提交選取項目。
- **Workflow**。確認來源與目標庫，覆核節點後套用，確定提交後才由背景工作發送數量事件。
- **Authorization**。依操作核對目標庫、範本歸屬及版本。

### 操作與責任邊界

建立及更新須核對目標庫與操作資格。套用範本會建立獨立的物件樹。數量異動在交易中保存，提交後投遞事件。

[領域規則](#領域規則) · [範本版本與套用](#物件範本版本與套用) · [數量異動投遞](#物件數量異動的-pubsub-投遞)

### 物件範本版本與套用

#### 範本版本與操作權限

| 操作       | 已實作的行為                                                                                                             |
| ---------- | ------------------------------------------------------------------------------------------------------------------------ |
| 準備草稿   | 登入者可從文件或施工條件取得可編修的個人範本草稿。這一步只回傳草稿，使用者確認儲存後才建立範本。                         |
| 建立與查詢 | 個人範本與本庫範本皆從 v1 開始。持有人可列出自己的範本，儲存庫成員可列出及讀取本庫範本。                                 |
| 發布新版   | 個人範本持有人可提交同一範本 ID 和起始版本，發布下一版。起始版本過期時回傳 `409 version_conflict`。本庫範本目前只有 v1。 |
| 套用範本   | 本庫範本限同庫套用。個人範本持有人可將目前版本套用到有建立權限的目標庫。後端一次建立整棵樹，物件保留建立時的來源版本。   |

操作者取自已驗證的 Session 或 Bearer 憑證。列表每頁最多 20 筆，游標綁定操作者與查詢範圍。新的個人範本套用請求省略版本時預設為 v1，選到過期版本須重新選取。已成功的請求以原鍵及原內容重送時，即使範本已改版，仍回傳原結果。套用成功會回傳根物件 ID、所有新物件 ID 與父子關係。

[範本契約](../../api/contract/object/objects.yaml)

#### 節點與樹的限制

- 範本名稱最多120字。節點 ID 在版本內唯一，為1至64字的英數、底線或連字號。每版只有一個根節點，其餘父節點必須存在，所有節點都可從根抵達，禁止循環。節點清單順序保留在版本與套用結果中；一般 Object 列表仍沿用既有排序。
- 正式範本每棵樹最多 100 個節點，正規化後的建立內容 JSON 最多 48,000 UTF-8 bytes。建立與改版的 HTTP 本體上限為 64 KiB。文件草稿請求另有上傳大小限制。限制確保快照、收據與整棵樹能在單次交易內處理。
- 節點保存名稱，可帶說明、類型與單位。本庫範本可保存預設數量，個人範本在套用時才填寫本次數量。應用層沿用 Object 的精確數量驗證。帶數量的施作需有單位，建立時完成數為 0。範本不保存實際完成數、施工日誌或驗收結果。
- 選填的父 Object 必須屬於目標儲存庫。套用時重新配置所有 ID 與父連結，根連至選填父節點；未提供即建立新根。
- 每個 Object 保存不可修改的 `templateId`、`templateVersion`、`templateNodeId`。後續修改進度或內容保留來源，不會改動範本或另一棵實例樹。

[範本驗證](../../backend/internal/business/object/internal/domain/service/template.go)

#### 選取工序與確認建立

1. 從側邊欄「工具 → 物件範本」開啟獨立頁面，瀏覽、從空白或文件建立個人範本，也可由單一工項推導工序，不需先選儲存庫。範本操作目前集中在側邊欄工具；儲存庫的「物件」分頁只呈現物件操作。
2. 選擇「使用範本」後，獨立工具才載入可存取的目標儲存庫供選擇，並在同一面板開啟可編輯的「本次建立清單」。使用者可改名、填寫數量、調整單位或移除不適用的工序。移除父工序前顯示會一併移除的子工序，並允許復原。本次調整只用於這次建立。
3. 按「建立 N 個物件」才送出確認後的樹，數字包含實際會建立的根物件。後端核對範本持有人與目標 Repository 的建立權限，驗證最終樹並原子寫入。若結果未知，以同一個重試鍵及同一份請求重試，已成功時回傳原建立結果。

編輯本次清單時，保留節點沿用原父子關係。前端沿用同一面板及既有表單元件。填寫、移除、復原與計數在本機草稿內完成，按確認才提交。

#### 文件辨識、覆核與知識回饋

| 階段           | 現行契約與資料                                                                                                                       | 尚待產品決定                                     |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------ |
| 文件輸入與辨識 | Object 先核對操作者與儲存庫，再委派文件 adapter。候選回傳名稱、引文、可用頁面位置及選填欄位。                                        | 檔名與頁碼無法唯一識別文件修訂版。               |
| 覆核與建立     | 使用者選擇候選、修改名稱、確認後逐筆建立。批次建立保存名稱、引文、來源檔名及位置，沿用每列建立鍵。個人範本另有獨立的版本與套用流程。 | 尚無長期保存原始候選與使用者修正差異的契約。     |
| 修正回饋與沉澱 | 目前可回看正式物件及已保存的來源欄位。物件修訂紀錄可追蹤建立之後的修改。                                                             | 尚無回饋核准、知識版本、後續辨識取用或效果評估。 |

若確認要支援知識復用，最小切片可由 Object 保存經同意的欄位修正，連結來源版本、原值、採用值、證據、覆核者與儲存庫。只有經具權限者驗證並發布的版本才可用於該範圍的後續辨識。以保留樣本比較採用前後正確率及人工修正量，並驗證撤回後停止使用。Knowledge 對應已發布知識的可見性與版本，Agent 對應候選判讀，Workflow 對應核准順序，Operations 對應受權執行；此設計尚未引入這四個服務、對外 API 或持久化結構。

重整或離開頁面後，同一分頁的已登入使用者重新選擇原儲存庫，即可用原建立鍵重試已確認的批次。分頁暫存只含待送或結果未確認的建立請求，已確認項目會移除；關閉分頁可能清除暫存。

## 業務規則、狀態與例外

- **Business Rules**。父子各自保存數值，套用結果為獨立樹，欄位與節點限制見下方規則。
- **State**。範本版本與物件版本分開。待送事件有自己的交付狀態。
- **Lifecycle**。範本修訂後可再套用，物件可獨立更新，待送紀錄在交付成功後清除。
- **Exception**。驗證或寫入失敗時依交易回滾，交付失敗保留待送事件。

### 領域規則

父物件與子項都是同一個儲存庫內的 `Object`。子項透過 `parentId` 指向父物件，兩者分別維護數量、單位、完成數與版本。

- 使用 `GET /api/v1/repositories/{repositoryId}/objects?parentId={id}` 分頁列出直接子項。
- 建立子項使用 `POST /api/v1/repositories/{repositoryId}/objects`，在請求本文帶入 `parentId`。編輯子項使用其自身的 Object ID 與版本。
- 專案與工作日誌都引用子項自己的 Object ID。

ObjectTemplate 是 Object 領域內的獨立聚合。本庫範本歸屬單一儲存庫，個人範本歸屬持有人。套用範本時，應用層依確認的節點建立獨立的 Object 樹。

[物件範本版本與套用](#物件範本版本與套用) · [Object 實作](../../backend/internal/business/object/)

## 資料、事件與一致性

- **Data**。物件、版本歷史、收據與待送事件依操作保存。數量在事件本文維持字串。
- **Event**。數量異動發布 object.quantity_changed，事件契約與舊訊息相容見下方。
- **Consistency**。寫入交易保護資格、版本與收據。發布可能重送，同一事件沿用 `eventId`，由訂閱端去重。

### 提交與發布

Object 的 `object.quantity_changed` 以 Pub/Sub 屬性傳遞 `eventId`、`type` 與 `schemaVersion=1`。payload 的 `Version` 是物件版本，`OccurredAt` 是該次修訂時間。舊待送紀錄缺少時間時使用與修訂同一交易建立的 outbox 文件建立時間。既有訊息可能缺少版本屬性與時間，讀取端應按舊格式處理。訂閱者依事件 ID 去重；需要追查操作者時，依資源與版本查閱受授權的變更歷程，事件本身省略個人身分。

啟用外部投遞時，物件、版本歷史與待送事件在同一筆交易提交。[設定](../operations/configuration.md#物件數量事件) · [投遞與恢復](../architecture/execution.md#數量事件投遞) · [整合事件規範](../standards/backend.md#事件契約)

### 物件數量異動的 Pub/Sub 投遞

待送文件的識別須符合渠道、工作庫、物件及修訂版本。單筆發布須取得一個有效的訊息 ID。清除時以原讀取版本作為 Firestore 刪除條件，發布期間被替換的文件保留待送。

發布端將一筆事件序列化為 UTF-8 JSON，再以標準 Base64 編碼，放入 Pub/Sub REST 發布請求的 `messages[].data`。同一則訊息的 `attributes.type` 固定為 `object.quantity_changed`，`attributes.eventId` 是該次異動的穩定防重鍵。直接處理 REST 資料時先解 Base64；若訂閱端 SDK 已提供訊息本文的 bytes，直接解析 JSON 即可。[發布實作](../../backend/internal/business/object/internal/adapter/messaging/publisher.go)

以下是解碼後的完整本文範例。欄位名稱大小寫須與範例一致；`Version` 是物件修訂版號，型別為整數，異動前後數量則為字串。[事件型別](../../backend/internal/business/object/internal/domain/event/quantity_changed.go)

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

## 介面、依賴與時序

- **Interface**。物件、範本、PDF 擷取及 LINE 範本入口見清冊，Pub/Sub 本文規格見下方。
- **Sequence**。核對資格及輸入 → 交易提交物件、歷史與待送資料 → 背景投遞 → 成功後清除待送項。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Object"]
  n2["Pub/Sub"]
  n3["Project"]
  n4["Journal"]
  n0 -->|"庫權與空間範圍"| n1
  n1 -->|"已提交的數量事件"| n2
  n1 -->|"ProjectReference 工程物件來源引用"| n3
  n1 -->|"ReferenceName 物件名稱"| n4
```

| 提供方     | 使用方  | 交換的資料或決策                  |
| ---------- | ------- | --------------------------------- |
| Repository | Object  | 庫權與空間範圍                    |
| Object     | Pub/Sub | 已提交的數量事件                  |
| Object     | Project | ProjectReference 工程物件來源引用 |
| Object     | Journal | ReferenceName 物件名稱            |

[領域實作](../../backend/internal/business/object/) · [消費端介面](../../backend/internal/business/object/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/object/objects.yaml) · [實作與測試](../../backend/internal/business/object/internal/adapter/firestore/)

### 操作與呼叫端清冊

`object` 對應物件、範本及相關操作，文件辨識覆核畫面也是建立物件的呼叫端。`object.poppler` 是獨立的 PDF 文字擷取能力。個人範本的 LINE 入口見 `lineDispatch` 的 `object`。

能力鍵為 `object`、`object.poppler`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力     | 契約                                                 | 傳輸介面                                                                       | 業務規則或用例                                                                  |
| -------- | ---------------------------------------------------- | ------------------------------------------------------------------------------ | ------------------------------------------------------------------------------- |
| `object` | [請求與回應](../../api/contract/object/objects.yaml) | [入口](../../backend/internal/business/object/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/object/internal/domain/entity/object.go) |

## 驗收案例與待決事項

驗收驗證有效套用、失敗回滾與獨立範本版本。[範本整合測試](../../backend/internal/business/object/internal/adapter/firestore/templates_test.go)

### 驗收案例

- 以「XX 電力系統」驗證多層工序。甲案移除接地測試、填入線材用量後建立，讀回的名稱、數量、單位與階層須符合最後確認的清單。乙案仍從包含接地測試、數量留空的原範本開始。
- 從文件建立時，核對跨行工項與不同分類下的同名工項。名稱裡的「6組」不能取代同列的「12 式」。儲存後確認數量留空。取消或辨識失敗時不得建立範本或物件。
- 其他使用者不得讀取或使用該個人範本。持有人無權在目標庫建立時不得寫入。確認前零物件寫入，成功請求重試不得建立第二棵樹。

[套用與交易測試](../../backend/internal/business/object/internal/adapter/firestore/templates_test.go)

### 規則驗收對照

| 情境               | 預期結果                                                                       | 證據或完成條件                                                                                                                                                                            |
| ------------------ | ------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 範本成功與失敗回滾 | 有效套用建立獨立物件樹。緩衝寫入後失敗時無部分物件提交。                       | [測試原始碼](../../backend/internal/business/object/internal/adapter/firestore/templates_test.go)中的 `TestEmulatorTemplateClosedLoop`、`TestEmulatorTemplateRollbackAfterBufferedWrites` |
| 文件覆核邊界       | 候選查詢核對 scope，且成功取得候選時不建立物件。後續建立是獨立操作。           | [測試原始碼](../../backend/internal/business/object/internal/adapter/http/routes_test.go)中的 `TestCandidateRouteChecksScopeAndDoesNotCreate`                                             |
| 數量異動重送       | 已提交修訂的待送事件發布失敗時保留，再用相同事件 ID 重送。                     | [測試原始碼](../../backend/internal/business/object/internal/adapter/firestore/store_test.go)中的 `TestQuantityOutboxRetriesCommittedRevision`                                            |
| 正式事件訂閱       | 以相同事件 ID 重送時，訂閱端只處理一次。舊版資料缺少時間或版本屬性時仍可讀取。 | **待正式驗收**。使用實際 Pub/Sub 及訂閱端。                                                                                                                                               |
