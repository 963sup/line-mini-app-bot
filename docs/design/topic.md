# Topic 主題

## 目標、需求與範圍

- **Objective**。以標準主題分類跨庫資源，供可見儲存庫瀏覽。
- **Requirements**。目前有 slug 驗證及查詢介面，主題設定與頁面屬提案。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                              |
| -------- | ------------------------------------------------------------------------- |
| 業務目的 | 以標準主題分類跨庫資源，供可見儲存庫瀏覽。                                |
| 責任分界 | Topic 擁有主題語彙，Repository 擁有庫與主題關聯，Label 持續負責庫內分類。 |

用例流程：依 slug 查詢主題（現有用例）。

```mermaid
flowchart TD
  input["actor 與主題名稱"] --> decision{"actor 存在、slug 合法且已注入來源？"}
  decision -->|是| accept["以 FindVisible 取得該讀者可見的 Topic"]
  decision -->|否| reject["回傳身分、slug 或來源不可用錯誤"]
```

本文為實作提案。Topic 提供跨儲存庫的主題分類與瀏覽，例如 `firestore`。[Label](label.md) 負責儲存庫內的工作分類。

目前已有 slug 值物件及依讀者查詢的應用介面，尚未接上資料儲存、API 或頁面。骨架使用小寫英數及單一連字號分段，長度上限 50。 [Topic 讀取用例](../../backend/internal/business/topic/topic.go)

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語    | 在本頁的意思                     |
| ----------- | -------------------------------- |
| Topic       | 跨工作庫的主題語彙               |
| slug        | 主題的識別字串                   |
| Label       | 單一庫內的分類                   |
| Source      | 依讀者與 slug 查主題的消費端介面 |
| FindVisible | 來源實作必須遵守讀者可見性的查詢 |

- **Actor**。提案中的主題讀者及有 Repository 管理資格的操作者。
- **Resource**。主題名稱、slug、描述、主題頁及庫與主題的關聯。

## 操作、流程與授權

- **Behavior**。現有骨架依 slug 查詢。增加或移除關聯及主題瀏覽為提案。
- **Workflow**。提案流程先驗權設定主題，再經 Topic 頁讀取可見儲存庫。
- **Authorization**。提案中連結寫入須有對應庫管理權，讀取套用各庫可見性。

### 主題入口（提案）

- [Explore](explore.md) 的 Topics 導覽提供主題瀏覽。點選主題後，依 slug 開啟主題頁，查看名稱、描述與可見的相關儲存庫。
- [Search](search.md) 的 Topics 分類依關鍵字查找主題。Repositories 分類可透過 `topic:` 篩選帶有該主題的儲存庫。

### 責任與授權

- Topic 管理標準名稱、唯一 slug 和主題頁。Repository 管理自己與 Topic 的關聯，沿用 Repository 管理權限。
- 重複加入同一主題應得到相同結果。移除關聯只影響該儲存庫。命名沿用現有 slug 驗證，首版保留原 slug。
- 主題頁透過 Repository 可見性政策取得清單。私人、內部或停用的儲存庫不得出現在匿名主題清單，清單如顯示數量也採相同範圍。
- Repository 記錄主題關聯異動，包含行為人、儲存庫、主題、動作與時間。

## 業務規則、狀態與例外

- **Business Rules**。slug 僅允許小寫英數及單一連字號分段，長度上限 50。
- **State**。主題與關聯的正式儲存狀態仍待實作。
- **Lifecycle**。主題可被加入或移除的行為見提案。首版不提供更名與合併。
- **Exception**。無效 slug 由現有用例拒絕。重名、撤權、私人化應納入整合驗收。

## 資料、事件與一致性

- **Data**。尚無資料儲存接線。提案中主題及關聯由各權威來源分別保存。
- **Event**。Repository 主題關聯異動與稽核屬提案。
- **Consistency**。提案要求重複加入結果一致，清單、數量及續頁使用相同可見範圍。

## 介面、依賴與時序

