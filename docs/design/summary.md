# 群聊摘要

## 目標、需求與範圍

- **Objective**。把符合範圍的群聊訊息整理成摘要並交付群組。
- **Requirements**。支援來源收集、編輯、收回、排程、重試與背景回覆。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                        |
| -------- | --------------------------------------------------- |
| 業務目的 | 把符合範圍的群聊訊息整理成摘要並交付群組。          |
| 責任分界 | LINE 傳輸層驗簽與分派，Summary 擁有工作與摘要來源。 |

用例流程：執行已排程的摘要。

```mermaid
flowchart TD
  input["工作識別、來源訊息及世代"] --> decision{"worker 持有租約且來源仍符合？"}
  decision -->|是| accept["生成、保存結果，推送前再核對來源"]
  decision -->|否| reject["停止本次生成或交付"]
```

Summary 管理群聊訊息的摘要來源與產出工作。群組指令建立或取得工作，由背景 worker 生成並投遞。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                   |
| -------- | ------------------------------ |
| 來源訊息 | 以 message ID 識別的群聊內容   |
| 摘要工作 | 追蹤一次生成與推送的處理單位   |
| 租約     | 某次 worker 處理工作的限時資格 |
| 來源世代 | 識別來源是否已改變的依據       |

- **Actor**。群組指令發起者、接收訊息的 Bot、職責受限的 worker。
- **Resource**。具 message ID 的來源、穩定摘要工作與暫存結果。

## 操作、流程與授權

- **Behavior**。收集或更新訊息，接收指令，排程生成與推送。
- **Workflow**。群組請求建立或取得工作後排程，worker 驗證工作及來源再執行。
- **Authorization**。LINE 入口識別群組情境，內部 worker 依內部契約驗證任務身分。

### 操作與責任邊界

訊息、摘要工作與排程各用穩定識別處理重送。工作保存來源訊息 ID，並在投遞重試期間暫存生成結果。

