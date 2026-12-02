# 討論

## 目標、需求與範圍

- **Objective**。讓庫內成員以主題與留言保存協作對話。
- **Requirements**。提供有範圍的主題與留言讀寫及分頁。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                       |
| -------- | ------------------------------------------------------------------ |
| 業務目的 | 讓庫內成員以主題與留言保存協作對話。                               |
| 責任分界 | Discussion 管理自身內容，Repository 管理庫權，Project 可引用主題。 |

用例流程：將標籤加到討論。

```mermaid
flowchart TD
  input["討論識別、庫、標籤識別及版本"] --> decision{"具分類權且標籤屬於同庫？"}
  decision -->|是| accept["由 Discussion 保存分類關係"]
  decision -->|否| reject["拒絕跨庫或無權分類"]
```

Discussion 擁有工作庫內的討論主題與留言。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| 主題     | 庫內可供留言與引用的討論資源 |
| 留言     | 隸屬單一主題的回應           |
| 分類指派 | 討論對同庫標籤定義的引用     |
| 編號     | 伺服器在庫範圍配置的內容編號 |

- **Actor**。有庫權的讀者、作者及編輯操作者。
- **Resource**。同庫 Discussion 與其留言，伺服器配置 ID、編號與作者。

## 操作、流程與授權

- **Behavior**。列出、讀取、建立與更新主題及留言。
- **Workflow**。選擇儲存庫與主題後讀取分頁，送出內容時使用對應的建立鍵或版本。
- **Authorization**。讀取與寫入各自核對當前庫權。Triage 以上可做分類，主題內容及留言內容各受作者規則限制。

### 操作與責任邊界

存取依儲存庫範圍判定。建立以重送鍵保護，編輯須校驗版本。新增留言時，主題內容版本維持原值。

