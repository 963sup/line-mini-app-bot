# 團隊

## 目標、需求與範圍

- **Objective**。維護團隊治理及與外部聊天室的連結。
- **Requirements**。支援啟用、調整管理歸屬、群組查詢及團隊指派相關流程。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                            |
| -------- | ----------------------------------------------------------------------- |
| 業務目的 | 維護團隊治理及與外部聊天室的連結。                                      |
| 責任分界 | Team 擁有團隊狀態，Membership 持有成員資格，LINE Group 只是外部聊天室。 |

用例流程：連結團隊與聊天室。

```mermaid
flowchart TD
  input["團隊、操作者、群組觀察及綁定同意"] --> decision{"上層資格、指定設定人及群組條件符合？"}
  decision -->|是| accept["交易提交團隊綁定"]
  decision -->|否| reject["拒絕並保留既有綁定"]
```

Team 擁有團隊識別、管理歸屬與聊天室連結。外部 LINE Group 提供聊天情境。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語 | 在本頁的意思                 |
| -------- | ---------------------------- |
| 團隊     | 站內治理資源                 |
| 群組     | 外部 LINE 聊天室             |
| 綁定     | 團隊與聊天室的明確關聯       |
| 群組觀察 | 從 LINE 事件取得的聊天室事實 |
| 管理範圍 | 有權治理團隊的上層資源       |

- **Actor**。具上層管理權的操作者、有效 Maintainer、組織讀者及 LINE 觀察者。
- **Resource**。團隊、管理範圍、初始 Maintainer、群組觀測及綁定。

## 操作、流程與授權

- **Behavior**。啟用或設定團隊，查群組資料，依資格建立或解除關聯。
- **Workflow**。收到群組事件後保存觀察，後續由合格人員提交治理或綁定操作。
- **Authorization**。核對上層管理與成員資格，聊天室連結依對應授權核准。

### 操作與責任邊界

啟用團隊須核對上層管理權及初始 Maintainer 資格。企業指派為組織列表提供候選團隊，讀取仍須核對組織資格。

