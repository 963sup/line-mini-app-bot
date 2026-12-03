# 問題

## 目標、需求與範圍

- **Objective**。在同庫追蹤問題及其開啟、關閉進度。
- **Requirements**。提供清單、詳情、建立、更新、分類、關閉與重開。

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
| 負責人      | 目前受指派的人員集合                          |
| 已關閉      | 公開狀態值 closed                             |
| number      | 庫內共用的顯示編號                            |
| 版本        | 更新所核對的問題修訂識別                      |
| closeReason | 結案理由 completed 或 not_planned，重開時清除 |
| assigneeIds | 負責人識別集合，更新時省略保留、空陣列清空    |
| 建立收據    | 識別同範圍相同建立請求的紀錄                  |

- **Actor**。具庫權的讀寫者及問題建立者。
- **Resource**。Repository 範圍內的 Issue、穩定 ID、number 與版本。

## 操作、流程與授權

- **Behavior**。查詢問題，建立、更新、關閉或重開。
- **Workflow**。從庫清單或來源挑選入口定位問題，編輯時提交當前版本。
- **Authorization**。依當前庫資格核對讀寫。Triage 以上可分類，正文限建立者編輯。具 Read 的建立者與 Triage 以上協作者可關閉及重開。Triage 以上協作者可在同一版本更新中增減負責人。

### 操作與責任邊界

具 Read 的建立者或具 Triage 以上資格的協作者依目前版本關閉或重開問題。公開狀態使用 `open` 與 `closed`。