[領域規則](#領域規則) · [資源編號](data_model.md#儲存庫共用資源編號) · [留言契約](../../api/contract/discussion/comments.yaml)

## 業務規則、狀態與例外

- **Business Rules**。字數、本文格式及排序見領域規則。
- **State**。主題內容版本和留言更新分開。
- **Lifecycle**。主題與留言建立後各自更新，建立時保存穩定身分。
- **Exception**。無效游標、內容、版本或權限依契約拒絕。空搜尋頁仍可有下一頁。

### 領域規則

- 主題 title 去除首尾空白後 1–120 字元，body 最多 8000 字元；留言 body 去除首尾空白後 1–4000 字元。以 Unicode 字元計算。JSON 上限 65536
  bytes，不接受未知欄位；作者、ID、number、時間由伺服器取得。所有建立操作必須提供 Idempotency-Key，所有編輯操作必須提供 expectedVersion。

#### 討論與留言分頁

- 討論依共用 number 遞減，一頁掃描二十筆候選後依標題搜尋；允許空頁續查。留言依 createdAt 及 ID 遞增分頁，每頁二十筆；新增留言不改主題內容版本。兩者皆有範圍綁定游標，
  前端不以單頁資料推算總數。

[Discussion 實作](../../backend/internal/business/discussion/)

## 資料、事件與一致性

- **Data**。Discussion 擁有主題及留言，串接 Repository 共用編號。
- **Event**。現行新增留言獨立於主題內容版本異動；目標由 Discussion 發出已提交的主題、留言或互動事件，是否通知由 Notification 的收件政策判斷。
- **Consistency**。建立用重送鍵，更新校驗版本。游標限定查詢範圍。

## 介面、依賴與時序

- **Interface**。HTTP 操作、分類骨架與前端使用端見清冊。
- **Sequence**。辨識庫與操作者 → 驗權 → 依游標讀取或在交易中建立及更新 → 回傳結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Discussion"]
  n2["Label"]
  n3["Project"]
  n0 -->|"庫權與資源編號"| n1
  n2 -->|"同庫標籤查驗"| n1
  n1 -->|"CountRepositoryDiscussions 討論數"| n0
  n1 -->|"ProjectReference 討論來源引用"| n3
```

| 提供方     | 使用方     | 交換的資料或決策                  |
| ---------- | ---------- | --------------------------------- |
| Repository | Discussion | 庫權與資源編號                    |
| Label      | Discussion | 同庫標籤查驗                      |
| Discussion | Repository | CountRepositoryDiscussions 討論數 |
| Discussion | Project    | ProjectReference 討論來源引用     |

[領域實作](../../backend/internal/business/discussion/) · [消費端介面](../../backend/internal/business/discussion/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/discussion/discussions.yaml) · [實作與測試](../../backend/internal/business/discussion/internal/adapter/firestore/)

### 操作與呼叫端清冊

`discussion` 與 `discussion.comments` 對應現行主題與留言操作。專案的來源挑選器也會讀取討論清單。`discussion.categories` 是契約骨架，目前未公開提供分類操作。

能力鍵為 `discussion`、`discussion.comments`、`discussion.categories`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                  | 契約                                                         | 傳輸介面                                                                           | 業務規則或用例                                                                     |
| --------------------- | ------------------------------------------------------------ | ---------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------- |
| `discussion`          | [請求與回應](../../api/contract/discussion/discussions.yaml) | [入口](../../backend/internal/business/discussion/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/discussion/internal/application/service.go) |
| `discussion.comments` | [請求與回應](../../api/contract/discussion/comments.yaml)    | [入口](../../backend/internal/business/discussion/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/discussion/internal/application/service.go) |

## 驗收案例與待決事項

核對分類參照和範圍，另依公開契約驗收分頁與版本。[分類測試](../../backend/internal/business/discussion/internal/domain/entity/classification_test.go)

### 規則驗收對照

| 情境                             | 預期結果                                                                                         | 證據或完成條件                                                                                                                                             |
| -------------------------------- | ------------------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 分類與編輯                       | Triage 以上可更新分類，同一請求混入非作者的內容修改時拒絕。                                      | [測試原始碼](../../backend/internal/business/discussion/internal/domain/entity/classification_test.go)中的 `TestMemberClassificationCannotEditContent`     |
| 留言分頁與編輯                   | 續頁失敗保留已載入資料與編輯狀態，同一頁重試不覆蓋已提交的編輯。                                 | [測試原始碼](../../frontend/miniapp/tests/repository_editors.test.tsx)中的 「comment pagination preserves an edit」、「a comments page already in flight」 |
| Firestore 主題及留言的重送和併發 | 主題與留言各用原鍵重送，各只建立一筆。相同鍵更換本文及過期版本回 409。無符合項的主題頁仍可續查。 | [TestCrossRepositoryClassification](../../backend/internal/bootstrap/repository_test.go) 核對重送識別、HTTP 409、主題與留言舊版本及主題空頁續查。          |

建立主題與新增留言依 GitHub 角色表允許 Read、Triage、Write、Maintain、Admin 參與。Moderate 不授予建立主題與新增留言的權限。Triage 以上可整理本產品的標籤分類。編輯主題與留言正文仍核對當前讀取資格與作者。[GitHub 組織庫角色表](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/repository-roles-for-an-organization)

## 第二階段目標：分類與形式

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

具 Moderate 或以上角色者可建立與編輯分類，刪除或退役要求 Write 以上，既有正文、留言仍遵守作者規則。格式在有主題後不可原地更換。要改語意須建新分類。投票選項在首票後固定，唯一鍵為 (discussionId,voterId)，投票與計數同交易。問答只可選本題仍可讀的有效留言，撤回被選留言時同交易清除 answerId。討論權使用具名 ParticipateInDiscussions，角色比較不能繞過 Moderate 例外。

舊討論無 categoryId 時讀為本庫「一般」，回填以庫及舊 ID 為鍵並可重跑。分類清單回各格式允許的發文動作；進入新討論頁先選分類，再顯示該格式的必填欄位。投票需要至少兩個不同選項與未來截止時間，使用伺服器時鐘。票數結果不公開個別投票人。GitHub 建立 Poll 的必要輸入為問題及至少兩個選項；本產品加上截止時間，使工程協調能以定稿結果決策，截止前可改票，過期重送不改結果。[GitHub 討論參與與答案](https://docs.github.com/en/discussions/collaborating-with-your-community-using-discussions/participating-in-a-discussion)

未投票的舊客戶端仍可讀主文與回覆，不能用一般更新命令更動選項或答案。

### D37

**討論分類**　Discussion 擁有庫內 Category(id,name,format,active)。建立／編輯分類依具名角色表允許 Moderate、Write、Maintain、Admin；移動主題允許 Triage、Write、Maintain、Admin。預置「一般」接舊主題。有使用中的分類須先選同格式替代，完成搬移再退役。

**直接對齊／合理調整。** 分類屬庫並定義格式，刪除前需指定替代。以相容格式搬移已有主題，避免把問答的答案或投票結果靜默丟失。

`GET／POST R/discussion-categories`。PATCH 分類。退役需帶 replacementId。[GitHub 產品參照](https://docs.github.com/en/discussions/managing-discussions-for-your-community/managing-categories-for-discussions)

### D38

**討論形式**　依建立時分類固化 format。一般可回覆，公告限具維護公告權的 Maintain／Admin 發文，問答由主題作者或具 Triage 以上資格的操作者標一則有效答案。投票有截止時間，每人一票，截止前可改。

**等價轉譯。** 保留一般討論、公告、問答及投票的不同操作。公告治理、可標答案的資格、匿名投票結果與截止後拒寫均由 Discussion 判定，不用普通留言模擬投票收據。

`POST R/discussions` 傳 categoryId 與各格式內容。PUT answer 或 vote 子資源。[GitHub 產品參照](https://docs.github.com/en/discussions/collaborating-with-your-community-using-discussions/about-discussions)
