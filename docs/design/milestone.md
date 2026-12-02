# 里程碑

## 目標、需求與範圍

- **Objective**。聚合同庫工作項目並呈現里程碑進度。
- **Requirements**。支援列出、建立、詳情、更新及由 Issue 引用。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                           |
| -------- | ------------------------------------------------------ |
| 業務目的 | 聚合同庫工作項目並呈現里程碑進度。                     |
| 責任分界 | Milestone 擁有自身狀態，Issue 持有分類參照與進度來源。 |

用例流程：修改里程碑。

```mermaid
flowchart TD
  input["庫、目標、目前版本與新設定"] --> decision{"庫權及版本符合？"}
  decision -->|是| accept["提交有效變更並記錄歷史"]
  decision -->|否| reject["拒絕過期版本"]
```

Milestone 模組透過 Repository 的讀取契約取得庫範圍，寫入時在同一交易重查協作資格。以同庫 MilestoneID 定位資源，新建里程碑以平台 UserID 記錄 CreatorID。驗收涵蓋具 Moderate 角色時可修改、撤權後遭拒。[現行里程碑交易](../../backend/internal/business/milestone/internal/adapter/firestore/milestones.go)

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                   |
| -------- | ------------------------------ |
| 里程碑   | 庫內用來歸類問題的目標         |
| 進度     | 由歸屬問題的狀態計數推導的結果 |
| 期限     | 選填的目標曆日                 |
| 狀態計數 | 依歸屬問題狀態計算的數量       |

- **Actor**。具 Read 權限的讀者及具 Moderate 權限的編輯者。
- **Resource**。同庫 MilestoneID、版本、狀態與選用的曆日期限。

## 操作、流程與授權

里程碑詳情與列表在同一筆 Firestore 唯讀交易內核對目前庫的 Read、讀取里程碑及 Issue 狀態計數，並依該交易內的 Moderate 權限回傳編輯能力。建立及更新後回傳詳情時亦重驗讀權。

- **Behavior**。建立、完成、重開、更新及讀取當前進度。
- **Workflow**。先選庫再管理里程碑，Issue 的分類用例可加入或移出引用。
- **Authorization**。列出與讀取需 Read，建立與更新需 Moderate。

## 業務規則、狀態與例外

- **Business Rules**。進度由來源計數計算。到期與進度不自動改變里程碑狀態。
- **State**。建立為 open，可完成或重開。
- **Lifecycle**。建立後可反覆更新或切換狀態，變更歷史保留有效版本。
- **Exception**。更新版本過期，或以同一建立鍵提交不同內容時回 409。零分母顯示「尚無問題」。

Repository 內的里程碑集合工作項目並呈現進度。Milestone 以渠道、RepositoryID、MilestoneID 定位，獨立保存標題、說明、可選曆日期限、建立者與版本。Project 組織跨資源工作；Issue 擁有自己的單一可選 milestone 引用。

