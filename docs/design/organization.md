# 組織

## 目標、需求與範圍

- **Objective**。提供組織治理及使用者目前組織的選取。
- **Requirements**。支援建立、情境讀取與選取、所有權移轉。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                      |
| -------- | ----------------------------------------------------------------- |
| 業務目的 | 提供組織治理及使用者目前組織的選取。                              |
| 責任分界 | Organization 擁有組織情境及治理操作，成員關係依 Membership 維護。 |

用例流程：移轉組織擁有權。

```mermaid
flowchart TD
  input["組織、當前 Owner、目標成員與版本"] --> decision{"目前擁有者、目標資格及版本均有效？"}
  decision -->|是| accept["交易內更新歸屬及相關資格"]
  decision -->|否| reject["拒絕移轉並保留原 Owner"]
```

Organization 擁有組織基本資料與治理用例。現行每個組織有一位 Owner。第二階段的治理集合及舊入口相容規則見[組織擁有者](#d02)。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語      | 在本頁的意思                 |
| ------------- | ---------------------------- |
| 組織          | 擁有治理設定的資源           |
| 組織成員      | 在此組織範圍具有資格的使用者 |
| Owner         | 目前擁有組織的主體           |
| OwnerRevision | 供交易核對的擁有者與版本事實 |

- **Actor**。登入使用者、現任 Owner、有效成員及建立者。
- **Resource**。Organization、有效 Owner、組織偏好與企業關係。

## 操作、流程與授權

- **Behavior**。建立組織、切換情境與移轉所有權。
- **Workflow**。HTTP 或 LINE 進入建立，使用者可從可見組織中切換目前情境。
- **Authorization**。操作須核對當前資格。移轉限現任 Owner 且目標為有效成員。

### 操作與責任邊界

建立組織時為建立者建立初始資格。現任 Owner 可移轉所有權給有效成員，交易同步更新 Owner 與版本。原 Owner 保留一般成員資格。

[領域規則](#領域規則) · [組織偏好與 Owner 移轉](authorization.md#組織偏好與-owner-移轉) · [資格權威](authorization.md#權威與狀態)

## 業務規則、狀態與例外

- **Business Rules**。每個組織有一位現任 Owner，原 Owner 移轉後保留一般成員資格。
- **State**。組織存在狀態、Owner 版本及使用者情境各自維護。
- **Lifecycle**。建立時設定初始 Owner。後續可移轉或切換所選組織。
- **Exception**。過期資格或版本衝突依契約處理，偏好本身不授予資源權限。

### 領域規則

現行每個組織有一位 Owner。第二階段的治理集合及舊入口相容規則見[組織擁有者](#d02)。建立組織時，後端以登入者建立正式成員資格與初始所有權，組織文件的 `createdBy` 保存建立者。只有現任 Owner 可將所有權移轉給有效成員；交易同步更新 Owner 與版本，原 Owner 保留一般成員資格。權威欄位與資格判定見[成員治理](authorization.md#權威與狀態)。

## 資料、事件與一致性

- **Data**。組織文件保留建立者，Owner 依資格狀態保存，偏好限定使用者。
- **Event**。建立與移轉的稽核及可觀察結果依治理規則，不用偏好作授權。
- **Consistency**。建立、初始資格及移轉相關更新依交易保護。

## 介面、依賴與時序

- **Interface**。組織情境及 Owner 操作見 HTTP 清冊。私聊建立另見 LINE 分派。
- **Sequence**。驗證主體 → 載入當前組織與資格 → 交易建立、移轉或保存偏好 → 回傳結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Membership"]
  n1["Organization"]
  n2["Enterprise"]
  n3["組織治理"]
  n4["Project"]
  n5["Team"]
  n6["Repository"]
  n0 -->|"成員角色"| n1
  n2 -->|"企業歸屬範圍"| n3
  n1 -->|"VisibleTo 組織可見性"| n4
  n1 -->|"ResourceScope、OwnerRevision 組織狀態及 Owner 版本"| n0
  n1 -->|"上層組織狀態"| n5
  n2 -->|"企業開通與歸屬範圍"| n1
  n1 -->|"正式 Owner 與組織可見性"| n6
```

| 提供方       | 使用方       | 交換的資料或決策                                   |
| ------------ | ------------ | -------------------------------------------------- |
| Membership   | Organization | 成員角色                                           |
| Enterprise   | 組織治理     | 企業歸屬範圍                                       |
| Organization | Project      | VisibleTo 組織可見性                               |
| Organization | Membership   | ResourceScope、OwnerRevision 組織狀態及 Owner 版本 |
| Organization | Team         | 上層組織狀態                                       |
| Enterprise   | Organization | 企業開通與歸屬範圍                                 |
| Organization | Repository   | 正式 Owner 與組織可見性                            |

[領域實作](../../backend/internal/business/organization/) · [服務接線](../../backend/internal/bootstrap/membership.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/organization/context.yaml) · [實作與測試](../../backend/internal/business/organization/internal/adapter/firestore/)

### 操作與呼叫端清冊

`organization` 的 HTTP 操作涵蓋查詢與選取組織情境、建立及 Owner 移轉。LINE 私聊建立組織或企業的入口另列在 `lineDispatch`。

能力鍵為 `organization`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力           | 契約                                                       | 傳輸介面                                                                             | 業務規則或用例                                                                           |
| -------------- | ---------------------------------------------------------- | ------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------- |
| `organization` | [請求與回應](../../api/contract/organization/context.yaml) | [入口](../../backend/internal/business/organization/internal/adapter/http/routes.go) | [核心](../../backend/internal/business/organization/internal/application/dto/context.go) |

## 驗收案例與待決事項

驗收包含私聊建立流程、情境選取及 Owner 移轉時的資格核對。[建立對話測試](../../backend/internal/business/organization/internal/adapter/firestore/conversation_test.go)

### 規則驗收對照

| 情境         | 預期結果                                                                   | 證據或完成條件                                                                                                                            |
| ------------ | -------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------- |
| 私聊建立     | 經私聊流程建立組織，初始 Owner 和資格與組織一致。                          | [測試原始碼](../../backend/internal/business/organization/internal/adapter/firestore/conversation_test.go)中的 `TestCreationConversation` |
| 目前組織情境 | 有效偏好保持選取。偏好指向已撤權的組織時回退至可見組織，空清單維持無選取。 | [測試原始碼](../../backend/internal/business/organization/internal/application/context_test.go)中的 `TestContext`                         |
| 治理生命週期 | 建立與 Owner 移轉依現行契約回應，移轉後原 Owner 權限依新關係重新判定。     | [測試原始碼](../../backend/internal/business/organization/internal/adapter/http/routes_test.go)中的 `TestWorkspaceLifecycle`              |

## 第二階段目標：組織治理與公開資訊

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

組織為 [Issue 類型字典](issue.md#d31)提供 Owner 資格，並向 Label 提供維護[預設標籤樣板](label.md#d35)的管理資格。治理狀態是組織範圍的一個聚合。Owner 集合變更與成員退出使用相同的治理版本，Membership 在同交易提供有效資格及提交退出的埠。並發失敗保留原 Owner 集合、治理版本與邀請狀態。只有成功的治理變更遞增版本。Owner 清單可由關係建立索引，但執行操作要重查來源。舊 transferOrganization 在單一 Owner 時仍可原子換任。多 Owner 時舊客戶端須改用新操作，回 409 並重新讀取 People，禁止用一次移轉覆寫整個集合。

組織設定可進入問題類型及預設標籤頁面，分別呼叫 Issue 與 Label 的 Owner 範圍命令。組織簡介、目前組織偏好與成員公開選擇分別使用各自權威的寫入命令。

### D02

**組織擁有者**　Organization 的治理狀態記錄有效 Owner 集合及 revision，Membership 提供有效成員。提升、降級或退出最後一位須在同一交易檢查非空。舊 owner 只回填已核實的成員，缺失時關閉治理寫入並列為待修復。

**直接對齊／合理調整。** 多 Owner 解決單人離職的治理中斷。第二位是強烈建議；若強制成立時已有兩人，單人建立就無法完成。正常治理不能清空 Owner 集合。

`PUT／DELETE org/owners/{memberId}`。治理回應列 owners、revision、allowedActions。[GitHub 產品參照](https://docs.github.com/en/organizations/managing-peoples-access-to-your-organization-with-roles/maintaining-ownership-continuity-for-your-organization)

治理以 OrganizationID 為範圍，一位以上 Owner 是不變量，兩位以上是連續營運建議。建立首位 Owner 後可立即使用；Settings 對單一 Owner 顯示接班風險。Owner 可提升有效成員、降級其他 Owner，本人可於另有有效 Owner 時退出但不能以編輯角色自我升級或降級。退出、移除、停用及最後一位的降級共用同一版次檢查。Identity 強制停用為安全措施，立即禁止其登入；若唯一 Owner 因此失能，凍結治理寫入，經獨立身分與組織所有權核實的復原流程補入有效 Owner 並稽核，不繼續信任停用者。企業管理人員不自動讀取內容；本產品不提供其自行加入組織為 Owner 的捷徑，避免企業掛接直接取得現場業務資料。測試交叉降級、單人退出、停用期間的舊邀請與移轉重送。[GitHub 所有權延續](https://docs.github.com/en/organizations/managing-peoples-access-to-your-organization-with-roles/maintaining-ownership-continuity-for-your-organization)

復原是受稽核的例外命令，以 orgId、治理 revision、有效成員、經核驗的組織權屬證明及獨立批准者為輸入。核驗者不能是接任者，已恢復有效 Owner 或同時收到另一成功命令時拒絕。補入一人、遞增治理世代、失效舊邀請並寫治理事實須同交易完成。缺乏可驗證所有權依據時維持凍結；LINE 群管理員、歷史建立者或企業職稱均不能單獨用作證明。

### D03

**組織可見性**　Owner 可開放組織簡介給已登入者。各成員只可改自己的成員資格展示。兩者預設私人，公開簡介只含名稱與介紹。公開列名須雙方均開放。People 管理名單另驗組織資格。

**合理調整。** GitHub 的組織頁與成員自行公開 membership 分開。在 LINE 工作場域公布組織關係可能揭露雇用或承包關係，因此簡介須先同意，成員公開選擇永不由管理名單推導。

`PATCH org/profile`。`PUT me/memberships/{org}/visibility`。`GET org/profile`。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/how-tos/organization-membership/publicizing-or-hiding-organization-membership)

### D16

**組織建立**　從組織清單輸入名稱、確認後用既有建立用例。Owner 從本人 Session 派生。成功開啟新組織，與選為當前組織的偏好操作分開。

**等價轉譯。** 組織由已驗身帳號建立並成為首位 Owner。沿用現有建立命令與收據，無須為頁面或 LINE 另設所有權流程。

沿用 createOrganization。支援與 LINE 操作收據分域的 HTTP 冪等鍵。[GitHub 產品參照](https://docs.github.com/en/organizations/collaborating-with-groups-in-organizations/creating-a-new-organization-from-scratch)

### D19

**組織設定**　Owner 依版本分次管理介紹、公開範圍、預設庫角色與 Owner 名單。個人選取情境留在本人偏好。將權限變更的影響對象呈現在確認頁。

**直接對齊。** 組織設定屬組織，選擇目前組織屬個人偏好。兩位 Owner 編輯同一治理版本須提示重讀，不能以最後寫入覆蓋。

`PATCH org/profile` 或基礎權限子資源。People 入口呼叫成員命令。[GitHub 產品參照](https://docs.github.com/en/account-and-profile/concepts/organization-profile)
