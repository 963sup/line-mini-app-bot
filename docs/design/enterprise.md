# 企業

## 目標、需求與範圍

- **Objective**。管理企業、旗下組織及企業團隊治理。
- **Requirements**。支援開通、直接成員角色及旗下關係操作。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                             |
| -------- | -------------------------------------------------------- |
| 業務目的 | 管理企業、旗下組織及企業團隊治理。                       |
| 責任分界 | Organization 可獨立存在，Team 保有其識別及團隊生命週期。 |

用例流程：指派企業團隊。

```mermaid
flowchart TD
  input["企業、目標組織、Team 及操作者"] --> decision{"角色與目標歸屬均符合企業範圍？"}
  decision -->|是| accept["保存組織與團隊的指派關係"]
  decision -->|否| reject["拒絕跨企業指派"]
```

Enterprise 管理企業治理範圍及旗下組織。Organization 可獨立存在，也可加入一個企業。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| 企業     | 旗下組織與企業團隊的治理範圍 |
| 指派關係 | 企業對旗下資源的關聯         |
| 企業角色 | 直接作用於企業範圍的成員角色 |
| 旗下組織 | 具有本企業歸屬的組織         |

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
- **Sequence**。驗證操作者 → 載入企業與目標 → 重查資格及歸屬 → 提交或回傳拒絕。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Organization"]
  n1["Enterprise"]
  n2["Team"]
  n3["Membership"]
  n4["Identity"]
  n0 -->|"被指派的組織識別"| n1
  n2 -->|"被指派的企業團隊識別"| n1
  n1 -->|"ResourceScope 企業存在與停用狀態"| n3
  n1 -->|"上層企業狀態"| n2
  n1 -->|"企業開通與歸屬範圍"| n0
  n3 -->|"企業範圍內的角色"| n1
  n4 -->|"治理操作者的站內識別"| n1
```

| 提供方       | 使用方       | 交換的資料或決策                 |
| ------------ | ------------ | -------------------------------- |
| Organization | Enterprise   | 被指派的組織識別                 |
| Team         | Enterprise   | 被指派的企業團隊識別             |
| Enterprise   | Membership   | ResourceScope 企業存在與停用狀態 |
| Enterprise   | Team         | 上層企業狀態                     |
| Enterprise   | Organization | 企業開通與歸屬範圍               |
| Membership   | Enterprise   | 企業範圍內的角色                 |
| Identity     | Enterprise   | 治理操作者的站內識別             |

[領域實作](../../backend/internal/business/enterprise/) · [消費端介面](../../backend/internal/business/enterprise/internal/application/port/) · [服務接線](../../backend/internal/bootstrap/membership.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/enterprise/enterprises.yaml) · [實作與測試](../../backend/internal/business/enterprise/internal/adapter/firestore/)

### 操作與呼叫端清冊

`enterprise` 的現行治理操作及呼叫端見 `operations`。`enterprise.types` 提供共用契約型別。私聊建立企業經 `lineDispatch` 的 `organization` 入口，再執行企業開通規則。

能力鍵為 `enterprise`、`enterprise.types`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力         | 契約                                                         | 傳輸介面                                                                           | 業務規則或用例                                                                         |
| ------------ | ------------------------------------------------------------ | ---------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| `enterprise` | [請求與回應](../../api/contract/enterprise/enterprises.yaml) | [入口](../../backend/internal/business/enterprise/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/enterprise/internal/adapter/firestore/store.go) |

## 驗收案例與待決事項

核對首次開通、重複開通及無開通資格的結果。[開通測試](../../backend/internal/business/enterprise/internal/adapter/firestore/provisioning_test.go)

### 規則驗收對照

| 情境             | 預期結果                                                   | 證據或完成條件                                                                                                                                                                                                        |
| ---------------- | ---------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 開通與重送       | 符合資格時可建立企業，重送重查目前資格及原操作的生命週期。 | [測試原始碼](../../backend/internal/business/enterprise/internal/adapter/firestore/provisioning_test.go)中的 `TestProvisioningReplayRevalidatesLifecycle`                                                             |
| 最後一位 Owner   | 並行撤除 Owner 時至少保留一位有效 Owner。                  | [測試原始碼](../../backend/internal/business/enterprise/internal/adapter/firestore/provisioning_test.go)中的 `TestConcurrentOwnerDeparturesPreserveOneOwner`                                                          |
| 企業旗下團隊指派 | 同企業可指派，跨企業請求拒絕。移除後依該指派的資格失效。   | [TestTeamWritesRequireActiveLifecycle](../../backend/internal/business/team/internal/adapter/firestore/assignment_lifecycle_test.go) 核對同企業指派、跨企業與停用拒絕，以及移除後不再出現在經指派取得的組織範圍目錄。 |

### 組織掛接與解除

企業與組織的共同 Owner 可在企業管理中輸入組織 ID，讀取目前關聯並確認加入或解除。每次操作在同一交易檢查雙端有效治理資格。組織記錄當前企業及關聯 revision，每次實際變更將 revision 加一並記錄前後企業、操作者與時間。命令攜帶讀取時的 revision。同一操作者重送剛完成的相同命令會取得原結果，其他過期命令回傳衝突。組織須先解除現有關聯，才可掛接另一企業。[操作契約](../../api/contract/enterprise/enterprises.yaml)

Repository Owner 啟用 internal 時確認當下的企業關聯 revision。解除後，即使再掛接到同一企業，仍需重新讀取設定、確認 internal 才可恢復企業讀權。未撤除的個別授權依自己的來源判定。[可見性驗收](../../backend/internal/bootstrap/repository_visibility_test.go)

## 第二階段目標：企業開通與治理

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

組織附屬關係由 Organization 提供。Enterprise 設定組織庫可用的 visibility 集合；private 必須可用。收緊政策時，既有不合規庫即按 private 提供服務，標記需 Owner 處理；其後即使放寬政策也不自動重開。企業資格查詢失敗時不回退到公開快取。企業管理職與同企業組織成員是不同事實，後者才可從 internal 取得內容讀權。

### D17

**企業建立**　沿用具資格者入口及一次性 entitlement，建立成功後顯示旗下組織入口。重試先驗現行資格及原企業，未具資格者不得用隱藏連結開通。

**合理調整。** GitHub 企業開通受方案與供應條件限制，本產品以既有企業 entitlement 取代付費帳務。個人或組織 Owner 沒有自動開通權，避免任一經理自行建立治理邊界。

沿用 createEnterprise、getEnterprise。從已驗證 entitlement 取得開通能力。[GitHub 產品參照](https://docs.github.com/en/admin/managing-your-enterprise-account/creating-an-enterprise-account)

### D20

**企業設定**　企業 Owner 管角色、連結與所屬組織可選的儲存庫可見性及治理操作上限。企業 Manager 僅沿用既有 Team 職責。讀取有效政策時讓較嚴格範圍生效。組織連結仍要求雙方治理資格。

**等價轉譯。** 企業治理政策可限制旗下組織，企業管理能力與工作內容權分開。本產品收緊公開政策後立即限制既有讀取，避免沿用舊連結越過新上限。

`PATCH enterprise/policy`。沿用組織連結及角色命令，不接受任意 policy 表達式。[GitHub 產品參照](https://docs.github.com/en/admin/concepts/security-and-compliance/enterprise-policies)