Read 可列舉，Moderate 可建立與更新。建立為 open，可完成或重開。到期與進度均不自動切換狀態。建立與變更歷史表達誰在何時提交有效版本，與收據同屬 Milestone。有效變更及歷史原子提交，無變化不增加版本。[欄位與重送規則](#里程碑更新與進度計算)

Issue 分類命令在同一提交核對目標庫與里程碑。查詢時，Issue 按同庫已指派給該里程碑的問題狀態計數。Milestone 以 `open`、`in_progress`、`completed` 的總數為分母，以 `completed` 為分子，包含結案理由為 `not_planned` 的問題。HTTP 回傳最接近的整數百分比，恰好半個百分點時向上取整。分母為零時省略 `completionPercent`，MINI App 顯示「尚無問題」。進度不反寫里程碑。驗收包含移出事項後分母下降、跨庫指派零寫入、兩人同版更新至多一次成功，以及原建立者退出後不可藉建立歷史繼續編輯。[公開契約](../../api/contract/repository/milestones.yaml)

### 里程碑更新與進度計算

| 項目                    | 規則                                                                                        |
| ----------------------- | ------------------------------------------------------------------------------------------- |
| Actor／Resource／Action | Session／Bearer 核驗本人；同一啟用儲存庫中的 Milestone；列出、建立、詳情與更新              |
| Context／Authority      | 核驗當下庫權；Moderate 以上可編輯                                                           |
| Policy／Decision        | 標題 1–120 字元、描述最多 8000 字元；可選 YYYY-MM-DD 曆日                                   |
| Result                  | 回傳內容、版本與更新時間；無事項時顯示「尚無問題」                                          |
| 重送／併發              | 建立鍵同內容回同一 ID，異內容回 409；更新檢查 expectedVersion，衝突回 409；無變化不增加版本 |
| Event／Audit            | 保存建立者與時間、更新操作者／版本／時間；無外部通知                                        |

- 進度由當前來源事項計算，不複製事項狀態；查詢成本隨資料量增長，不自行加入計數器或排程。

[里程碑契約](../../api/contract/repository/milestones.yaml)

## 資料、事件與一致性

- **Data**。保存定義、狀態、版本、歷史與收據，來源事項狀態由 Issue 持有。
- **Event**。有效版本可由歷史追溯，沒有額外的外部通知。
- **Consistency**。交易重查資格及版本，無變化不增加版本，建立重送回同一 ID。

## 介面、依賴與時序

- **Interface**。HTTP 操作見 repository.milestones，分類入口由 Issue 契約提供。
- **Sequence**。驗權 → 交易核對版本並寫入有效變更 → 讀取時按當前事項計算進度。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Milestone"]
  n2["Issue"]
  n0 -->|"庫權"| n1
  n1 -->|"同庫里程碑識別與有效性"| n2
  n2 -->|"歸屬於該里程碑的問題狀態計數"| n1
  n1 -->|"CountRepositoryMilestones 里程碑數"| n0
```

| 提供方     | 使用方     | 交換的資料或決策                   |
| ---------- | ---------- | ---------------------------------- |
| Repository | Milestone  | 庫權                               |
| Milestone  | Issue      | 同庫里程碑識別與有效性             |
| Issue      | Milestone  | 歸屬於該里程碑的問題狀態計數       |
| Milestone  | Repository | CountRepositoryMilestones 里程碑數 |

[領域實作](../../backend/internal/business/milestone/) · [消費端介面](../../backend/internal/business/milestone/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 操作與呼叫端清冊

`repository.milestones` 記錄里程碑的列出、建立、詳情與更新。進度語意及交易規則以本頁為準。

能力鍵為 `repository.milestones`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                    | 契約                                                        | 傳輸介面                                                                          | 業務規則或用例                                                                 |
| ----------------------- | ----------------------------------------------------------- | --------------------------------------------------------------------------------- | ------------------------------------------------------------------------------ |
| `repository.milestones` | [請求與回應](../../api/contract/repository/milestones.yaml) | [入口](../../backend/internal/business/milestone/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/milestone/internal/domain/milestone.go) |

## 驗收案例與待決事項

驗收涵蓋建立至完成和重開、版本競爭與撤權。[里程碑生命週期測試](../../backend/internal/business/milestone/internal/adapter/firestore/milestones_test.go)

### 規則驗收對照

| 情境           | 預期結果                                                       | 證據或完成條件                                                                                                                                                                                                   |
| -------------- | -------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 從建立到重開   | 建立即可查閱，完成及重開遵守庫資格。進度由當前來源事項計算。   | [測試原始碼](../../backend/internal/business/milestone/internal/adapter/firestore/milestones_test.go)中的 `TestRepositoryMilestoneLifecycle`                                                                     |
| 零分母及失敗   | 來源為零時進度不以無效比例呈現，儲存失敗依 HTTP 契約回應。     | [測試原始碼](../../backend/internal/business/milestone/internal/adapter/http/storage_error_test.go)中的 `TestStorageFailureResponse`、`TestMilestoneCompletionPercent`                                           |
| 並行編輯及撤權 | 以同一版本併發更新時至多一次成功。撤權後以最近版本送出仍拒絕。 | [TestRepositoryMilestoneLifecycle](../../backend/internal/business/milestone/internal/adapter/firestore/milestones_test.go) 用 Firestore emulator 核對一次成功、一次衝突，以及失去庫資格後以最新版本更新被拒絕。 |

## 第二階段目標：進度回歸

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

### D36

**里程碑**　沿用同庫目標、當前 Issue 計數與零分母顯示，期限與達成比例不自動關閉。PR 工作量對此產品不適用。

**等價轉譯。** GitHub 以同庫 Issue／PR 的開關狀態統計，本產品只計 Issue。保留已結束與進度百分比的獨立性，零分母不能顯示已全數完成。

沿用 list/create/get/updateMilestone 與 Issue 分類操作，讀回當前進度。[GitHub 產品參照](https://docs.github.com/en/issues/using-labels-and-milestones-to-track-work/about-milestones)
