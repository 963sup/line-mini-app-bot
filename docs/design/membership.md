# 成員資格

## 目標、需求與範圍

- **Objective**。為各資源提供現行成員資格及邀請管理。
- **Requirements**。支援名單、退出、移除、團隊成員設定與組織邀請。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                     |
| -------- | ------------------------------------------------ |
| 業務目的 | 為各資源提供現行成員資格及邀請管理。             |
| 責任分界 | 資源領域擁有資源政策，Identity 提供可信站內 ID。 |

用例流程：接受資源邀請。

```mermaid
flowchart TD
  input["本人、邀請及目標資源"] --> decision{"邀請與身分符合且資源仍有效？"}
  decision -->|是| accept["在交易中更新邀請與資格"]
  decision -->|否| reject["拒絕失效或不符的邀請"]
```

Membership 保存資源範圍內的成員資格與邀請。各領域依當前資格執行自己的授權政策。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                   |
| -------- | ------------------------------ |
| 資格     | 使用者在指定資源內的關係與角色 |
| 邀請     | 接受後可建立資格的業務資源     |
| 世代     | 區分不同時期成員關係的識別     |
| 角色     | 資格在指定範圍允許的治理層級   |

- **Actor**。有效成員、Owner、具管理資格者與邀請受領人。
- **Resource**。具型別資源範圍內的關係、角色、邀請和變更收據。

## 操作、流程與授權

- **Behavior**。查詢、異動成員資格，按規則建立或接受邀請。
- **Workflow**。從組織或團隊入口管理名單。組織「邀請」分頁與 LINE 私聊均可發邀，受邀者從首頁「回覆邀請」或私聊處理。
- **Authorization**。名單與資格異動依資源權限，現任組織 Owner 須先移轉才能退出。

### 操作與責任邊界

組織成員可以退出，Owner 可依治理規則移除他人。最後一位有效 Owner 不可退出。資格異動與邀請重送依治理規則核對有效資格及版本。

