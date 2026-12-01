# 企業

## 目標、需求與範圍

- **Objective**。管理企業、旗下組織及企業團隊治理。
- **Requirements**。支援開通、直接成員角色及旗下關係操作。
- **Boundary**。Organization 可獨立存在，Team 保有其識別及團隊生命週期。

Enterprise 管理企業治理範圍及旗下組織。Organization 可獨立存在，也可加入一個企業。

## 主體、資源與所有權

- **Actor**。具開通資格的帳號、企業管理者及有效成員。
- **Resource**。Enterprise、角色與旗下組織、企業團隊的指派關係。

## 操作、流程與授權

- **Behavior**。建立企業、關聯旗下組織、管理直接角色及指派。
- **Workflow**。核對開通或管理資格，依目標關係建立、更新或撤除指派。
- **Authorization**。角色、企業歸屬與開通資格依各操作核對。

### 操作與責任邊界

企業管理者可將企業管理的 Team 指派給旗下組織。交易核對 Team 與目標組織的企業歸屬，依組織及 Team 的組合鍵處理重送。

[領域規則](#領域規則) · [開通資格](authorization.md#企業自助開通資格) · [操作矩陣](authorization.md#操作矩陣)

## 業務規則、狀態與例外

- **Business Rules**。指派限定同一企業。企業須保留有效 Owner。
- **State**。企業、成員角色與指派採各自的治理狀態。
- **Lifecycle**。開通建立企業，角色與旗下指派可調整或解除。
- **Exception**。跨企業指派和不合法的 Owner 異動依契約拒絕。

### 領域規則

| 資料或操作                   | 規則與驗收條件                                                                                                                                                      |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `enterprises/{enterpriseId}` | 企業集中管理旗下組織與 Enterprise Team。Organization 可獨立存在，加入企業後以 enterpriseId 指向一個 Enterprise。                                                    |
| 指派企業 Team                | 具企業 Team 指派權的管理者指定旗下 Organization。後端核對 Team 的管理企業與目標組織的企業相同，再依組織與 Team 的組合鍵寫入；跨企業一律拒絕，重送不產生第二份名單。 |
| 移除指派                     | 刪除指定組織的指派。依賴這筆指派的授權即失效，其他組織的指派與企業成員名單維持有效。                                                                                |

直接成員角色異動與最後一位 Owner 的保護條件見[資格治理矩陣](authorization.md#操作矩陣)。

[Enterprise 實作](../../backend/internal/business/enterprise/)

## 資料、事件與一致性

- **Data**。企業及開通資格依領域保存，組織及 Team 保有各自文件。
- **Event**。異動結果與治理稽核依授權矩陣定義。
- **Consistency**。交易重查歸屬與角色，指派以組織和 Team 組合鍵防重。

## 介面、依賴與時序

- **Interface**。治理 HTTP 與私聊開通入口見清冊。
- **Dependency**。Identity、Membership、Organization 與 Team 提供相關事實。
- **Sequence**。驗證操作者 → 載入企業與目標 → 重查資格及歸屬 → 提交或回傳拒絕。

### 契約與驗證入口

[HTTP 契約](../../api/contract/enterprise/enterprises.yaml) · [實作與測試](../../backend/internal/business/enterprise/adapter/firestore/)

### 操作與呼叫端清冊

`enterprise` 的現行治理操作及呼叫端見 `operations`。`enterprise.types` 提供共用契約型別。私聊建立企業經 `lineDispatch` 的 `organization` 入口，再執行企業開通規則。

能力鍵為 `enterprise`、`enterprise.types`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

核對首次開通、重複開通及無開通資格的結果。[開通測試](../../backend/internal/business/enterprise/adapter/firestore/provisioning_test.go)

### 規則驗收對照

| 情境             | 預期結果                                                   | 證據或完成條件                                                                                                                                                                                               |
| ---------------- | ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 開通與重送       | 符合資格時可建立企業，重送重查目前資格及原操作的生命週期。 | [測試原始碼](../../backend/internal/business/enterprise/adapter/firestore/provisioning_test.go)中的 `TestProvisioningReplayRevalidatesLifecycle`                                                             |
| 最後一位 Owner   | 並行撤除 Owner 時至少保留一位有效 Owner。                  | [測試原始碼](../../backend/internal/business/enterprise/adapter/firestore/provisioning_test.go)中的 `TestConcurrentOwnerDeparturesPreserveOneOwner`                                                          |
| 企業旗下團隊指派 | 同企業可指派，跨企業請求拒絕。移除後依該指派的資格失效。   | [TestTeamWritesRequireActiveLifecycle](../../backend/internal/business/team/adapter/firestore/assignment_lifecycle_test.go) 核對同企業指派、跨企業與停用拒絕，以及移除後不再出現在經指派取得的組織範圍目錄。 |
