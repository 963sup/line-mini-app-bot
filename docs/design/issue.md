# 問題

## 目標、需求與範圍

- **Objective**。在同庫追蹤問題及其開啟、關閉進度。
- **Requirements**。提供清單、詳情、建立、更新與分類，保留既有狀態相容性。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                       |
| -------- | -------------------------------------------------- |
| 業務目的 | 在同庫追蹤問題及其開啟、關閉進度。                 |
| 責任分界 | Issue 擁有問題狀態，Project 擁有自身引用項目進度。 |

用例流程：關閉問題。

```mermaid
flowchart TD
  input["操作者、庫、問題、目前版本及結案原因"] --> decision{"版本相符且具 Read 的建立者或具 Triage 以上資格？"}
  decision -->|是| accept["依合法轉換保存已關閉狀態與原因"]
  decision -->|否| reject["回傳版本或權限錯誤並保留現況"]
```

Issue 擁有儲存庫內問題的內容與狀態。Project 可引用問題，並另行維護自己的項目進度。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語    | 在本頁的意思                                  |
| ----------- | --------------------------------------------- |
| 建立者      | 建立問題的使用者                              |
| 負責人      | 目前受指派的人                                |
| 已關閉      | 公開狀態值 completed                          |
| number      | 庫內共用的顯示編號                            |
| 版本        | 更新所核對的問題修訂識別                      |
| closeReason | 結案理由 completed 或 not_planned，重開時清除 |
| assigneeId  | 負責人識別，更新時省略保留、空字串解除        |
| 建立收據    | 識別同範圍相同建立請求的紀錄                  |

- **Actor**。具庫權的讀寫者及問題建立者。
- **Resource**。Repository 範圍內的 Issue、穩定 ID、number 與版本。

## 操作、流程與授權

- **Behavior**。查詢問題，建立、更新、關閉或重開。
- **Workflow**。從庫清單或來源挑選入口定位問題，編輯時提交當前版本。
- **Authorization**。依當前庫資格核對讀寫。Triage 以上可分類，正文限建立者編輯。具 Read 的建立者與 Triage 以上協作者可關閉及重開。Triage 以上協作者可指派、改派及解除單一負責人。

### 操作與責任邊界

具 Read 的建立者或具 Triage 以上資格的協作者依目前版本關閉或重開問題。既有 API 使用 `completed` 表示關閉，並保留舊狀態轉換的相容性。

