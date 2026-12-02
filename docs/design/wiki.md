# 儲存庫 Wiki

## 目標、需求與範圍

- **Objective**。在同庫維護具穩定連結及可追溯修訂的知識頁。
- **Requirements**。提供目錄、頁面建立、閱讀、修改及版本歷史。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                             |
| -------- | ------------------------------------------------------------------------ |
| 業務目的 | 在同庫維護具穩定連結及可追溯修訂的知識頁。                               |
| 責任分界 | Wiki 擁有 Page 與 Revision，Repository 提供庫範圍。Wiki 搜尋屬後續提案。 |

用例流程：提交頁面修訂。

```mermaid
flowchart TD
  input["庫、PageID、目前版本與 Markdown 內容"] --> decision{"具庫寫權且版本仍相符？"}
  decision -->|是| accept["同一交易保存頁面與 Revision"]
  decision -->|否| reject["版本衝突回 409，前端保留草稿"]
```

庫內 Wiki 搜尋是後續提案。按當前頁面標題及正文搜尋，以固定 PageID 開啟結果。頁面永久連結使用 PageID，標題或顯示名稱變更不改網址。搜尋及開啟結果時都重新核對目前庫讀權。搜尋摘要限當前頁面，歷史與正文沿用既有讀取流程。 [Search](search.md)

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| Page     | 庫內可編輯的頁面             |
| Revision | 以版本識別的一次頁面修訂     |
| PageID   | 頁面在庫內的穩定識別         |
| 草稿     | 使用者尚未成功提交的編輯內容 |

- **Actor**。有效庫讀者、協作者及修訂作者。
- **Resource**。庫內 PageID、標題、Markdown 內容與以版本識別的 Revision。

## 操作、流程與授權

- **Behavior**。列出與讀取頁面、提交內容修訂及查閱歷史。
- **Workflow**。從庫目錄開啟頁面，協作者修改後依當前版本提交。
- **Authorization**。目錄、頁面與修訂紀錄要求目前所在庫的 Read 以上角色。建立及編輯要求同庫 Write 以上角色。

## 業務規則、狀態與例外

- **Business Rules**。庫內標題唯一，改名保持 PageID，歷史版本不可改寫。
- **State**。頁面維護目前版本，Revision 依版本保存歷史。
- **Lifecycle**。頁面建立後可更名及修訂，舊 ID 繼續指向該頁且歷史仍可讀。
- **Exception**。版本衝突回 409，前端保留草稿以比對。撤權後不能讀舊修訂。

Wiki 模組的用例在同一交易保存頁面與修訂，Repository 提供庫存取資格。頁面沿用 PageID、修訂版本及已保存的作者識別。讀取舊修訂仍須核對讀者當下的庫權。[現行 Wiki 交易](../../backend/internal/business/wiki/internal/adapter/firestore/wiki.go)

Wiki 以渠道與 RepositoryID 定位，是庫內共同維護的知識頁集合。Issue 追蹤工作，Discussion 保存對話，Object 保存工程資料；三者都不擁有 Page。庫讀者可讀頁與歷史，庫協作者可建立及編輯他人頁面，每次操作核對當前庫權。Revision 以 PageID 及遞增版本定位，提交後不可改寫。頁面建立與修訂提交是可從歷史重建的業務事件。持久化採現有交易能力，無 Git 分支或合併要求。

首版提供目錄、建立、閱讀、修改及版本歷史。每頁有固定 page ID、庫內唯一標題、Markdown 內容及目前版本。首頁可由目錄進入；頁面互引使用固定 ID，改名後舊連結仍可開啟。每次有效修改由 Go 在同一交易更新頁面與修訂，保存作者、時間、標題和內容。提交時核對預期版本，過期回 409 並保留編輯草稿供使用者比對；建立請求重送沿用同一識別鍵。首版以文字與連結為主。

成員甲建立 SOP，成員乙修改標題與步驟後，原連結可開啟新版，歷史仍可查看舊版及修訂作者。兩人從同版提交，僅第一筆成功。失去庫權者持有舊連結也無法取得正文或歷史；相同標題可分別存在不同 Repository。由 OpenAPI 定義正式操作與資料格式，Go 負責存取與版本規則，React 負責閱讀及編輯。