- **Interface**。現有應用查詢介面尚未對外掛載，清冊無獨立 Topic 操作。
- **Sequence**。目前驗證 slug → 呼叫來源查詢。提案才增加管理寫入與 HTTP 到頁面的流程。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Topic"]
  n1["Repository"]
  n2["Explore"]
  n3["Search"]
  n4["Source"]
  n0 -->|"主題識別（提案）"| n1
  n1 -->|"依可見性篩選的主題關聯庫（提案）"| n2
  n1 -->|"依可見性篩選的主題關聯庫（提案）"| n3
  n4 -->|"FindVisible 依 actor 與 slug 回傳可見主題（現有介面）"| n0
```

| 提供方     | 使用方     | 交換的資料或決策                                      |
| ---------- | ---------- | ----------------------------------------------------- |
| Topic      | Repository | 主題識別（提案）                                      |
| Repository | Explore    | 依可見性篩選的主題關聯庫（提案）                      |
| Repository | Search     | 依可見性篩選的主題關聯庫（提案）                      |
| Source     | Topic      | FindVisible 依 actor 與 slug 回傳可見主題（現有介面） |

[領域實作](../../backend/internal/business/topic/)

### 操作與呼叫端清冊

Topic 目前是提案，清冊沒有獨立的 Topic 操作。`explore` 登錄的是現行儲存庫搜尋。主題綁定與依 slug 瀏覽依本頁的交付計畫追蹤。

相關能力鍵為 `explore`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

現有測試核對 slug 與讀者範圍。關聯、移除及轉私人後的清單需待接線驗收。[Topic 查詢測試](../../backend/internal/business/topic/topic_test.go)

### 交付與驗收

最小讀取用例由 Topic 依 slug 取得主題並列出可見儲存庫。最小寫入用例由 Repository 驗權後新增或移除主題關聯。先定義主題資料來源與關聯儲存介面，再由 bootstrap 接上 adapter、HTTP 路由與 MINI App 頁面。測試須從正常入口走到真實儲存讀寫。

先提供 Repository 的主題設定與主題頁，再接入 [Explore](explore.md) 的瀏覽入口，以及 [Search](search.md) 的主題分類及篩選。驗收涵蓋 slug 衝突、無權變更、重複加入、移除及切回私人後清單同步排除。

探索相關的狀態轉換與事件見 [Explore 可見性提案](explore.md#探索可見性提案)及[主題與可見性異動提案](explore.md#探索可見性與主題異動提案)。

### 規則驗收對照

| 情境           | 預期結果                                                           | 證據或完成條件                                                                                               |
| -------------- | ------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| 現有查詢邊界   | 依 slug 規則解析輸入，將讀者身分連同 slug 傳給來源。               | [測試原始碼](../../backend/internal/business/topic/topic_test.go)中的 `TestGetScopesLookupAndNormalizesSlug` |
| 重複關聯及撤回 | 同一主題重複加入不新增第二筆關聯，私人化或移除後相同瀏覽不再回傳。 | **提案驗收**。待主題儲存、API 及頁面接線。                                                                   |

## 第二階段目標：主題設定

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

### D41

**主題**　Topic 擁有唯一正規 slug，每庫最多 20 個主題、每詞最多 50 字元；詞彙識別不可更名或合併，改用另一詞時對該庫替換關聯。具 Maintain 或 Admin 的操作者透過 Repository 增刪 Topic 關聯，對合法的新 slug，先驗管理資格，再由 Topic 的交易埠確保詞彙存在並由 Repository 提交關係。公開頁只列 public 庫，private／internal 的主題關係可在具權的庫頁查閱。無可見關聯時清單為空，主題頁與計數均不暴露私人庫。相同組合唯一。

**合理調整。** GitHub 的主題名稱可公開，讀者可在搜尋看到其有權的私人庫。本產品公眾 Topic 頁只列 public 庫，登入後可在授權範圍搜尋該主題。私庫專用詞不供匿名聯想，避免透露工程代號。庫端角色以 GitHub 的逐動作表 Manage topics 為準。

`PUT／DELETE R/topics/{slug}`。`GET topics/{slug}/repositories`。[GitHub 產品參照](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/classifying-your-repository-with-topics)
