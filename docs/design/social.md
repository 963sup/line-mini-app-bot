# 社交

## 目標、需求與範圍

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                |
| -------- | ----------------------------------------------------------- |
| 設計狀態 | 提案                                                        |
| 業務目的 | 描述使用者對公開資源表達持續關注的關係。                    |
| 責任分界 | Social 管理庫收藏與帳號追蹤。通知訂閱由 Notification 管理。 |

提案驗收流程：開啟收藏清單。

```mermaid
flowchart TD
  input["本人識別與已收藏的庫識別"] --> decision{"目前仍允許看到目標庫？"}
  decision -->|是| accept["呈現可見的收藏目標"]
  decision -->|否| reject["省略已失去可見性的庫"]
```

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思               |
| -------- | -------------------------- |
| 收藏者   | 建立關注關係的使用者       |
| 收藏目標 | 被關注的資源               |
| 收藏關係 | 收藏者與單一目標的配對     |
| 可見性   | 來源領域當次允許曝光的範圍 |

## 操作、流程與授權

開啟收藏清單時傳入本人識別與已收藏的庫識別。

## 業務規則、狀態與例外

判定條件：目前仍允許看到目標庫？符合時，呈現可見的收藏目標；另一條路徑為「省略已失去可見性的庫」。

## 資料、事件與一致性

以收藏者與目標識別組成唯一關係。重複收藏沿用既有關係。

## 介面、依賴與時序

### Context Mapping — 上下文映射

以下為提案中的合作關係。

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["Social"]
  n2["Repository"]
  n0 -->|"收藏者識別"| n1
  n2 -->|"目標工作庫與目前可見性"| n1
```

| 提供方     | 使用方 | 交換的資料或決策       |
| ---------- | ------ | ---------------------- |
| Identity   | Social | 收藏者識別             |
| Repository | Social | 目標工作庫與目前可見性 |

[相關領域設計](repository.md)

## 驗收案例與待決事項

以相同輸入分別準備符合與不符合判定條件的案例，核對「呈現可見的收藏目標」與「省略已失去可見性的庫」兩個可觀察結果。

## 第二階段目標：收藏與追蹤

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

### D55

**收藏**　Social 擁有本人對可見庫的唯一 Star。PUT／DELETE 更改，從個人清單進入時重驗可見性，只顯示本人清單。

**合理調整。** Star 保存庫、Watch 訂閱通知。GitHub 有公開 stargazers；本產品收藏清單限本人，不對外公開工程人員的關注足跡或私庫計數。

`PUT／DELETE me/stars/{repoId}`。`GET me/stars`。[GitHub 產品參照](https://docs.github.com/en/rest/activity/starring)

### D56

**追蹤**　Social 擁有 follower→followee 的有向關係。只許本人追蹤目前開放的另一帳號，取消不依賴對方仍公開。Feed 僅可將它當候選訊號。

**合理調整。** Follow 描述單向人際關係；只可追蹤已同意開放的站內檔案。關閉檔案立即收窄後續活動投影，既有 follow 不授權任何資源。

`PUT／DELETE me/following/{userId}`。`GET me/following`。[GitHub 產品參照](https://docs.github.com/en/get-started/exploring-projects-on-github/following-people)