目錄與歷史每頁最多 20 筆，歷史依版本由新到舊。目錄只傳標題與修訂資訊，開啟頁面才取得正文。首版標記支援標題、段落與 HTTP(S) 連結。操作格式見 [Wiki OpenAPI](../../api/contract/repository/wiki.yaml)。

## 資料、事件與一致性

- **Data**。頁面與修訂同庫保存，歷史保留作者、時間及內容。
- **Event**。頁面建立與修訂提交由歷史追溯，無獨立外部投遞要求。
- **Consistency**。交易核對版本並原子寫入頁面及修訂，建立同鍵重送沿用原結果。

## 介面、依賴與時序

- **Interface**。repository.wiki 供目錄、頁面及歷史操作，前端呼叫端見清冊。
- **Sequence**。驗證庫權 → 讀取或交易核對版本 → 保存頁面及修訂 → 回傳結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Wiki"]
  n2["MINI App"]
  n0 -->|"庫資格"| n1
  n1 -->|"頁面內容與修訂資料"| n2
```

| 提供方     | 使用方   | 交換的資料或決策   |
| ---------- | -------- | ------------------ |
| Repository | Wiki     | 庫資格             |
| Wiki       | MINI App | 頁面內容與修訂資料 |

[領域實作](../../backend/internal/business/wiki/) · [消費端介面](../../backend/internal/business/wiki/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/repository.go)

### 操作與呼叫端清冊

`repository.wiki` 記錄 Wiki 頁面及修訂的 HTTP 操作與呼叫端。頁面與修訂的授權及版本規則以本頁為準。

能力鍵為 `repository.wiki`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力              | 契約                                                  | 傳輸介面                                                                     | 業務規則或用例                                                       |
| ----------------- | ----------------------------------------------------- | ---------------------------------------------------------------------------- | -------------------------------------------------------------------- |
| `repository.wiki` | [請求與回應](../../api/contract/repository/wiki.yaml) | [入口](../../backend/internal/business/wiki/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/wiki/internal/domain/wiki.go) |

## 驗收案例與待決事項

核對存取順序，以及建立請求在頁面改版後重送時不新增修訂。[Wiki 用例測試](../../backend/internal/business/wiki/internal/application/wiki_test.go)

### 規則驗收對照

| 情境             | 預期結果                                                                   | 證據或完成條件                                                                                                                         |
| ---------------- | -------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------- |
| 存取、修訂與撤權 | 資料查詢先驗證當前庫權。版本更新保留歷史，撤權後舊連結不能取得正文或修訂。 | [測試原始碼](../../backend/internal/business/wiki/internal/adapter/http/routes_test.go)中的 `TestWikiMembershipAndRevisions`           |
| 建立重送         | 建立後改版，再重送原建立鍵時回相同頁面，無新修訂。                         | [測試原始碼](../../backend/internal/business/wiki/internal/application/wiki_test.go)中的 `TestCreateReplayAfterEditDoesNotAddRevision` |
| 前端編輯衝突     | 建立失敗沿用原請求重送，過期版本的回應保留原草稿。                         | [測試原始碼](../../frontend/miniapp/tests/repository_editors.test.tsx)中的 「Wiki creation retries the same request」                  |

## 第二階段目標：修訂還原

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

資料先讀所選舊 Revision 的可還原標題與正文。若標題已被他頁占用、功能已停用或版本過期，整次拒絕。相同冪等鍵回同一還原修訂，惟回放前仍驗權。歷史頁並列來源、新版與執行者，原修訂保留原作者。

### D51

**知識庫**　具 Write 的人選歷史版本、預覽差異並以當前版本提交還原。Wiki 追加新修訂，留下還原來源與作者，固定 PageID。不提供 Git clone。

**等價轉譯。** 以 PageID 與新增修訂實現 Wiki 還原。GitHub 可讓 public Wiki 開放具帳號者編輯，也支援限制編輯者。本產品固定使用受限編輯，工程作業文件與歷史還原均須 Write；公開只擴大讀者。頁面不提供 Git clone。

`POST R/wiki/pages/{pageId}/restorations` 傳 revisionId、expectedVersion、requestKey。[GitHub 產品參照](https://docs.github.com/en/communities/documenting-your-project-with-wikis/viewing-a-wikis-history-of-changes)
