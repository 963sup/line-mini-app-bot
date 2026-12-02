# 儲存庫標籤

## 目標、需求與範圍

- **Objective**。讓同庫問題與討論引用一致的分類定義。
- **Requirements**。現行提供列出、建立與改名。色碼、描述與退役屬後續設計。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                             |
| -------- | -------------------------------------------------------- |
| 業務目的 | 讓同庫問題與討論引用一致的分類定義。                     |
| 責任分界 | Label 保存定義，Issue 與 Discussion 各自保存自己的指派。 |

用例流程：改名標籤。

```mermaid
flowchart TD
  input["庫、標籤識別與新名稱"] --> decision{"操作者可管理且新名稱鍵可用？"}
  decision -->|是| accept["保留標籤識別並更新名稱鍵"]
  decision -->|否| reject["拒絕衝突並保留原定義"]
```

Label 模組保存 Repository 範圍內的標籤定義，Issue 與 Discussion 各自保存標籤引用。標籤交易沿用原 LabelID、名稱鍵及建立收據；以下色碼、描述與退役規則屬後續設計。[現行標籤交易](../../backend/internal/business/label/internal/adapter/firestore/labels.go)

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思               |
| -------- | -------------------------- |
| 標籤定義 | 庫內可供分類的名稱與識別   |
| 標籤指派 | 內容資源與標籤的關係       |
| 名稱鍵   | 用來檢查同庫名稱唯一性的值 |
| LabelID  | 改名後沿用的穩定識別       |

- **Actor**。有效庫協作者與分類操作的呼叫領域。
- **Resource**。同庫 LabelID、顯示名稱、唯一名稱鍵及指派參照。

## 操作、流程與授權

- **Behavior**。查詢、建立或改名。其他領域可用 ID 解析同庫標籤。
- **Workflow**。選庫後讀取或提交定義。分類修改由目標資源的用例提交。
- **Authorization**。定義操作核對庫協作資格，指派另核對資源權限及版本。

## 業務規則、狀態與例外

- **Business Rules**。名稱按去除首尾空白後的小寫鍵在同庫唯一。
- **State**。現行定義可建立與更名。退役是提案狀態。
- **Lifecycle**。更名保留 ID 與既有引用。刪除後舊 ID 僅供歷史辨識，名稱可由新 ID 使用。
- **Exception**。同庫名稱衝突拒絕。跨庫同名允許。

Label 擁有分類字典，Repository 是資源歸屬。渠道、RepositoryID 與穩定 LabelID 識別定義。名稱去除首尾空白後依現有小寫鍵在同庫唯一。目標支援可選六位十六進位 RGB 色碼與純文字描述；未設定色碼時採預設顏色。這兩欄與刪除屬後續契約擴充。

Read 可讀取，Moderate 可建立與改名。Triage 可在 Issue 或 Discussion 套用或移除標籤。Issue 與 Discussion 各自擁有其 Label Assignment，於資源交易核驗同庫有效 LabelID、分類權與資源版本。改名只更新定義及唯一名稱鍵，既有引用繼續解析。建立收據支援重送。定義變更與分類變更是不同業務事實，各在自己的提交成功後成立。

刪除需 Write 或以上角色；在同一交易退役舊 ID、釋放名稱鍵、阻止新指派。Issue 與 Discussion 的當前讀取立即排除退役 ID，背景依版本清理舊指派。歷史以當時名稱快照顯示；重建同名標籤取得新 ID，不重新套用舊關係。[GitHub 標籤](https://docs.github.com/en/issues/using-labels-and-milestones-to-track-work/managing-labels)

## 資料、事件與一致性

- **Data**。保存標籤定義、唯一鍵及建立收據。分類引用於來源領域保存。
- **Event**。定義異動與指派異動各自隨其交易成立。
- **Consistency**。改名保留識別並維護唯一鍵，建立使用收據辨認重送。

## 介面、依賴與時序

- **Interface**。HTTP 查詢與寫入使用 repository.labels，指派由 Issue 及 Discussion 契約公開。
- **Sequence**。庫驗權 → 檢查名稱鍵與收據 → 提交定義 → 消費端用原 ID 重新解析。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Label"]
  n2["Discussion"]
  n3["Issue"]
  n0 -->|"標籤所屬庫"| n1
  n1 -->|"分類時查驗的同庫定義"| n2
  n1 -->|"同庫標籤識別與有效性"| n3
```

| 提供方     | 使用方     | 交換的資料或決策     |
| ---------- | ---------- | -------------------- |
| Repository | Label      | 標籤所屬庫           |
| Label      | Discussion | 分類時查驗的同庫定義 |
| Label      | Issue      | 同庫標籤識別與有效性 |

[領域實作](../../backend/internal/business/label/) · [消費端介面](../../backend/internal/business/label/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 操作與呼叫端清冊

`repository.labels` 記錄儲存庫標籤的操作與呼叫端。Repository 定義資源範圍，Label 維護標籤名稱與狀態。

能力鍵為 `repository.labels`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                | 契約                                                    | 傳輸介面                                                                      | 業務規則或用例                                                          |
| ------------------- | ------------------------------------------------------- | ----------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| `repository.labels` | [請求與回應](../../api/contract/repository/labels.yaml) | [入口](../../backend/internal/business/label/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/label/internal/domain/labels.go) |

## 驗收案例與待決事項

核對改名後原 ID 及建立重送、大小寫衝突。退役併發為提案驗收。[標籤交易測試](../../backend/internal/business/label/internal/adapter/firestore/labels_test.go)

### 規則驗收對照

| 情境           | 預期結果                                                     | 證據或完成條件                                                                                                                                              |
| -------------- | ------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 改名與舊收據   | 改名保留 LabelID，使用原建立鍵重送仍解析到原標籤。           | [測試原始碼](../../backend/internal/business/label/internal/adapter/firestore/labels_test.go)中的 `TestRenameLabelPreservesIdentityAndCreationReplay`       |
| 跨領域指派     | Issue 和 Discussion 仍可解析改名後的同一標籤，跨庫指派拒絕。 | [TestCrossRepositoryClassification](../../backend/internal/bootstrap/repository_test.go) 用 Firestore emulator 核對改名後可用原 ID 指派，且跨庫指派被拒絕。 |
| 退役與指派競爭 | 退役後當前指派消失；歷史快照可讀，重建同名不恢復舊關係。     | **提案驗收**。待退役契約與資料變更。                                                                                                                        |

## 第二階段目標：組織預設與退役

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

套用樣板的穩定鍵為 repositoryId、templateVersion、templateLabelId，沿用本庫名稱唯一索引；碰到人工建立的同名標籤保留人工內容。建庫事件失敗可重跑，未完成時設定頁顯示初始化中，禁止用第二次建庫觸發重試。退役命令由具 Write 或以上角色者操作，既有具 ManageLabels 權限者仍可建立及改名。

### D35

**標籤**　LabelID 固定，啟用名稱在同庫唯一，刪除釋放名稱。組織 Owner 維護預設樣板，新組織庫按建立時版本複製本庫定義。後續修改範本不覆蓋既有庫或使用者修改。

**直接對齊。** GitHub 刪除會讓該標籤從事項消失。內部可用退役 ID 處理歷史，但目前列表與新指派應立即反映刪除；重建同名不能恢復舊指派。

`PATCH R/labels/{id}`，DELETE 轉 retired。org/default-labels 按版本維護樣板。[GitHub 產品參照](https://docs.github.com/en/issues/using-labels-and-milestones-to-track-work/managing-labels)
