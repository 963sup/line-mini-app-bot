# Explore 資源探索

## 目標、需求與範圍

- **Objective**。讓已登入使用者探索允許發現的儲存庫。
- **Requirements**。現行支援按名稱搜尋與續頁，推薦、主題與趨勢導覽屬提案。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                            |
| -------- | ----------------------------------------------------------------------- |
| 業務目的 | 讓已登入使用者探索允許發現的儲存庫。                                    |
| 責任分界 | Explore 擁有瀏覽與 HTTP 入口，Search 和 Repository 分掌查詢與曝光候選。 |

用例流程：探索工作庫。

```mermaid
flowchart TD
  input["已登入使用者、查詢文字與續頁游標"] --> decision{"身分有效且游標符合本次查詢？"}
  decision -->|是| accept["回傳可曝光的庫摘要與下一頁游標"]
  decision -->|否| reject["拒絕無效身分或錯用游標"]
```

已登入者可從 MINI App 側欄的「探索」進入搜尋，按名稱查詢啟用且開放探索的 Repository 摘要。Explore 的 HTTP 入口委派給 Search 用例。服務只接受 repository 類型，正規化關鍵字後在每頁候選中比對名稱，回傳 ID 與顯示名稱。進入資源詳情另行驗權。[公開查詢契約](../../api/contract/explore/draft.yaml) · [用例與測試](../../backend/internal/business/search/)

### 實作計畫（提案）

#### 最小可執行骨架

現有 Repository 搜尋已有一條完整的讀取接線：Mini App → `GET /api/v1/explore` → Explore query → Repository discovery → Firestore。新增骨架時保留這條既有路徑，逐步接入 [Search](search.md) 和 [Topic](topic.md)。

| 模組    | 第一個可驗收的用例                           | 需要補齊的接線                                                            |
| ------- | -------------------------------------------- | ------------------------------------------------------------------------- |
| Explore | 從全站搜尋入口切換儲存庫與使用者分類         | 頁面與側欄 → 具類型的 API client → Search；依類型呈現結果、錯誤與續頁     |
| Search  | 按已登入者、查詢類型與名稱取得一頁可見摘要   | HTTP 契約與 handler → 查詢服務 → Repository 與帳號來源；由 bootstrap 組裝 |
| Topic   | 綁定主題後，以 slug 讀取含可見儲存庫的主題頁 | Repository 設定入口 → 授權與關聯寫入 → Topic 讀取來源 → API 與頁面        |

每條呼叫鏈至少驗證一次正常操作和一次拒絕或失敗。空目錄、空介面、假資料以及永遠回傳空結果的 handler 不計入交付。

#### 相鄰領域的前置缺口

- **帳號與個人檔案。** 現有登入可回傳本人帳號 ID 和名稱。使用者搜尋還需要公開檔案的資料來源、本人設定可見性的操作，以及供非本人依政策讀取的摘要與總覽。先把這條讀寫鏈接通。
- **Repository 與授權。** 現有 `CanManage`、`CanRead` 和 `ListDiscoverable` 是接線起點。仍須補上可見性變更用例、唯讀總覽政策、主題關聯寫入，以及操作契約和管理介面。
- **其他既有領域。** Issue、Discussion、Label、Milestone、Wiki 等已有實作與 bootstrap 組裝。應按用例逐一盤點入口、授權、持久化與驗收證據，再判定缺的是整條接線、某個操作，或只有測試。各領域有資料夾或 constructor，仍須驗證其正常入口能走到實際結果。

#### 產品範圍

Explore 負責 MINI App 的發現入口與導覽。雛型參考 GitHub 的 Explore、Topics 與 Trending。關鍵字查詢由 MINI App 的全站 [Search](search.md) 入口提供。

| 導覽     | 中文 | 雛型內容                                                                           |
| -------- | ---- | ---------------------------------------------------------------------------------- |
| Explore  | 探索 | 推薦熱門或與使用者興趣相關的儲存庫與主題。                                         |
| Topics   | 主題 | 依主題瀏覽，開啟主題頁後查看可見的相關儲存庫。                                     |
| Trending | 趨勢 | 切換儲存庫（Repositories）與開發者（Developers）榜單，時間篩選為今天、本週、本月。 |