[領域規則](#領域規則) · [資源編號](data_model.md#儲存庫共用資源編號)

## 業務規則、狀態與例外

- **Business Rules**。問題狀態與合法轉換見領域規則。
- **State**。公開值 completed 表示關閉，舊流程與狀態仍相容。
- **Lifecycle**。建立後可由開啟轉為關閉，也可依規則重開。
- **Exception**。不符版本、游標範圍或建立收據的請求依契約處理。

### 領域規則

Repository 提供資源範圍，Issue 維護自己的開啟與關閉狀態。具 Read 的問題建立者或具 Triage 以上資格的協作者可以直接關閉開啟中的問題，也可以重新開啟；Go 核驗操作權與版本。專案內的操作與驗收見[專案項目進度](project.md#領域規則)。

相容實作沿用 API 的 `completed` 表示已關閉，保留既有 `in_progress`
與變更紀錄。新版入口直接關閉或重開，舊客戶端仍可送出原有轉換。

#### 指派與結案

建立時未指派。更新時省略 `assigneeId` 保留原值，空字串解除指派。交易重新驗證操作者的 Triage 權限與新負責人的 Read 權限。指派保留建立者，負責人不因此取得管理權。

關閉時可指定 `closeReason` 為 `completed`（已完成）或 `not_planned`（不計畫處理）。舊資料或未提供原因的舊客戶端顯示「未記錄」。重開清除目前原因，版本歷史保存前後原因。驗收流程為 A 建立、管理者指派 B、管理者 C 結案、A 重開；建立者與負責人維持原值。

#### 問題列表與建立收據

- 一次最多掃描二十筆候選，搜尋以正規化標題、不區分大小寫的子字串比對，再套用狀態篩選。可能回傳空頁但仍有 nextCursor，前端必須提供繼續載入；不將單頁筆數作總數，不新增複合索引。
  游標無效或換空間／身分／條件後沿用會被拒絕。 建立鍵與同空間同操作者的其他資源共用範圍；相同鍵及內容回同一 ID／number 的目前快照，內容不同回 409。建立雜湊使用
  adapter 明確編碼的 v1 正規化 title／body，不雜湊 HTTP
  DTO。

[Issue 實作](../../backend/internal/business/issue/)

## 資料、事件與一致性

- **Data**。Issue 內容與狀態歸 Issue，標籤或里程碑使用同庫參照。
- **Event**。狀態異動保存於問題紀錄。本文件未定義外部事件。
- **Consistency**。建立鍵限定範圍與內容，更新檢查版本。

## 介面、依賴與時序

- **Interface**。現行 Issue HTTP 與契約骨架見清冊。
- **Sequence**。驗證庫權 → 讀取目標與分類 → 核對狀態和版本 → 保存並回傳結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Issue"]
  n2["Label"]
  n3["Milestone"]
  n4["Project"]
  n0 -->|"庫權與共用編號"| n1
  n2 -->|"同庫標籤識別與有效性"| n1
  n3 -->|"同庫里程碑識別與有效性"| n1
  n1 -->|"歸屬於該里程碑的問題狀態計數"| n3
  n1 -->|"RepositoryIssueCounts 庫內問題統計"| n0
  n1 -->|"ProjectReference 問題來源引用"| n4
```

| 提供方     | 使用方     | 交換的資料或決策                   |
| ---------- | ---------- | ---------------------------------- |
| Repository | Issue      | 庫權與共用編號                     |
| Label      | Issue      | 同庫標籤識別與有效性               |
| Milestone  | Issue      | 同庫里程碑識別與有效性             |
| Issue      | Milestone  | 歸屬於該里程碑的問題狀態計數       |
| Issue      | Repository | RepositoryIssueCounts 庫內問題統計 |
| Issue      | Project    | ProjectReference 問題來源引用      |

[領域實作](../../backend/internal/business/issue/) · [消費端介面](../../backend/internal/business/issue/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/issue/issues.yaml) · [實作與測試](../../backend/internal/business/issue/internal/adapter/firestore/)

### 操作與呼叫端清冊

`issue` 對應現行問題清單、詳情、建立及更新。`issue.comments` 與 `issue.types` 是契約骨架，目前未公開提供相應操作。

能力鍵為 `issue`、`issue.comments`、`issue.types`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力    | 契約                                               | 傳輸介面                                                                      | 業務規則或用例                                                                |
| ------- | -------------------------------------------------- | ----------------------------------------------------------------------------- | ----------------------------------------------------------------------------- |
| `issue` | [請求與回應](../../api/contract/issue/issues.yaml) | [入口](../../backend/internal/business/issue/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/issue/internal/domain/entity/issue.go) |

## 驗收案例與待決事項

核對關閉、重開與既有狀態轉換，分類另檢查同庫參照。[問題模型測試](../../backend/internal/business/issue/internal/domain/entity/issue_test.go)

### 規則驗收對照

| 情境             | 預期結果                                                                                                   | 證據或完成條件                                                                                                                                                   |
| ---------------- | ---------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 問題生命週期     | 具 Read 的建立者與 Triage 以上協作者可關閉並重開，舊狀態仍可按公開規則轉換。                               | [測試原始碼](../../backend/internal/business/issue/internal/domain/entity/issue_test.go)中的 `TestCloseAndReopenExistingIssues`                                  |
| 獨立分類權       | 合格成員的分類異動有效，同時修改內容的請求仍受作者權限限制。                                               | [測試原始碼](../../backend/internal/business/issue/internal/domain/entity/classification_test.go)中的 `TestMemberClassificationCannotEditContent`                |
| 查詢、收據及版本 | 同庫同一操作者以相同鍵和內容重送回原 ID 與編號，改變內容回 409。空頁可續查，換查詢條件或庫後舊游標被拒絕。 | [TestCrossRepositoryClassification](../../backend/internal/bootstrap/repository_test.go) 核對重送 ID 與編號、公開 HTTP 409、空頁續查，以及跨庫或跨查詢游標拒絕。 |