[領域規則](#領域規則) · [摘要重送與訊息收回](#摘要重送與訊息收回) · [背景交付架構](../architecture/execution.md)

## 業務規則、狀態與例外

- **Business Rules**。工作以 event ID 防重，收回會使相關來源及暫存結果失效。
- **State**。來源可編輯、收回或到期。工作可待處理、完成或失效。
- **Lifecycle**。工作識別與群組須符合文件路徑。Worker 取得租約後，在讀取來源的同一交易重查租約、群組世代與期限。保存結果、推送前檢查、完成及逐頁清理均重新驗證租約。清理租約只可刪除早於該工作的世代，每一頁都須確認群組已進入該世代；清理工作無推送權。完成後清空暫存結果。
- **Exception**。排程失敗回 503，模型已呼叫而結果未保存時可能重新呼叫。

### 摘要重送與訊息收回

- 模型呼叫完成但結果尚未保存時若程序中斷，可能重新呼叫模型；不宣稱模型費用 exactly-once。不同摘要指令是不同工作，第一版沒有跨請求快取或頻率限制。

- 收到收回事件時覆寫為不含原文的 tombstone（保留48小時防止延遲原訊息恢復），清除實際採用該來源的結果。新結果保存時核對每則來源的編輯版本、撤回與到期狀態；推送前若群組版本變動，重查實際來源。讀取已保存結果時，每則來源都須有對應的編輯版本；無來源時須保存空陣列。群組世代變更仍使舊工作失效。 現行入口不接受「關閉摘要／開啟摘要」，也不會因這兩個指令切換版本或建立清理工作。worker 保留處理既有 purge 工作的相容分支；該分支清理較舊 Epoch 的訊息與工作子集合，不假設刪除父文件可連帶刪除。 發送前重查版本；已開始的外部 Push、已送出的 LINE 訊息或已提交給模型的請求無法藉由後續收回撤銷。

[摘要工作](../../backend/internal/business/summary/internal/application/summarization/summary.go) · [資料保存](../../backend/internal/business/summary/internal/adapter/firestore/summary.go)

## 資料、事件與一致性

- **Data**。工作只記來源 ID。用於 Push 重試的結果暫存在工作內。
- **Event**。LINE 訊息與收回是輸入事件。排程是命令，推送是交付結果。
- **Consistency**。工作與來源使用穩定識別，生成與推送前重查版本及世代。

### 領域規則

- summaryJobs/{hash(eventID)}：Job 欄位。Sources 僅存訊息 ID，不複製原文；Result 僅暫存以供 Push 重試，工作結束清空 Result。

- 訊息以穩定 message ID 原子建立；命令以 event ID 原子建立工作；Cloud Tasks 也使用固定 task ID。佇列建立失敗回傳503，由 LINE 重送恢復。

[Summary 實作](../../backend/internal/business/summary/)

## 介面、依賴與時序

- **Interface**。LINE 分派、來源事件與內部 worker 契約見清冊。
- **Sequence**。保存工作 → 排程 → worker 取租約及核對來源 → 生成並保存 → 重查後推送。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["LINE"]
  n1["Summary"]
  n2["Cloud Tasks"]
  n3["Summary worker"]
  n4["模型 adapter"]
  n0 -->|"群聊來源"| n1
  n2 -->|"工作觸發"| n3
  n4 -->|"生成結果"| n1
  n1 -->|"待推送的摘要"| n0
```

| 提供方       | 使用方         | 交換的資料或決策 |
| ------------ | -------------- | ---------------- |
| LINE         | Summary        | 群聊來源         |
| Cloud Tasks  | Summary worker | 工作觸發         |
| 模型 adapter | Summary        | 生成結果         |
| Summary      | LINE           | 待推送的摘要     |

[領域實作](../../backend/internal/business/summary/) · [消費端介面](../../backend/internal/business/summary/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/summary.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/summary/worker.yaml) · [實作與測試](../../backend/internal/business/summary/internal/application/)

### 操作與呼叫端清冊

`summary.summarization` 擁有內部 worker 操作。收集、編輯、收回與摘要請求從 `lineDispatch` 進入，對應事件契約見 `events`。

能力鍵為 `summary.messagecollection`、`summary.summarization`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力                    | 契約                                                 | 傳輸介面                                                                                       | 業務規則或用例                                             |
| ----------------------- | ---------------------------------------------------- | ---------------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| `summary.summarization` | [請求與回應](../../api/contract/summary/worker.yaml) | [入口](../../backend/internal/business/summary/internal/adapter/http/summarization/summary.go) | [核心](../../backend/internal/business/summary/summary.go) |

## 驗收案例與待決事項

驗收涵蓋重試、來源收回、推送及工作失效。正式渠道交付依部署驗收。[摘要工作測試](../../backend/internal/business/summary/internal/application/summarization/summary_test.go)

### 規則驗收對照

| 情境                    | 預期結果                                                                     | 證據或完成條件                                                                                                                                                                                             |
| ----------------------- | ---------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 工作重送與模型呼叫      | 已保存結果時，推送失敗後重試直接使用原結果。已取消或重複的工作不再呼叫模型。 | [測試原始碼](../../backend/internal/business/summary/internal/application/summarization/summary_test.go)中的 `TestRunReusesSavedResultAfterPushFailure`、`TestRunDuplicateAndCancelledJobsDoNotCallModel`  |
| 來源收回及租約          | 重送收回事件不讓後續工作失效。舊租約或過期工作不能發布。                     | [測試原始碼](../../backend/internal/business/summary/internal/adapter/firestore/documents_test.go)中的 `TestDuplicateUnsendKeepsSubsequentJobCurrent`、`TestSummaryLeaseTakeoverAndExpiryBlockPublication` |
| Cloud Tasks 與正式 LINE | 任務驗證身分並可安全重送。以工作識別核對正式 LINE 的推送結果。               | **待正式驗收**。本地測試以替身驗證任務與投遞。                                                                                                                                                             |
