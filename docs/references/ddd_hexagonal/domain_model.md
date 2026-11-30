# 領域模型

從身分延續、值的等價性與建立時規則推導模型。以下均為假設性示例。

<a id="domain-model"></a>

## 領域模型（Domain Model）

用業務語言表達狀態、行為與規則的模型。

從操作與反例找出規則擁有者，讓模型方法保護狀態；DTO 與資料表各自演進。

邀請模型以期限、接受者和狀態決定是否可接受，API 欄位只負責傳輸。

<a id="domain-modeling"></a>

## 領域建模（Domain Modeling）

由場景、語言、決策和反例反覆修正模型。

先畫正常與例外流程，標出規則擁有者、有效時間與一致性要求，再選模型結構。

對照接受、撤銷、到期同時發生的例子，確認哪些結果可成立。

### 從訪談得到可被推翻的規則

請提出需求的人與實際操作的人各講一件已發生的案例，依時間排出「誰提出意圖、依哪個事實判斷、結果由誰承認」。可用 [EventStorming](strategic_design.md#eventstorming) 將命令、已發生的業務事件與爭議詞貼在同一時間線上。圖上的事件先當作探索用語，待交付需求確立後才決定是否持久化或發布。

例如同一句「已核准」，審核人可能指決定已記錄，員工可能指新班次已可查。請雙方回答「記錄成功但查詢仍顯示舊值，算不算完成？」記下規則擁有者、可接受延遲與反例。若答案衝突，先標記待決策，再回到[上下文映射](context_integration.md#context-mapping)釐清詞義；不能由程式設計者替業務決定。

### 探索完成後

把已確認規則轉成[不變條件](aggregate.md#invariant)，用[狀態機](domain_rules.md#state-machine)列出合法與拒絕轉換，以[聚合](aggregate.md#aggregate)界定提交範圍，再依[模型審查](README.md#domain-model-review)核對反例、規則擁有者與驗收證據。尚未解決的熱點保留負責人及待決問題。

<a id="entity"></a>

## 實體（Entity）

Entity 以身分延續來識別。同一身分的狀態可以改變；欄位相同但身分不同，仍是兩個實體。是否需要 Entity，取決於業務是否追蹤「同一個對象」，不取決於資料表是否有主鍵。

### 適用判斷與責任

先定義識別範圍、生命週期與合法狀態轉換，再決定識別碼。跨渠道的相同字串不一定是同一身分；Aggregate 內部實體也可能只需要局部識別。

Entity 應透過具名業務行為改變狀態，維持自己負責的規則。只有 Aggregate Root 是整個一致性邊界的入口，不能因為 Entity 有 ID 就讓外部繞過根修改它。Repository 保存的是模型需要的狀態，不替實體定義業務身分。

### 設計例子

例如，同一關係的角色可由 member 改成 owner，關係的識別不必改變；移除後重新加入是否沿用身分，必須由領域明確定義。

### 設計產出與核對

記錄 ID 的範圍、產生者、生命週期、合法行為及版本語意。核對同 ID 的不同狀態仍屬同一實體，並明確處理重建舊狀態與重複建立。

概念參考：[Microsoft Learn：戰術 DDD](https://learn.microsoft.com/en-us/azure/architecture/microservices/model/tactical-domain-driven-design)。僅採概念，不採其微服務部署前提。

<a id="identity"></a>

## 識別（Identity）

讓實體跨狀態變化仍可被辨認的識別。

選擇唯一性範圍與生命週期；跨上下文識別必須有映射，租戶範圍依契約核對。

邀請接受前後沿用 InvitationID，使用者的顯示名稱或 Email 可改變。

<a id="value-object"></a>

## 值物件（Value Object）

Value Object 以內容判等，沒有需要獨立追蹤的生命週期。領域上相等的兩個值可以互換；變更時以新值取代舊值。

### value-object：適用判斷與責任

以需要一起解釋的值封裝語意，例如時間區間必須同時包含起訖及其合法關係。不要只因幾個欄位常一起出現就包成沒有規則的型別。

建立入口驗證值本身的合法性；是否可以用在目前操作中，由模型或用例依上下文判斷。不可變性包含避免暴露可直接修改的 slice、map 或指標；語言的 struct 宣告本身不保證不可變。

內容判等前須定義單位、時區、大小寫及正規化規則，不能任意清洗識別碼。識別碼也可用值物件表達，但被它識別的對象仍可能是 Entity。

### value-object：設計例子

以 ResourceRef 為例，渠道、資源種類與 ID 三者按各自的識別規則相等時，兩個引用即相等。建構時可驗證必要欄位和種類代碼的格式；若領域語言定義封閉的種類集合，也可驗證代碼屬於該集合。同一個合法引用在資源停用後仍然是同一個值。資源是否存在、該種類是否可參與此操作，以及 Actor 能否操作，分別由用例取得外部事實及套用政策判定。

ResourceRef 可識別外部資源，但自身沒有需追蹤的生命週期，因此按值建模。這個例子只定義引用的語意，沒有決定該值所在的 Go 檔案或 Aggregate。

### value-object：設計產出與核對

列出欄位、相等性、正規化、非法值、不可變性及建立失敗結果。核對替換值不會偷偷改變其他持有者的狀態。

概念參考：[Microsoft Learn：戰術 DDD](https://learn.microsoft.com/en-us/azure/architecture/microservices/model/tactical-domain-driven-design)。僅採概念，不採其微服務部署前提。

<a id="domain-primitive"></a>

## 領域基本型別（Domain Primitive）

封裝單一領域概念與有效值的小型型別，常以值物件實作。

在建構時檢查格式與範圍，明定零值、單位和相等性；需外部狀態的資格檢查另行處理。

有效的 InvitationID 是一個識別值，其格式與作用域可在建立時驗證。被識別的 Invitation 是有生命週期的實體。該邀請是否存在由用例經儲存庫查詢；查得到也仍須檢查是否可以執行當前操作。

<a id="factory"></a>

## 工廠（Factory）

封裝領域物件的建立過程，讓呼叫端取得符合建立時不變條件的完整物件，無須知道內部組裝細節。當 Aggregate 或複雜 Value Object 的建立需要多個步驟、規則或內部物件時，可採用 Factory；簡單建立可保留具名建構函數，不要求每個 Entity 都有獨立工廠。

Factory 屬於戰術設計概念，不新增一個限界上下文，也不等同 GoF 的 Abstract Factory 或 Factory Method 類別結構。

### 責任與邊界

| 概念                  | 負責什麼                                                                                 |
| --------------------- | ---------------------------------------------------------------------------------------- |
| Factory／具名建構函數 | 建立新的完整領域物件，驗證必要輸入與初始狀態；建立失敗不回傳可用的半成品。               |
| Aggregate Root        | 保護 Aggregate 在建立後各次狀態變更的不變條件；Factory 不能取代這項責任。                |
| Application           | 取得可信身分、時間、識別碼及必要外部事實，協調授權、Factory、交易與保存。                |
| Repository            | 載入與保存 Aggregate。重建既有物件須保留原識別、版本與歷史狀態，不重跑「新建」業務流程。 |
| Bootstrap             | 組裝服務與技術依賴；建立 SDK client 或注入 adapter 不等於領域 Factory。                  |

純領域 Factory 不直接呼叫 HTTP、Webhook 或資料庫，不在建立過程發通知或提交交易。需要最新資料才能成立的規則，由 Application 在一致性邊界內取得事實並協調；Factory 對傳入值驗證成功，不代表資料庫唯一性、授權或併發檢查已完成。

### 如何選擇實作形式

- 建立規則簡單時，用模型所在套件的具名建構函數即可。
- 建立 Aggregate 內部 Entity 時，優先透過 Aggregate Root 的業務方法，避免呼叫端繞過根直接插入物件。
- 組裝複雜且不適合放在模型本身時，再抽出獨立 Factory；建立語意仍應使用通用語言。
- 不強制建立 `domain/factory/` 目錄、Factory interface 或一對一 Factory 類別；依實際責任與依賴決定位置。

### 成員管理設計例子

以下以建立成員邀請為例。

若成員管理規則要求「新範圍建立時必須有首位 Owner」，可由 `OpenScope` 的建立函數一次產生範圍與初始 Owner 關係，拒絕缺少建立者的輸入。Application 再協調資源建立及成員資料原子保存。

如果 Owner 關係與範圍屬於同一 Aggregate，Factory 必須回傳完整 Aggregate；如果設計為不同 Aggregate，跨兩者的一致性由用例與交易策略明確處理，不能只因共用一個 Factory 就宣稱原子性成立。後續移除 Owner，仍由對應模型與交易規則保護最後一位 Owner。

### factory：設計產出與核對

記錄建立入口、輸入事實的提供者、建立時必須成立的規則、回傳的 Aggregate 邊界與失敗結果。區分新建與持久資料重建，說明哪些規則仍需交易保證；驗收時核對無效輸入不產生可用半成品、重建不觸發新建副作用。

概念依據：Eric Evans，[_Domain-Driven Design Reference_，2015-03，Factories](https://www.domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf)。2026-11-21 核對。
