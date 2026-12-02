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

Organization 擁有組織基本資料與治理用例。每個組織有一位現任 Owner。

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

每個組織有一位現任 Owner。建立組織時，後端以登入者建立正式成員資格與初始所有權，組織文件的 `createdBy` 保存建立者。只有現任 Owner 可將所有權移轉給有效成員；交易同步更新 Owner 與版本，原 Owner 保留一般成員資格。權威欄位與資格判定見[成員治理](authorization.md#權威與狀態)。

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