[領域規則](#領域規則) · [資源編號](data_model.md#儲存庫共用資源編號)

## 業務規則、狀態與例外

- **Business Rules**。問題狀態與合法轉換見領域規則。
- **State**。目標公開狀態與 Project 項目進度分別維護。
- **Lifecycle**。建立後可由開啟轉為關閉，也可依規則重開。
- **Exception**。不符版本、游標範圍或建立收據的請求依契約處理。

### 領域規則

Repository 提供資源範圍，Issue 維護自己的開啟與關閉狀態。具 Read 的問題建立者或具 Triage 以上資格的協作者可以直接關閉開啟中的問題，也可以重新開啟；Go 核驗操作權與版本。專案內的操作與驗收見[專案項目進度](project.md#領域規則)。

目標的 Issue 只可關閉或重開。Project 可以獨立保存項目進度。每次狀態變更記錄前後值。

#### 指派與結案

建立時指派集合為空。更新時省略 `assigneeIds` 保留集合，空陣列清空集合。交易驗證操作者的 Triage 權限與新增對象的當前 Read 權限。指派保留建立者，負責人不因此取得管理權。同一份集合用於列表、詳情及更新。

關閉時可指定 `closeReason` 為 `completed`（已完成）或 `not_planned`（不計畫處理）。關閉時省略原因預設為 `completed`。重開清除目前原因，版本歷史保存前後原因。驗收流程為 A 建立、管理者指派 B、管理者 C 結案、A 重開；建立者與負責人維持原值。

#### 問題列表與建立收據

- 一次最多掃描二十筆候選，搜尋以正規化標題、不區分大小寫的子字串比對，再套用狀態篩選。可能回傳空頁但仍有 nextCursor，前端必須提供繼續載入；不將單頁筆數作總數，不新增複合索引。
  游標無效或換空間／身分／條件後沿用會被拒絕。 建立鍵與同空間同操作者的其他資源共用範圍；相同鍵及內容回同一 ID／number 的目前快照，內容不同回 409。建立雜湊使用
  adapter 明確編碼的 v1 正規化 title／body，不雜湊 HTTP
  DTO。

[Issue 實作](../../backend/internal/business/issue/)

## 資料、事件與一致性

- **Data**。Issue 內容與狀態歸 Issue，標籤或里程碑使用同庫參照。
- **Event**。狀態異動保存於問題紀錄。現行未發行對外事件；目標於提交後用同一 eventId 發行 issue.closed、issue.reopened、issue.assigneesChanged 或 issue.transferred，依[交付契約](model/delivery_plan.md)消費。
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

## 第二階段目標：問題協作

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

移轉預覽綁定來源 Issue 版本、目的庫、兩端存取世代及分類字典版本。目的權限、編號與唯一目標位置在提交時核對。任一條件改變回 409，前端列出要重看的差異。同一型別 ID 只可有一個有效位置。大量留言與歷史採不可見的暫存副本，移轉期間凍結此 Issue 寫入。驗證完整後以單筆位置切換交易公開目的並封住舊路徑。中斷依收據續作或在切換前放棄，切換後只可向前清理。Project 保存的舊引用透過位置解析重查目的庫，避免私庫內容經舊參照曝光。

關係修改使用同一 channel 內的圖修訂。跨庫端點一起查權與驗環。新增父子或阻塞邊時在交易內驗可達性並遞增修訂，讀取超過操作預算則整筆拒絕。兩種邊各自驗環。多人指派採 GitHub 每項最多十位。未授權讀者無法取得指派名單。更新省略 assigneeIds 時保留集合。切換前核對存量資料及仍可送出單值命令的客戶端，使用相同契約版本的前後端與回退組合。留言權採 Read 且可執行 OpenIssue、庫可寫。只有仍合資格的作者可編輯或撤回自己的內容。

來源儲存仍以庫分區。移轉切換須經 Repository 的位置與編號配置埠、Label 與 Milestone 的同庫查詢埠；由 Issue 保存配對後的指派。目的庫無讀權的負責人從新名單移除。關聯中的問題類型只在目的 Owner 仍啟用該型別時保留。Project 來源連結還須涵蓋新庫才可顯示預覽；目標未連結時保留內部引用，由具管理權且能讀目的庫者重新連結；一般讀者的公共投影不顯示該項。舊網址即使保有來源庫讀權也不得自行轉址。

### D29

**問題留言**　Issue 擁有 Comment(id,issueId,authorId,body,version)。可讀且准參與者在詳情新增，作者有現行權限可編輯／撤回，撤回留占位。列表依建立時間與 ID 續頁。

**直接對齊／合理調整。** Issue 下有作者、時間及可編輯留言。GitHub 亦提供具權管理者處置他人留言。本產品允許 Write 依審核原因撤下他人留言並記錄操作者，但修改正文限原作者，避免主管改寫工程人員陳述。撤回或撤下後留下不含正文的占位讓工作對話順序可追溯；搜尋與歷史不可藉舊版取回已撤內容。

`GET／POST I/comments`。`PATCH／DELETE I/comments/{id}` 帶版本。正文沿用現有留言長度限制。[GitHub 產品參照](https://docs.github.com/en/rest/issues/comments)

### D30

**多人指派**　Issue 保存不重複的 assigneeIds；輸出按穩定 UserID 排序，無主負責人語意。操作人須具 TriageIssues。候選限目前可讀且有效的本人、該 Issue 留言者、具 Write 的協作者或具 Read 的組織成員；公開瀏覽者不能任指。逾十人、重複 ID、任一新增對象已失權均拒絕整次命令。撤回一人的讀權立即遮蔽不可顯示的資料，歷史指派不授權；既有無資格人員可解除。新增或移除使用集合與 expectedVersion，衝突時顯示差異再提交。每筆資料保存一個集合，未指派保存空集合。

**直接對齊。** GitHub 操作文件列最多十位與候選類別，細分庫角色表允許 Triage 指派。集合的排序只用於穩定呈現。

驗收涵蓋省略欄位、空集合、十位上限、重送後的版本衝突及撤權。寫入與回退均須驗證目標資料符合正式 Schema；歷史指派僅依該版實際紀錄呈現。

PATCH I 傳 assigneeIds 與 expectedVersion。[GitHub 產品參照](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/assigning-issues-and-pull-requests-to-other-github-users)

### D31

**問題類型**　IssueType 字典按 typed Owner（個人或組織）隔離，個人由本人、組織由有效 Owner 治理。Identity／Organization 提供 Owner 資格，Issue 持有各 Owner 的字典、唯一名稱與 Issue.typeId。提供 task、bug、feature 預設值，每個 Owner 最多 25 類（含停用），各有名稱、描述、色彩與版本；清單、專案篩選及庫內查詢只顯示可讀 Issue 上的有效類型。Triage 可對同 Owner 的 Issue 指定一個啟用類型。停用隱藏指派但保留 ID，重新啟用恢復；永久刪除後舊指派失效且不自動映射新同名類型。

**直接對齊。** 類型是 Owner 範圍的分類字典，可停用、復啟或永久刪除。官方已涵蓋個人帳號，僅支援組織會讓個人庫複製同一套標籤語意。

`POST owner/issue-types` 建立，`PATCH／DELETE owner/issue-types/{typeId}` 帶當前版本更新或永久刪除。PATCH I 傳 typeId 或 null 清除。[GitHub 產品參照](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/managing-issue-types)

### D32

**子問題**　Issue 擁有單親關係，可在同一 channel 跨庫；每父項最多 100 個直接子項、最多八層，移動整棵子樹時驗證新深度。Triage 在雙端可管理時加、移或改父。交易檢查祖先與修訂，進度按可見直接子項的關閉數／總數計算。

**直接對齊／合理調整。** 保留跨庫父子、單親與可見進度。本產品限制同 channel 且雙端都可管理，免在其他租戶建立隱形關係。祖先鏈與子樹深度均需檢查，部分隱藏時不能顯示全域分母。

`PUT I/parent` 帶父項的 repositoryId、issueId 及圖修訂；`DELETE I/parent` 依修訂解除。`GET I/children` 依雙端讀權分頁，父子定位使用 (channel,repositoryId,issueId)。[GitHub 產品參照](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/adding-sub-issues)

### D33

**問題依賴**　在同一 channel 的兩項間保存唯一有向 blocking 邊，可跨庫，反向 blocked-by 由同邊查出。Triage 驗雙端與無環後寫入。阻塞是規劃提示，結案無隱式連鎖。

**直接對齊／合理調整。** 阻塞與被阻塞為同一條有向關係。允許具權雙端跨庫連結；產品禁止循環以免工作規劃出現互為前置的閉環，不把阻塞當排程引擎。

`PUT／DELETE I/blocking/{targetRepositoryId}/{targetIssueId}` 帶圖修訂；伺服器由來源解析雙端 channel。`GET I/dependencies` 分入邊與出邊。[GitHub 產品參照](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/creating-issue-dependencies)

### D34

**跨庫移轉**　同一 Owner 兩啟用庫均具 Write 才可移轉。禁止 private→public、private→internal、internal→public 的 Issue 移轉，以免跨讀者邊界公開原文。新庫分配新號，保留 Issue 身分、留言及仍可讀的指派人。依名稱對應標籤、依名稱與期限對應里程碑，無對應者清除並列出預覽。穩定 ID 上的父子／阻塞邊保留，顯示時重驗兩端。移轉期間不得透過另一端看見受限名稱或數量。

**直接對齊／合理調整。** GitHub 的移轉操作說明要求來源與目的庫均有 write，逐動作表亦列 Moderate 可發起移轉；本產品依跨庫操作說明，在兩端都驗 Write，避免單靠分類權搬遷整個協作內容。GitHub 保留留言並比對標籤與里程碑，禁止 private Issue 轉 public。本產品把避免擴大受眾的原則也用於 internal，舊連結對無權者遮蔽目的地。

`POST I/transfer-preview`，`POST I/transfers` 帶目標庫、雙端版本與冪等鍵。[GitHub 產品參照](https://docs.github.com/en/issues/tracking-your-work-with-issues/administering-issues/transferring-an-issue-to-another-repository)

### 生命週期資料遷移與切換

切換前，在隔離環境還原 Firestore 匯出，逐庫清點 issues 與各問題的 changes 子集合。現況資料的 `open` 與 `in_progress` 對應 `open`，`completed` 對應 `closed`。對仍開啟的問題清空結案原因，已關閉問題保留既有有效原因，缺值補 `completed`。未知狀態或未知原因須逐筆確認。既有 Project Item 進度由各 Project 保存，從 Issue 狀態無法推定各 Project 的進度。

以匯出保留原始修訂，轉換歷史狀態及對應的前後結案原因時，保留建立事件的空白前態、修訂編號、操作者與時間。核對轉換前後每庫 Issue 總數、每個 Milestone 的已關閉數、逐筆修訂數及 Project Item 值。切換窗口需停止舊版寫入並同步更新 API 消費端；舊版客戶端提交的狀態與新版契約不相容。回退須將資料與消費端一同還原。正式資料清點、還原演練及外部消費端盤點均為發布前置條件。