[領域規則](#領域規則) · [團隊資格世代](authorization.md#團隊資格世代) · [資格與聊天室文件](data_model.md#資格與聊天室文件)

## 業務規則、狀態與例外

- **Business Rules**。企業指派只提供組織候選，上層資格仍須當場核對。
- **State**。團隊業務狀態、聊天室連線狀態和權限變更各自判定。
- **Lifecycle**。先有群組觀察或治理準備，再依合格操作啟用與調整關聯。
- **Exception**。撤權或聊天室離線會影響操作與可見性，團隊業務狀態依自身規則維持。

### 領域規則

Enterprise Team 指派只是組織的候選來源；在組織列表中仍須先具備該組織可見資格。LINE 群組資料與原有群組操作繼續適用自身的資格規則。

Team 啟用須具備上層資源的管理權，初始 Maintainer 須具備有效上層資格。維護成員資格與變更團隊管理歸屬是兩項不同能力。

[Team 實作](../../backend/internal/business/team/)

### 團隊狀態與聊天室連線

Team 的業務狀態由 Team 擁有。聊天室離線是外部連線狀態，上層撤權使資格判定失效，畫面載入則只存在於客戶端；三者都不等於 Team 終止。查詢可以在同一狀態回傳不同可見結果。

各資源的轉換依[狀態轉換契約](../standards/architecture.md#狀態轉換契約)描述，驗收依[狀態轉換案例](../standards/testing.md#狀態轉換案例)。

## 資料、事件與一致性

- **Data**。團隊、外部群組觀測與成員資格依各資料權威保存。
- **Event**。群組觀察是外部事件。啟用、指派與綁定是具資格的業務操作。
- **Consistency**。交易重新核對上層與成員資格，指派和綁定依各自資料鍵寫入。

## 介面、依賴與時序

- **Interface**。team、group 的 HTTP 操作及 LINE 觀察見清冊。
- **Sequence**。觀察聊天室 → 保存觀測 → 驗證操作者及上層權限 → 提交啟用或連結。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["LINE"]
  n1["Team"]
  n2["Membership"]
  n3["Authorization"]
  n4["Enterprise"]
  n5["Organization"]
  n0 -->|"群組觀測"| n1
  n2 -->|"成員資格"| n1
  n3 -->|"聊天室連結的授權決策"| n1
  n1 -->|"MembershipParent 團隊啟用狀態與上層治理範圍"| n2
  n4 -->|"上層企業狀態"| n1
  n5 -->|"上層組織狀態"| n1
```

| 提供方        | 使用方     | 交換的資料或決策                            |
| ------------- | ---------- | ------------------------------------------- |
| LINE          | Team       | 群組觀測                                    |
| Membership    | Team       | 成員資格                                    |
| Authorization | Team       | 聊天室連結的授權決策                        |
| Team          | Membership | MembershipParent 團隊啟用狀態與上層治理範圍 |
| Enterprise    | Team       | 上層企業狀態                                |
| Organization  | Team       | 上層組織狀態                                |

[領域實作](../../backend/internal/business/team/) · [消費端介面](../../backend/internal/business/team/internal/application/port/)

### 契約與驗證入口

[HTTP 契約](../../api/contract/team/teams.yaml) · [實作與測試](../../backend/internal/business/team/internal/adapter/firestore/)

### 操作與呼叫端清冊

`team` 對應團隊治理，`group` 包含群組目錄及聊天室綁定申請。綁定申請的授權規則見[聊天室連結授權](authorization.md#聊天室連結授權)。群組觀察見 `lineDispatch` 的 `team`。

能力鍵為 `team`、`group`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力    | 契約                                               | 傳輸介面                                                                           | 業務規則或用例                                                                           |
| ------- | -------------------------------------------------- | ---------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `group` | [請求與回應](../../api/contract/group/groups.yaml) | [入口](../../backend/internal/business/team/internal/adapter/http/group/routes.go) | [核心](../../backend/internal/business/team/internal/adapter/firestore/group_catalog.go) |
| `team`  | [請求與回應](../../api/contract/team/teams.yaml)   | [入口](../../backend/internal/business/team/internal/adapter/http/routes.go)       | [核心](../../backend/internal/business/team/internal/adapter/firestore/store.go)         |

## 驗收案例與待決事項

核對觀察與啟用的權限差異、指派與撤權後的可見性。[團隊啟用測試](../../backend/internal/business/team/internal/adapter/firestore/activation_test.go)

### 規則驗收對照

| 情境           | 預期結果                                               | 證據或完成條件                                                                                                                                           |
| -------------- | ------------------------------------------------------ | -------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 觀察與啟用     | 觀察不等同啟用。啟用須有 LINE 與上層資格。             | [測試原始碼](../../backend/internal/business/team/internal/adapter/firestore/activation_test.go)中的 `TestObservedTeamCanOpenWithLINEAndParentAuthority` |
| 群組與成員資格 | 外部群組可觀察，但目錄只回傳符合正式團隊資格的項目。   | [測試原始碼](../../backend/internal/business/team/internal/adapter/firestore/group_catalog_test.go)中的 `TestGroupCatalogUsesFormalTeamQualification`    |
| 有效生命週期   | 非啟用狀態的寫入拒絕，結束或撤權後依現行團隊資格判定。 | [測試原始碼](../../backend/internal/business/team/internal/adapter/firestore/assignment_lifecycle_test.go)中的 `TestTeamWritesRequireActiveLifecycle`    |

## 第二階段目標：團隊階層與治理

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

Team 擁有父子隊關係，庫與 Team 的授權由 [Repository](repository.md#d07) 保存。每個組織保存一個拓撲版本。搬移時同交易讀寫拓撲版本、Team 及父鏈，避免兩個相反搬移各自通過檢查。不將 GitHub 子問題的八層限制套用到團隊。父鏈檢查必須完整；若超出已量測的交易讀取預算，原子拒絕並保留原結構，不截斷權限鏈。世代改變時 Repository 查詢 Team 有效祖先、Membership 查有效成員，只傳資格與修訂。不展開複製每個人的庫角色。企業管理且僅被指派到組織的 Team 仍可沿現行用途使用，需有正式同組織歸屬才可設定父隊與庫授權。

### D06

**團隊階層**　Organization Owner 在 Team 設定指定同組織的單一 parentTeamId。Team 驗活動世代及祖先鏈，禁止自連、跨組織、成環。子隊成員可用祖先隊的庫授權。團隊管理權及聊天室資格不繼承。

**直接對齊。** 子團隊繼承父隊庫權，父隊不能反向繼承。採單親與無環，避免菱形多重繼承使撤權原因難以解釋。企業跨組織指派保留原有管理用途。

`PUT／DELETE team/parent`。`GET team/ancestors`。[GitHub 產品參照](https://docs.github.com/en/organizations/organizing-members-into-teams/about-teams)

### D18

**團隊建立**　可管理組織者自 Teams 建立穩定 TeamID、名稱及首位有效 Maintainer。聊天室連結在建立後單獨辦理。既有已啟用團隊沿用 ID，不用 LINE ID 當新團隊命名依據。

**等價轉譯。** 團隊是在組織內建立的治理資源。LINE 聊天室是外部連接，失敗須可獨立重試，避免「有群就有隊」及重複增加成員資格。

`POST org/teams` 附 initialMaintainer 與冪等鍵。沿用原綁定命令。[GitHub 產品參照](https://docs.github.com/en/organizations/organizing-members-into-teams/creating-a-team)

### D21

**團隊設定**　拆為一般資料、成員、父隊、庫存取與聊天室。維護者可管本隊一般成員，並從此頁透過 Repository 撤除本隊直接 grant。父隊由組織 Owner 改；設定、更換或提高庫角色須有庫 Admin，繼承來源導向祖先隊。

**等價轉譯。** 用直接／繼承描述成員與存取。團隊設定可檢視關聯並轉到權責來源；聊天室設定額外要求該群證明。

PATCH team 的名稱、介紹。組合 members、parent、repositories、line-binding 讀取。[GitHub 產品參照](https://docs.github.com/en/organizations/organizing-members-into-teams/about-teams)