推薦與榜單依資源當下的可見性過濾。個人化訊號、熱門評分與時間區間的計算方式待決。[GitHub Explore](https://github.com/explore) · [GitHub Topics](https://github.com/topics) · [GitHub Trending](https://github.com/trending)

以 GitHub 的 Repository 可見性與搜尋為參考。Explore 首頁提供可探索的儲存庫，搜尋結果顯示「擁有者／儲存庫名稱」以區分同名資源，點開後進入 Repository 詳情。可見性由 Repository 管理，搜尋和詳情共用同一套讀取政策。參考 [GitHub 的儲存庫可見性](https://docs.github.com/en/repositories/creating-and-managing-repositories/about-repositories#about-repository-visibility)。

第一版保留 MINI App 的登入門檻。提案採「私人」與「對已登入者開放」兩種可見性。開放時，已登入者可在 Explore 發現該儲存庫，也可讀取經明確核准的唯讀總覽。私人儲存庫只出現在已授權使用者的「我的儲存庫」。匿名公開、企業內部可見性及私人資源的全域搜尋留待後續規劃。

| 面向          | 建議規則                                                                                                           |
| ------------- | ------------------------------------------------------------------------------------------------------------------ |
| Actor         | 已登入帳號可搜尋。管理曝光的帳號須通過 Repository 授權。                                                           |
| Resource      | Repository 擁有曝光設定。Explore 只讀取搜尋所需的摘要。                                                            |
| Action        | 搜尋、開啟總覽、變更可見性。變更設定前顯示將對外開放的欄位與對象。                                                 |
| Authorization | 由資源擁有者或獲明確委派的管理者變更可見性。Explore 和詳情各自在讀取時檢查授權。                                   |
| Policy        | 預設私人。探索摘要只含類型、ID、可公開的擁有者標籤及名稱。總覽欄位須先核准，成員、內容與寫入操作維持各自權限。     |
| State         | 只有啟用且對已登入者開放的儲存庫能進入 Explore。轉回私人後，新查詢與舊游標續頁都應排除，非成員的總覽連結也應拒絕。 |
| Event         | 曝光變更的稽核由 Repository 負責。若既有交易支援事件紀錄，應一併保存行為人、資源、前後狀態和時間。                 |

#### 個人檔案與曝光（提案）

全站搜尋的「使用者」分類可按顯示名稱及提案中的唯一站內帳號名稱搜尋，點選個人帳號後開啟唯讀個人檔案。網址與結果識別採用站內公開識別，避免同名或更名造成誤認。

個人檔案預設私人，由帳號本人選擇是否對已登入者開放。帳號領域負責可見性與公開欄位，Explore 只讀取最小摘要。首版摘要限公開帳號名稱與顯示名稱。電子郵件、LINE 識別、聯絡方式與私人關係資料排除於搜尋和唯讀檔案之外。個人可見性與 Repository 可見性各自管理。

撤回可見性或停用帳號後，新搜尋和舊游標續頁均排除該帳號，非本人開啟舊個人檔案連結也須重新驗權。帳號領域記錄可見性變更的行為人、前後狀態及時間。帳號名稱的命名與更名規則待確認。

#### 交付順序

1. **Repository 可見性與契約。** 先確認委派管理權及唯讀總覽欄位，再接上設定寫入與總覽授權。驗收涵蓋無權限、版本衝突、重複提交和撤回。既有 `discoverable=true` 只表示目前的搜尋曝光，遷移時須另行取得總覽公開的同意。
2. **Explore 讀取與 Mini App。** 沿用現有查詢及來源 adapter，補上擁有者標籤、同名區分與總覽連結。驗收涵蓋舊資料維持私人、撤回後再搜尋與續頁、舊連結遭拒、空頁仍可續查，以及成員資料與受限內容維持原授權。
3. **使用者搜尋與個人檔案。** 在帳號領域提供搜尋摘要及檔案查詢，並接通全站搜尋的使用者分類。依查詢類型隔離游標。驗收涵蓋同名帳號、私人或停用帳號不列出、非本人無法更改可見性、撤回後舊連結遭拒，以及回應不含私人欄位。首批搜尋分類為儲存庫與使用者。
4. **主題瀏覽。** [Topic](topic.md) 支援設定及查詢關聯後，Explore 再加入主題入口，並由 [Search](search.md) 提供主題搜尋與篩選。組織帳號的曝光政策另行確認。
5. **推薦與趨勢。** 確定排序訊號與時間區間後，再接上推薦及趨勢榜單。驗收涵蓋榜單類型與區間切換，以及資源撤回曝光後的排除。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思               |
| -------- | -------------------------- |
| 曝光候選 | 來源允許用於探索的資源摘要 |
| 游標     | 延續同一探索查詢的位置     |
| 庫摘要   | 探索清單可公開呈現的庫資料 |
| 詳情讀權 | 開啟庫詳情時重新檢查的權限 |

- **Actor**。已登入的 MINI App 使用者。
- **Resource**。可探索 Repository 摘要及查詢的分頁游標。

## 操作、流程與授權

- **Behavior**。以查詢詞取得一頁候選摘要，點選結果後另查詳情。
- **Workflow**。從頁面輸入名稱、提交查詢、載入下一頁、前往資源詳情。
- **Authorization**。入口核驗本人，詳情另行驗權。摘要曝光遵照來源政策。

### 來源與續頁

Repository 擁有曝光欄位與候選查詢；缺少曝光設定的資料不列出。Search Adapter 將來源項目轉為搜尋投影，游標綁定本人、類型與查詢。使用者可在沒有符合項目但仍有游標時繼續載入；來源失敗顯示錯誤。新搜尋以最新請求為準，續頁以 ID 去重。[來源](../../backend/internal/business/search/internal/adapter/repository/source.go) · [查詢](../../backend/internal/business/repository/internal/adapter/firestore/discovery.go) · [畫面](../../frontend/miniapp/src/business/explore/ExploreView.tsx)

## 業務規則、狀態與例外

- **Business Rules**。現行僅接受 repository，依候選名稱比對。
- **State**。查詢只讀。畫面維護請求中、已回應及錯誤狀態。
- **Lifecycle**。每次新查詢建立自己的續頁範圍，切換關鍵字時開始新查詢。
- **Exception**。空結果可有下一頁。來源錯誤獨立呈現。現行 HTTP 省略游標與傳入 `cursor=` 均從首頁查詢並回 200，無效的非空游標回 400。OpenAPI 仍限制已傳入的游標最短為 1 字元。

### 探索可見性（提案）

個人檔案和儲存庫分別保存私人或對已登入者開放的可見性。新增資源或缺少設定時預設私人。舊 `discoverable` 只保留原有摘要語意，需明確同意後才能開放唯讀總覽。

開放或撤回時，來源領域在寫入交易內核對操作者、預期版本及資源狀態。有效變更遞增版本。拒絕與版本衝突保留原狀態。停用或撤回後，驗收須涵蓋搜尋、續頁、主題清單與直接連結。 [授權設計](authorization.md) · [事件模型](#探索可見性與主題異動提案)

## 資料、事件與一致性

- **Data**。回應為 ID 和顯示名稱的摘要，曝光設定由 Repository 持有。
- **Event**。現行讀取不發布事件，可見性及索引異動見提案。
- **Consistency**。續頁游標綁定本人、類型與查詢，畫面採最新請求並以 ID 去重。

### 探索可見性與主題異動（提案）

Identity 記錄個人檔案可見性異動，Repository 記錄儲存庫可見性及主題關聯異動。稽核保存資源、行為人、時間及前後狀態。有效變更與稽核在同一交易保存。相同請求重送不得產生第二筆異動，寫入失敗不得留下成功紀錄。

若日後使用非同步索引，索引依資源版本處理重複及亂序事件。搜尋回應仍以來源領域當下的讀權為準。 [Search](search.md) · [狀態轉換](#探索可見性提案)

## 介面、依賴與時序

- **Interface**。公用操作為 searchExplore，入口與呼叫端見清冊。
- **Sequence**。頁面 → HTTP 驗證 → Search 比對候選 → 回傳摘要與游標 → 詳情另行驗證。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Repository"]
  n1["Search"]
  n2["Explore"]
  n0 -->|"可曝光的庫摘要"| n1
  n1 -->|"搜尋結果與續頁游標"| n2
```

| 提供方     | 使用方  | 交換的資料或決策   |
| ---------- | ------- | ------------------ |
| Repository | Search  | 可曝光的庫摘要     |
| Search     | Explore | 搜尋結果與續頁游標 |

[領域實作](../../backend/internal/business/explore/)

### 操作與呼叫端清冊

現行操作是 `searchExplore`，由 MINI App 探索頁呼叫。Explore 負責 HTTP 入口並委派 [Search](search.md) 查詢。擴充搜尋分類見 [Search](search.md)，主題瀏覽見 [Topic](topic.md)。

能力鍵為 `explore`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力      | 契約                                                | 傳輸介面                                                                        | 業務規則或用例                                           |
| --------- | --------------------------------------------------- | ------------------------------------------------------------------------------- | -------------------------------------------------------- |
| `explore` | [請求與回應](../../api/contract/explore/draft.yaml) | [入口](../../backend/internal/business/explore/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/search/search.go) |

## 驗收案例與待決事項

測試核對查詢正規化、可見資料及跨查詢游標拒絕。整合變更須裁決空字串的契約語意。相容性方案是沿用現行 HTTP 將空字串視同省略，並同步 OpenAPI 與 HTTP 驗收。若要拒絕空字串，須先確認既有使用端及發布相容性。[查詢測試](../../backend/internal/business/search/search_test.go)

### 規則驗收對照

| 情境             | 預期結果                                                                   | 證據或完成條件                                                                                                                                                                |
| ---------------- | -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 搜尋與續頁       | 每頁依名稱過濾，以目前查詢範圍核驗游標，來源失敗傳遞為錯誤。               | [測試原始碼](../../backend/internal/business/search/search_test.go)中的 `TestSearchFiltersOneVisiblePageAndScopesCursor`、`TestSearchRejectsInvalidInputAndUnavailableSource` |
| 已曝光摘要與詳情 | 只回傳啟用且允許曝光的庫。點擊後依詳情操作重查庫權。                       | [TestExploreDiscoveryDoesNotGrantRepositoryAccess](../../backend/internal/bootstrap/repository_test.go) 從 HTTP 到 Firestore 核對曝光、停用與詳情權限。                       |
| 省略與空游標     | 現行兩者均讀首頁並回 200，無效非空游標回 400。決策後以三種輸入鎖定相容性。 | [TestExploreCursorHTTPBaseline](../../backend/internal/business/explore/internal/adapter/http/routes_test.go) 固定現行 HTTP 結果。OpenAPI 仍待裁決。                          |
