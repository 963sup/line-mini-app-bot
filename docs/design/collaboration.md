# 協作

## 目標、需求與範圍

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                   |
| -------- | -------------------------------------------------------------- |
| 設計狀態 | 提案                                                           |
| 業務目的 | 以同一工作庫中的多人協作為範圍，描述分類、指派及討論如何配合。 |
| 責任分界 | 各項寫入仍由擁有資源的領域處理。                               |

提案驗收流程：改派問題。

```mermaid
flowchart TD
  input["操作者、問題版本及新負責人"] --> decision{"操作者可指派且新負責人具庫讀權？"}
  decision -->|是| accept["由 Issue 更新指派並保留建立者"]
  decision -->|否| reject["拒絕改派並保留原指派"]
```

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                     |
| -------- | -------------------------------- |
| 建立者   | 建立內容的人                     |
| 負責人   | 目前被指派處理問題的人           |
| 改派     | 以另一位合格使用者取代目前負責人 |
| 解除指派 | 清除負責人而保留問題             |

## 操作、流程與授權

改派問題時傳入操作者、問題版本及新負責人。

## 業務規則、狀態與例外

判定條件：操作者可指派且新負責人具庫讀權？符合時，由 Issue 更新指派並保留建立者；另一條路徑為「拒絕改派並保留原指派」。

## 資料、事件與一致性

由 Issue 在同一次更新驗證指派資格與問題版本。

## 介面、依賴與時序

### Context Mapping — 上下文映射

以下為提案中的合作關係。

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Issue"]
  n2["協作檢視"]
  n0 -->|"改派所需庫權"| n1
  n1 -->|"問題的建立者與目前指派"| n2
```

| 提供方     | 使用方   | 交換的資料或決策       |
| ---------- | -------- | ---------------------- |
| Repository | Issue    | 改派所需庫權           |
| Issue      | 協作檢視 | 問題的建立者與目前指派 |

[相關領域設計](issue.md)

## 驗收案例與待決事項

以相同輸入分別準備符合與不符合判定條件的案例，核對「由 Issue 更新指派並保留建立者」與「拒絕改派並保留原指派」兩個可觀察結果。

## 第二階段目標：具來源的互動

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

引用以 (sourceRef,sourceVersion,targetRef) 辨識；資源修訂、刪除或移轉之後，舊事件不可重新建立已移除的反向邊。團隊提及透過同組織 Team 的名稱解析與 Membership 當時有效的本隊與後代隊名單取得候選；事件重播沿用首次收件集合，交付時再排除已失權者，新成員不補發先前的提及。渲染無法讀取的提及或引用時保留作者原文，不補上隱藏目標的名稱、連結或提示。表情使用 GitHub REST reactions 的八種標準內容值，拒絕任意文字或附件。

### D43

**資源時間軸**　Collaboration 依來源發布的提交、留言及關係事件合併唯讀清單。排序鍵為提交時間及事件 ID。事件只帶型別化引用，呈現時重查來源及相關端點權限。

**等價轉譯。** GitHub timeline 以資源為中心呈現事件。保留來源提交序與穩定 ID，同一讀者也可能因來源撤權而看到較少項目；投影不保存第二份正文。

`GET resource/timeline`(cursor)。回傳 eventId、kind、occurredAt、已驗權的摘要。[GitHub 產品參照](https://docs.github.com/en/rest/issues/timeline)

### D45

**跨資源引用**　提交正文後從 owner/repo#number 或同庫 #number 解為型別化引用。來源擁有正文，反向索引以來源版本差集更新。顯示前查雙端，舊號經現行解析。

**直接對齊／合理調整。** 庫名與編號解析為引用，反向索引由正文修訂維護。受限內容不能出現在另一端的反向連結、提示或計數。

`GET resource/references` 依方向讀取。由來源文字修訂衍生，無獨立手動反向寫入。[GitHub 產品參照](https://docs.github.com/en/repositories/archiving-a-github-repository/referencing-and-citing-content)

### D46

**提及**　來源在成功儲存後解析明示的 @handle／@org/team，資源編號沿用引用。只有能讀來源的目標才成為候選。編輯只為新增對象產生一次 mention 事實。

**直接對齊／合理調整。** 依明示帳號與團隊提及，父隊含有效後代成員。候選收件者固定於提交時，實際交付重驗讀權；延遲交付不能通知後來加入的人。

來源新增／編輯正文時解析，回傳可見的 mention。發布時攜原資源版本。[GitHub 產品參照](https://docs.github.com/en/get-started/writing-on-github/getting-started-with-writing-and-formatting-on-github/basic-writing-and-formatting-syntax)

### D57

**互動回應**　各來源擁有 (target,user,emoji) 關係。Collaboration 統一定義允許表情與讀取形狀。可參與者 PUT／DELETE 自己的表情，計數依同一可讀目標聚合。

**直接對齊。** 八種反應採官方 REST 內容值，依資源及留言作用域去重。已撤回或失權時整體不可見，不將存在性或投票數從獨立統計洩漏。

`PUT／DELETE target/reactions/{emoji}/me`。`GET target/reactions` 依種類計數。[GitHub 產品參照](https://docs.github.com/en/rest/reactions/reactions)