[領域規則](#領域規則) · [邀請與重送](authorization.md#組織邀請的接受與重送) · [資格文件](data_model.md#資格與聊天室文件)

## 業務規則、狀態與例外

- **Business Rules**。較早簽發且尚未兌換的邀請不能繞過較新的退出。
- **State**。成員可有效或已撤除，資格版本及世代反映變更。
- **Lifecycle**。邀請經建立後可依規則接受或撤銷，成員關係可加入、退出或移除。
- **Exception**。欠缺資格、已失效的邀請及內容不符的重送依契約處理。

### 領域規則

組織頁預設開啟成員分頁，另有團隊與管理分頁。現行管理名單只對當前成員開放，使用組織範圍內的成員代碼供辨識。使用者可分享自己的代碼供 Owner 核對；原始 LINE 使用者 ID 不回傳。一般成員可退出，Owner 可移除他人，最後一位有效 Owner 須先提升另一位有效成員才能退出。多 Owner 的退出與最後一人保護依 [Organization 治理](organization.md#d02)。

現行 HTTP 契約為 `GET /api/v1/organizations/{organizationId}/members`、`DELETE /api/v1/organizations/{organizationId}/membership`（本人退出）及 `DELETE /api/v1/organizations/{organizationId}/members/{memberId}`（Owner 移除）。兩個異動都要求 `Idempotency-Key`。交易中重新讀取組織、Owner 狀態與成員資格，原子更新 `memberships` 中的關係、記錄最近退出時間並保存稽核與重送收據。最近退出時間阻擋之前簽發、尚未兌換的邀請重新開權。退出後重載組織選單，移除後重載名單。

[Membership 實作](../../backend/internal/business/membership/)

## 資料、事件與一致性

- **Data**。成員關係、退出時間、邀請、稽核與收據依業務鍵保存。
- **Event**。退出和移除保存稽核與重送收據，公開結果依操作契約回傳。
- **Consistency**。交易重查資源、Owner 與資格並原子保存成員變更。

## 介面、依賴與時序

- **Interface**。HTTP 成員操作及 LINE 邀請見清冊。
- **Sequence**。解析操作者和資源 → 核對資格、邀請或重送鍵 → 提交 → 重載對應清單。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["Membership"]
  n2["Organization"]
  n3["Team"]
  n4["Enterprise"]
  n0 -->|"參與者的站內 ID"| n1
  n1 -->|"治理操作所需角色"| n2
  n1 -->|"治理操作所需角色"| n3
  n4 -->|"ResourceScope 企業存在與停用狀態"| n1
  n2 -->|"ResourceScope、OwnerRevision 組織狀態及 Owner 版本"| n1
  n3 -->|"MembershipParent 團隊啟用狀態與上層治理範圍"| n1
  n1 -->|"企業範圍內的角色"| n4
```

| 提供方       | 使用方       | 交換的資料或決策                                   |
| ------------ | ------------ | -------------------------------------------------- |
| Identity     | Membership   | 參與者的站內 ID                                    |
| Membership   | Organization | 治理操作所需角色                                   |
| Membership   | Team         | 治理操作所需角色                                   |
| Enterprise   | Membership   | ResourceScope 企業存在與停用狀態                   |
| Organization | Membership   | ResourceScope、OwnerRevision 組織狀態及 Owner 版本 |
| Team         | Membership   | MembershipParent 團隊啟用狀態與上層治理範圍        |
| Membership   | Enterprise   | 企業範圍內的角色                                   |

[領域實作](../../backend/internal/business/membership/) · [服務接線](../../backend/internal/bootstrap/membership.go)

### 契約與驗證入口

[HTTP 契約](../../api/contract/organization/membership.yaml) · [實作與測試](../../backend/internal/business/membership/internal/adapter/firestore/)

### 操作與呼叫端清冊

`membership` 的公開操作涵蓋組織成員名單、退出、移除，以及團隊成員查閱與設定。組織邀請由 Membership HTTP 路由或 `lineDispatch` 的早期指令進入。

能力鍵為 `membership`。[契約清冊](../../api/contract/capabilities.json)

## 驗收案例與待決事項

核對接受、重送及撤銷，再查退出及移除前後的資格。[邀請交易測試](../../backend/internal/business/membership/internal/adapter/firestore/invitations_test.go)

### 規則驗收對照

| 情境                   | 預期結果                                                         | 證據或完成條件                                                                                                                                                                                          |
| ---------------------- | ---------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 名單和操作能力         | 名單回應中的可操作能力依當前成員、Owner 及目標關係決定。         | [測試原始碼](../../backend/internal/business/membership/internal/application/members_test.go)中的 `TestRosterActions`                                                                                   |
| 邀請重送與退出後再加入 | 相同邀請重送不重複建立資格或稽核。退出後只接受仍符合條件的邀請。 | [測試原始碼](../../backend/internal/business/membership/internal/adapter/firestore/invitations_test.go)中的 `TestAcceptRedeliveryPreservesMembershipAndAudit`、`TestFormalInvitationDepartureAndRejoin` |
| 團隊成員名單與設定     | 有資格者可查閱及設定。撤權後相同請求拒絕，成員狀態保持原值。     | [TestTeamMemberHTTPRechecksRevokedParentQualification](../../backend/internal/bootstrap/team_members_test.go) 從公開路由核對名單、設定、撤權後 404 與成員狀態讀回。                                     |

## 邀請入口

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。

新邀請有 targetUserId、issuerId、scope、role、issuedAt、expiresAt 與狀態。HTTP 接受者取自 Session，LINE 接受者取自已驗簽事件。新的人員邀請須綁定可解析帳號，採 GitHub 的七日接受期限；重送不延長，到期後重發建立新識別。持有邀請識別本身不構成入會資格。取消不影響已建立資格。

### D11

**成員邀請**　同一 Membership 用例供頁面及 LINE 使用。Owner 可列出及取消待處理邀請。指定帳號可接受或拒絕。接受、拒絕及取消皆為互斥終態。延續邀請秘密摘要、發邀者資格和治理版本失效規則。組織邀請的接受交易一併寫狀態、成員及收據；庫協作邀請則只寫庫 grant、邀請終態及收據，不能順帶建立組織 membership。

**等價轉譯。** GitHub 邀請指定帳號或信箱，接受才生效。LINE 由平台帳號取代電子郵件定位；新申請即使外流秘密也不能改變接收人。接受時重查當前資格、邀請世代與截止時間。

`GET／POST org/invitations`、`POST invitation/accept`、`POST invitation/decline`、`DELETE org/invitations/{id}`。明碼僅於發邀結果顯示。[GitHub 產品參照](https://docs.github.com/en/organizations/managing-membership-in-your-organization/inviting-users-to-join-your-organization)
