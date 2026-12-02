# 架構規範

專案預設採模組化單體與輕量 Hexagonal Architecture，以最少必要複雜度維持清楚邊界。

## 原則

- 業務能力依 bounded context 分組；同一程序不代表可以跨模組存取內部資料。
- 依賴指向業務核心。Domain 不依賴 HTTP、LINE、Firestore 或雲端 SDK。
- Application 協調用例，定義它需要的最小 port。
- Adapter 實作 port 並轉譯外部格式、錯誤與生命週期。
- Bootstrap 是 composition root，只建立依賴、註冊入口與管理啟停，不承載業務判斷。
- 同一操作由 HTTP、LINE 或工作程序觸發時，應共用用例而不是複製規則。

## 選擇抽象

先採直接、可讀的實作。只有在責任、變更原因或替換需求已被證明時才抽介面或共用元件。相似程式若屬於不同 bounded context，可以分開保留；不得為消除外觀重複而混合業務語意。

目前不預設引入微服務、通用 Repository framework、完整 CQRS、Event Sourcing 或事件平台。需要獨立部署、不同擴展特性、可靠事件歷史或明確讀寫模型差異時，才透過 ADR 重新評估。

## 模組公開邊界

模組以公開契約界定可用能力與資料所有權。業務契約須保持輕量，並由消費端定義所需的最小介面。模組需要組裝資料庫或網路 Adapter 時，可提供獨立的組裝套件，由 Bootstrap 建構並注入。其他業務模組只能依賴業務契約。實作以 Go `internal` 封裝。沒有獨立組裝需求的模組可維持單一公開套件。

架構測試應檢查各套件責任、允許的消費者、依賴方向與資料所有權。跨模組整合測試如需組裝正式實作，應明列測試入口並同時保留正式程式的匯入限制。

## 跨邊界操作

跨模組合作必須有具名契約與擁有者。同步呼叫要定義期限、取消與錯誤；非同步流程要定義事件版本、去重、排序、重試與停止條件。需要與寫入一致的授權、版本與狀態檢查，必須放在同一交易協調內。

## 變更準則

具實質影響的架構變更依[工程決策規範](engineering.md)留下可追溯的事實、因果機制、替代方案及取捨，並核對依賴方向、相容性、回退與驗收結果。跨越多個模組或難以逆轉的決策記錄於 [ADR](../decisions/README.md)。

## 架構與所有權

- MUST apply the approved ownership and dependency rules until an authorized architecture decision replaces them. If an existing boundary or dependency causes the defect, use the change process above to correct it under the [engineering standard](engineering.md#第一性原理與根因修復).
- MUST maintain Single Source of Truth for every business rule, contract, data model, and configuration.
- MUST define cross-context interactions through explicit capability boundaries.
- MUST follow the authoritative architecture specifications.
- MUST document material architectural decisions and their trade-offs.

- MUST NOT violate approved bounded-context boundaries or dependency directions.
- MUST NOT introduce circular dependencies.
- MUST NOT access another bounded context's internal implementation or persistence directly.
- MUST NOT write data owned by another bounded context; cross-context changes MUST use an explicit capability contract owned by the responsible context.
- MUST NOT introduce competing architectures for existing capabilities.
- MUST NOT move responsibilities without establishing their owning context and protecting supported consumers through a compatible contract or an authorized migration.
- MUST NOT introduce infrastructure, transport, framework, or external SDK dependencies into domain models.
- MUST NOT place authoritative business rules in transport adapters or infrastructure.
- MUST NOT create parallel implementations of authoritative business rules.
- MUST NOT couple adapters through another adapter's internal types, persistence models, or provider-specific behavior.
- MUST NOT implement separate authoritative business rules for HTTP, LINE chat, LINE group, MINI App, or other delivery channels.

- SHOULD organize business capabilities around bounded contexts and ownership.
- SHOULD use ubiquitous language consistently across implementation and documentation.
- SHOULD model business behavior through explicit commands, queries, policies, and events where appropriate.
- SHOULD introduce aggregates, entities, and value objects when domain semantics require them.
- SHOULD keep bounded contexts internally cohesive and externally loosely coupled.
- SHOULD use the smallest interface that satisfies the caller's requirements.

- SHOULD NOT split cohesive business capabilities into unnecessarily small modules.
- SHOULD NOT merge unrelated capabilities solely to reduce package counts.
- SHOULD NOT introduce shared business packages without clear ownership.
- SHOULD NOT introduce intermediate services that merely forward calls without adding boundary responsibilities.
- SHOULD NOT create cross-context abstractions that obscure business semantics.
- SHOULD NOT introduce distributed services when an existing modular deployment satisfies requirements.
- SHOULD NOT introduce hidden dependencies through global mutable state or service locators.
- SHOULD NOT move domain-specific behavior into shared packages merely to avoid bounded-context ownership.
- SHOULD NOT expose internal domain implementations as cross-context contracts when an explicit capability contract is sufficient.

- MAY introduce additional domain layers when required by demonstrated business semantics.
- MAY extract shared capabilities when stable ownership and genuine reuse are established.
- MAY introduce new bounded contexts when independently owned business capabilities emerge.
- MAY introduce new architectural patterns when existing patterns cannot adequately satisfy validated requirements.
- MAY use feature flags to support reversible rollout or migration.

## 業務與資源建模

- MUST identify the Actor, Resource, Action (including queries), Authorization, Policy, State and Event (or its absence), together with the observable result according to the [use-case design concepts](../design/model/business_capability_model.md#用例設計概念). These dimensions describe each use case. A new package or bounded context requires separate evidence of ownership and an independent reason to change.
- MUST model concepts with different authority, lifecycle, or semantics separately.
- MUST assign each business rule to its owning bounded context.
- MUST enforce business invariants before changing resource state.
- MUST define valid state transitions, preconditions, outcomes, and side effects.
- MUST preserve resource identity and lifecycle consistency.

- MUST NOT bypass business invariants or legal state transitions.
- MUST NOT perform state-changing operations through read-only queries.
- MUST NOT allow non-owning modules to independently redefine resource behavior.
- MUST NOT reuse resource identifiers with incompatible semantics.
- MUST NOT publish events representing uncommitted or nonexistent business facts.
- MUST NOT equate Actor with Role, Identity with Membership, Resource with Capability, Action with Event, State with Permission, or Projection with Aggregate.
- MUST NOT use an external platform identifier as canonical domain identity unless the owning domain explicitly defines and controls that identity's meaning and lifecycle.

- SHOULD NOT create orphaned or cyclic relationships in hierarchical resource models.
- SHOULD NOT mutate published template revisions in place.
- SHOULD NOT retroactively modify instantiated objects solely because their source template changed.
- SHOULD NOT infer missing quantities, units, or contractual requirements as verified source facts.
- SHOULD NOT remove source provenance from derived business objects without an explicit retention decision.

## 寫入決定與提交

- MUST 指出使這筆寫入合法的可變事實、各自的權威來源及判定時點。Firestore 能在同一交易觀察的授權、資源歸屬、業務狀態與版本，須在每次交易嘗試中重新判定。前置查詢可供導覽或提早拒絕；它取得的布林值不能取代提交判定。
- MUST 以操作者及具名資源範圍調用擁有者的交易內操作，讓資料、收據、必要稽核與待送紀錄一起成功或失敗。依用例定義重送要重查的資格、可重用的結果，以及結果未知時可安全重試的識別鍵。
- MUST 區分服務收到請求的時間、外部資格觀察時間、事件發生時間與資料提交時間。外部查驗需說明無法取得結果時的行為與查驗後的撤權窗口；外部發布需說明確認遺失時的去重及恢復方式。交易 callback 不執行外部寫入或傳送。
- SHOULD 以受控測試資料在相關邊界改變資格、順序或版本。除回傳錯誤外，對照主資源版本、子文件、索引、收據及待送紀錄；可重試操作應驗證同鍵重送與競爭結果。[驗證流程](../workflows/verification.md)

## 狀態轉換契約

以明確的業務狀態與合法轉換描述資源生命週期，避免從零散布林值或 UI 文案推定。每個轉換需交代下列條件。

| 欄位          | 內容                       |
| ------------- | -------------------------- |
| Command       | actor 的具名意圖           |
| Current state | 判斷時讀到的權威狀態與版本 |
| Guard         | 授權、資料完整性與業務條件 |
| Next state    | 成功後唯一合法狀態         |
| Result        | 呼叫端可觀察的資料與錯誤   |
| Side effects  | 提交後才執行的外部動作     |
| Evidence      | 必要事件、收據或稽核       |

### 並行與重送

狀態轉換使用版本或交易保護，避免舊畫面覆寫新結果。相同 idempotency key 與相同內容可以回覆原結果；相同鍵搭配不同內容必須拒絕。回應遺失時以原鍵重試或查詢結果，不把 timeout 當成「未執行」。

### 失效與刪除

停用、封存、撤銷、過期與實體刪除是不同轉換。業務失效通常先阻止新操作並保留必要歷史；資料清除需另定保存、子集合、外部引用與恢復規則。

模組拆分須逐一消除原有 import 例外，以架構測試拒絕新的跨域 Adapter 依賴。資料寫入與組裝責任依[目標邊界](../architecture/boundaries.md#目標模組與資料所有權)。
