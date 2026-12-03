# 授權設計

## 目標、需求與範圍

- **Objective**。以可信事實判定操作者能否執行指定操作。
- **Requirements**。跨 HTTP、LINE 與資源用例一致表達授權、拒絕及撤權。

### Bounded Context — 單一界限上下文

| 責任面向 | 本領域的界定                                                       |
| -------- | ------------------------------------------------------------------ |
| 業務目的 | 以可信事實判定操作者能否執行指定操作。                             |
| 責任分界 | Identity 解析身分，Membership 提供資格，各資源保有自己的業務政策。 |

用例流程：消耗聊天室綁定同意。

```mermaid
flowchart TD
  input["操作者、聊天室、指定資源與操作"] --> decision{"同意範圍及目前資源資格均相符？"}
  decision -->|是| accept["在資源交易中使用同意並完成綁定"]
  decision -->|否| reject["拒絕綁定"]
```

授權回答「哪個可信 actor 可以對哪個 resource 執行哪個 action」。身分驗證只建立 actor，不代表擁有資源權限。

### 搜尋與總覽授權（提案）

Repository 提供 audience、resourceKind、action 及允許投影。匿名可取得 public 協作內容；寫入要求有效 Actor 與該動作的權限。internal 的讀者須以現行企業旗下組織資格判定。私人庫用有效角色判定。出勤、群聊與工程資料維持各領域政策。Search、Explore、Topic、URL 解析與目的頁皆重查同一來源，即使游標、快取或事件是在較寬權限下產生。個人檔案只能由本人改設定，庫的可見性與企業政策獨立檢查。[D04 可見性](repository.md#d04) · [組織與團隊名錄](model/resource_model.md)

### 目標模組契約

目前庫權與成員資格由既有用例及 Firestore 交易核對。下列 Decide 是抽取目標。接入平台 UserID 時，以平台 UserID 建立與查驗 Membership 的權威關係；撤權後持有效 Session 的使用者也應被拒絕。[資格讀取](../../backend/internal/business/membership/internal/adapter/firestore/qualification.go) · [身分切換條件](identity.md#實作進度與切換條件)

Subject 是 Identity 解析的 Actor。Resource 由權威模組提供 ID、種類及真實歸屬；Scope 由渠道、資源類型及 ID 限定。Permission 是特定資源上的具名 Action，Role 是該 Scope 的 Permission 集合。Grant 表達 Subject 在 Scope 透過有效角色或明示委派取得權限。由 Membership 派生的 Grant 隨其關係讀取，不複製角色表。Ownership 由資源提供，建立者與擁有者各有獨立語意。

Authorization 對外提供 Decide(subject, resource, action)，回傳 allow 或 deny 及內部原因。缺資料、未知 action、撤銷及越界一律拒絕。只依上列矩陣的明示邊繼承；Organization 角色不自動擴及企業，Project 可見性不授權來源內容。多條有效路徑分別求值，撤銷只使該路徑失效。資格有效到撤銷的狀態及事件由原權威保存；決策為唯讀，拒絕稽核不構成 Grant。業務模組在 allow 後檢查自己的狀態與版本。交易重試須重算資格。

驗收以相同 Subject 對兩個 Scope、角色降級、移除後重加、Creator 退出及並行撤權覆蓋 API 和 LINE 入口。相同輸入及權威快照應得到一致決策。

## 主體、資源與所有權

### Ubiquitous Language — 通用語言

| 領域用語   | 在本頁的意思                   |
| ---------- | ------------------------------ |
| 資格       | 參與資源的關係與角色           |
| 政策       | 特定操作的允許條件             |
| 決策       | 將政策套用於本次操作的結果     |
| 指定設定人 | 獲指定執行連結的操作者         |
| 同意範圍   | 核准所涵蓋的聊天室、資源及操作 |

- **Actor**。已驗證使用者、受指定的聊天室設定人及各資源現行管理者。
- **Resource**。具型別資源、Owner 範圍、成員資格、聊天室指定與連結申請。

### 決策輸入

| 輸入      | 說明                                                      |
| --------- | --------------------------------------------------------- |
| Actor     | 經 LINE、Session 或服務身分驗證的操作者                   |
| Resource  | 具體資源及其 organization、team、group、repository 等歸屬 |
| Action    | 具名讀取、建立、修改、審核、停用或其他操作                |
| Context   | 當前狀態、版本、時間、channel 與環境                      |
| Authority | 成員關係、擁有權、審核資格或服務帳戶允許範圍              |
| Policy    | 業務規則；與「有沒有權」分開判斷                          |

Repository 在交易中讀取啟用狀態、typed owner、當前組織 Owner 與此庫的協作授權。個人擁有者與組織現任 Owner 為 Admin。個人庫協作者為 Write，組織庫協作者依當前明確授予的角色判定。查無關係或操作一律拒絕。[角色決策](../../backend/internal/business/authorization/roles.go) · [交易讀取](../../backend/internal/business/repository/internal/adapter/firestore/collaboration.go)

Project 使用 `OwnerScope.Participates` 判斷個人所有者與有效組織成員。Project 保留其 Owner ID 契約、建立者編輯規則及資源遮蔽錯誤。寫入時由 Store 以本次 Firestore 交易提供組織資格。[共用資格決策](../../backend/internal/business/authorization/ownership.go) · [Project 交易](../../backend/internal/business/project/internal/adapter/firestore/store.go)

## 操作、流程與授權

- **Behavior**。依操作及當前事實作決策，聊天室申請須在核准範圍內使用。
- **Workflow**。解析主體、載入資源與關係、判定操作資格，再交由用例執行。
- **Authorization**。角色或外部群組 ID 只能作為查證線索，許可須由伺服器計算。

### 決策流程

```mermaid
flowchart LR
  A["驗證 Actor"] --> R["載入 Resource 與歸屬"]
  R --> Z{"Authority 涵蓋 Action？"}
  Z -->|否| Deny["拒絕"]
  Z -->|是| P{"Policy 與狀態允許？"}
  P -->|否| Deny
  P -->|是| Apply["執行並保存結果"]
```

後端是決策點。前端可依已知能力改善 UI，但不得以隱藏按鈕、route guard、LINE profile 或客戶端角色作為安全控制。

### 聊天室連結授權

營運 CLI `group-binding-admin` 是 Authorization 的操作入口。它以 `inspect`、`nominate`、`revoke` 管理 LINE 群組資源綁定資格，實際資源連結由 Team 或 Repository 用例提交。 [操作指令](../operations/configuration.md#聊天室設定人)

Authorization 保存一次性提名、異動稽核及綁定申請。營運 CLI 以預期版本、工單及請求 ID 指派或撤回設定人。HTTP 用例先查當事人的 LINE 群員身分；這項外部查驗無法與 Firestore 同步提交。Team 及 Repository 透過 Bootstrap 注入的交易操作，在寫入時重查提名。委派只適用於同一目標、同一指定版本、未變更的資源及建立後 24 小時內的申請。連結與消耗指定原子提交。[授權用例](../../backend/internal/business/authorization/internal/application/room.go) · [交易實作](../../backend/internal/business/authorization/internal/adapter/firestore/approval.go)

建立並連結 Team 時，交易核對父資源管理資格、一次性聊天室設定人指定、連線及占用狀態。連結既有 Team 或 Repository 時，資源管理者提交；聊天室側由指定設定人同意，提交前查驗設定人仍是群員。分人核准時，交易核對申請期限、指定版本、目標資源及最近更新時間，再提交連結、消耗指定並保存收據。現任資源管理者可在 Bot 離群後解除。[申請與收據](data_model.md) · [分人操作流程](model/line_interaction_model.md#分人核准與解除)

### 資源治理

#### 關係與決策邊界

| 關係        | 資料與操作語意                                                                                                                                         |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Ownership   | Organization 的正式 Owner 集合、Enterprise 的有效 Owner 角色、Repository 的 typed owner、Project 的 Owner 範圍各自決定歸屬。企業連結組織不繼承內容權。 |
| Membership  | 有效關係回答能否參與指定範圍。Team 另核上層資格世代；候選清單與偏好只供查詢。                                                                          |
| Management  | Team 的管理上層決定誰可啟用及管理；組織 Owner 移轉與企業角色異動各有治理規則。                                                                         |
| Creator     | 保存建立事實。Project 與 Object 的編輯另核對領域規則。Milestone 建立者只記錄建立事實，編輯取決於當前庫角色。                                           |
| Maintainer  | Team 有正式維護角色。該資格只在目前有效上層內成立，不能沿 Team 指派推導庫管理資格。                                                                    |
| Assignment  | Enterprise Team 指派給組織，提供組織內的團隊視圖；解除指派只改該組合。                                                                                 |
| Binding     | LINE groupId 識別聊天室入口。明確建庫時指定所有者；群組事件只更新觀測，連結或解除須經資源管理資格驗證。                                                |
| Containment | Repository 收納 Object、Issue、Discussion；Project 收納 Item；新 Journal 由主庫約束發表。子資源仍有各自的修改政策。                                    |
| Reference   | Project Item 引用來源、Journal 保存當下名稱、Issue／Discussion 引用分類。只有來源授權允許時才顯示受限資料。                                            |

#### 現行操作授權

- **Repository（現行）。** Read 可讀與建立 Issue；Triage 可處理指派與分類；Moderate 可建立與更新 Label、Milestone；Write 可寫入工程內容與 Wiki；Maintain 可修改地址；Admin 可依既有核准規則綁定聊天室。協作授予、查詢、變更與撤回由現任正式 Owner 執行。建立討論與新增留言遵循 GitHub 角色表的個別權限。[角色政策](../../backend/internal/business/authorization/roles.go) · [協作治理](repository.md#協作治理)
- **聊天室綁定。** 依[聊天室連結授權](#聊天室連結授權)辦理。
- **Project 引用。** 新增引用時，提交交易重查 Project 編輯資格，並以同一 Actor 核對來源 Repository 的當前存取權。已發表的 Journal 保留快照，顯示引用時仍依資格遮蔽。[引用交易](../../backend/internal/business/project/internal/adapter/firestore/references.go) · [日誌遮蔽測試](../../backend/internal/business/journal/internal/adapter/firestore/store_test.go)

**建立者退出後的維護權。** 現行 Project 仍核對建立者。第二階段由現任組織 Owner 管理組織專案，保留 CreatorID，詳見[專案權限](project.md#d09)。Object 仍依 Object 資源的建立者／既有庫內動作授權。Project Owner 接手只適用專案；本契約不增加 Object 治理委派。

### 操作矩陣

下表的「無事件」指沒有對外發布的業務事件。收據、稽核與 HTTP 或 LINE 結果分列。讀取入口不改寫業務狀態。

| Actor／Resource                      | Action                                                                     | Authority／Authorization                            | Policy                                                             | Current → Next                                    | Event／Result                                      |
| ------------------------------------ | -------------------------------------------------------------------------- | --------------------------------------------------- | ------------------------------------------------------------------ | ------------------------------------------------- | -------------------------------------------------- |
| 訪客／Mini App                       | getMiniAppConfig                                                           | 公開設定                                            | 限公開欄位                                                         | 唯讀                                              | 無事件；設定                                       |
| 本人／Identity                       | getCurrentUser                                                             | 已驗憑證                                            | 限本人                                                             | 唯讀                                              | 無事件；使用者                                     |
| LINE 本人／Session                   | createSession、refreshSession、deleteSession                               | 驗 token 或現行 Session；依入口驗證 CSRF            | 效期與撤銷檢查                                                     | 建立、更新或撤銷                                  | 無事件；Cookie                                     |
| 已登入者或已驗簽私聊者／Organization | createOrganization、LINE 建立組織                                          | 本人建立；首位 Owner 取自 Actor                     | 名稱有效；LINE 使用對話收據                                        | 不存在 → 組織資源、Owner 狀態、初始 member 同交易 | 無事件；組織或對話回覆                             |
| 本人／組織偏好                       | getOrganizationContext、selectOrganization                                 | 以成員關係列出候選，逐筆重驗資源及關係              | 選取限可見組織                                                     | 讀快照或更新本人偏好                              | 無事件；排序後的導覽                               |
| Owner／組織邀請                      | MINI App 或 LINE 建立、取消邀請                                            | 確認目前 Owner 及其有效成員資格                     | 指定帳戶、七日效期、同鍵重送                                       | 建立或取消待處理邀請                              | 無整合事件；私聊回覆                               |
| 成員／名單                           | listOrganizationMembers                                                    | 列出有效成員，Owner 須有效                          | 回傳組織範圍的 memberId                                            | 唯讀                                              | 無事件；People 與能力                              |
| 成員或 Owner／組織關係               | leaveOrganization、removeOrganizationMember                                | 本人退出；只准 Owner 移除他人                       | Owner 須先移轉；收據檢查目標                                       | 有效 → 退出；保留世代                             | departure 收據與稽核；204                          |
| 有效 Owner／Organization             | getOrganizationOwners、promoteOrganizationOwner、demoteOrganizationOwner   | 同一交易核對有效 Owner、目標資格與預期版次          | 不得移除最後一位有效 Owner，保留成員資格                           |
| 獲授權本人／Enterprise               | createEnterprise、LINE 建立企業                                            | 伺服器 entitlement；已開通的 API 重送核對當前 Owner | 單次開通、有效名稱                                                 | 未開通 → 企業與 Owner，連結 entitlement           | 無事件；企業或 LINE 回覆                           |
| 成員或關聯組織讀者／Enterprise       | getEnterprise                                                              | 讀目前角色與可見組織                                | Member 限可見投影；Manager 可管理 Team                             | 唯讀                                              | 無事件；企業詳情及能力                             |
| 企業 Owner／Enterprise               | getEnterpriseMembershipState                                               | 有效 Owner                                          | 取得本次操作預期版本                                               | 唯讀                                              | 無事件；治理版本                                   |
| 企業 Owner／直接關係                 | setEnterpriseMemberRole                                                    | 有效 Owner；Manager、Member 無權修改                | member、manager、owner 或 removed；版本相符；保留最後一位 Owner    | 關係、治理版本與收據同交易；同鍵同內容重送        | membershipAudits；204，版本衝突或最後 Owner 回 409 |
| 企業與組織共同 Owner／組織           | getEnterpriseOrganizationAffiliation、setEnterpriseOrganizationAffiliation | 同交易核對兩個資源各自的 Owner                      | 核對關聯 revision 及單一企業歸屬                                   | 加入或解除企業關聯                                | 同交易保存企業關聯變更                             |
| 上層管理者／Team                     | setTeamManagement                                                          | 驗上層管理權及初始維護者的上層資格，必要時查 LINE   | 已啟用時只接受一致重送                                             | 建立 Team、管理歸屬與初始 Maintainer              | team_opened 收據；204                              |
| 上層管理者或有效 Team 成員／名單     | listTeamMembers                                                            | 核對上層與 Team 當代資格                            | 一般成員只見有效名單、角色與團隊限定識別；管理者另見操作身分及版本 | 唯讀                                              | 名單與管理能力                                     |
| 上層管理者或 Maintainer／Team 關係   | setTeamMember                                                              | 核對操作者、目前及目標角色；授予另驗目標上層資格    | 交易核對預期版本；Maintainer 只能管理一般成員                      | 授予、變更角色或撤銷                              | team_member_change 收據；成功或衝突                |
| 組織讀者／Teams                      | listOrganizationTeams                                                      | 組織當前資格；Team 再驗衍生資格                     | 企業指派須仍符合同一管理範圍                                       | 唯讀                                              | 無事件；可見清單                                   |
| 企業 Owner 或 Manager／Team 指派     | assignEnterpriseTeam、removeEnterpriseTeam                                 | 交易讀企業角色與組織、Team 現況                     | 同企業、資源有效；只處理該組合                                     | 指派建立或解除                                    | 無事件；204                                        |
| Team 讀者／Group                     | listGroups、getGroup                                                       | 驗證 Team 關係與上層當代資格                        | 候選逐筆核對；不同上層不可沿用舊世代                               | 唯讀                                              | 無事件；清單或詳情                                 |
| Repo、Project 操作者／組織擁有的資源 | Repository 及 Project 讀寫操作                                             | Repository 讀取當前庫角色；Project 查目前組織資格   | 引用資源獨立核對來源庫讀權                                         | 依命令與版本提交                                  | 各領域歷史及回應                                   |

成員名單可從團隊頁開啟；上層管理者也可在管理區輸入團隊 ID。

## 業務規則、狀態與例外

- **Business Rules**。資源、人員及聊天室核准範圍必須相符。
- **State**。資格、指定與核准各有狀態及可用條件。
- **Lifecycle**。核准從申請、確認、使用到失效分別處理，撤權依現有版本與世代生效。
- **Exception**。缺乏可信事實時拒絕或回應不可用，依介面契約呈現。

### 拒絕與記錄

未登入、無權限、狀態不允許與版本衝突是不同結果，應映射為穩定錯誤 code。稽核依風險記錄 actor reference、resource、action、時間與結果，不記錄 token 或完整敏感 payload。

### 團隊資格世代

- 須有有效的 Team `member` 或 `maintainer` 關係。成員關係記錄的上層類型、資源 ID 與世代須符合管理歸屬指定的有效 Organization 或 Enterprise 資格。查詢沿用呼叫端的 Firestore 交易。上層撤權使衍生 Team 資格失效，重新加入後也須重新授予。[資格讀取實作](../../backend/internal/business/membership/internal/adapter/firestore/qualification.go) · [世代判定](../../backend/internal/business/membership/internal/domain/qualification.go)

### 組織邀請的接受與重送

1. A 建立組織後，向官方帳號傳送 `邀請加入 <組織 ID> <受邀帳戶名稱>`。Bot 建立邀請後回傳可直接轉傳的指令。
2. A 私下把 `接受邀請 <邀請碼>` 傳給 B。B 開啟自己的官方帳號私聊，送出該指令即可加入。限指定帳戶在七日內接受或拒絕。A 也可傳送 `撤銷邀請 <邀請碼>`。
3. LINE Adapter 使用已驗簽私聊事件的 Actor 與事件 ID。Membership Application 核對目前 Owner、效期和接受資格。Firestore Adapter 在同一交易消耗邀請、寫入稽核並更新成員資格。Organization Owner 移轉在原交易中遞增 Owner 版本。

邀請碼依渠道、Actor 與事件 ID 經服務端密鑰產生；同一發邀事件可重建同一邀請碼，儲存只保留摘要。接受結果以同一已驗簽事件重送為準。Bot 在交易提交後才回覆。接受流程更新同渠道的 `memberships` 文件。Organization Owner 從 `resourceMembershipStates` 讀取，並須持有有效的組織資格。

[邀請處理](../../backend/internal/business/membership/internal/adapter/line/invitations.go)

### 標籤分類與改名

分類操作只更新同庫的標籤引用，以及 Issue 可選的里程碑。Go 重新核驗操作者資格、資源歸屬與版本。只有分類權的操作者若同時修改正文或問題狀態，整筆拒絕。Discussion 沿用同一套標籤規則。

授權改名時保留 Label ID；新名稱仍需在同庫唯一，名稱綁定與標籤在同一交易更新。以原建立鍵重送原請求，應取回同一 ID 與目前名稱。改名不需要逐筆更新 Issue 或 Discussion。交易核對當前操作者在同庫的 Moderate 或以上權限。改名須提交讀到的原名稱，名稱過期回 409。

[標籤契約](../../api/contract/repository/labels.yaml) · [改名及重送案例](../../backend/internal/business/label/internal/adapter/firestore/labels_test.go)

### 企業自助開通資格

開通資格由服務端配置於同一渠道下的 `enterpriseEntitlements/{SHA-256(userId)}`（文件鍵使用專案 firestorekey.Digest）。設定 `enabled: true` 提供一次企業開通資格。建立成功後由後端保存 enterpriseId；缺少資格時直接呼叫建立 API 也回 403。頁面使用 OpenAPI 生成的型別，顯示後端回傳的清單與管理操作。

[企業開通交易](../../backend/internal/business/enterprise/internal/adapter/firestore/store.go)

### 組織偏好與 Owner 移轉

後端用例負責清單、排序、預設值、授權與偏好保存；HTTP adapter 轉成生成的 DTO。後續組織資源請求須明確帶目標 organizationId，後端逐次核對資源歸屬與操作權限。切換選單只更新個人偏好。

組織頁的「設定」提供 Owner 移轉。畫面從 People 名單選擇接任者，確認後以 `memberId` 呼叫 `PUT /api/v1/organizations/{organizationId}/owner`，成功回 204 並重讀名單與側欄。後端在指定組織的交易內解析成員代碼。請求以組織範圍內的成員代碼指定接任者。

[組織契約](../../api/contract/organization/context.yaml)

### 權威與狀態

| 資源         | 資格與角色權威                                                                                          | 管理狀態                                                                   |
| ------------ | ------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| Organization | 現任 Owner 以同頻道的所有權狀態為準，本人亦須有有效成員資格。[權威欄位](data_model.md#資格與聊天室文件) | 移轉只改 Owner 及 Owner 版本；成員退出保留 removed、版本與最近退出時間     |
| Enterprise   | 啟用資源與有效 owner、manager 或 member 關係；Owner 管理成員、Manager 管理 Team                         | removed、disabled 均阻止該路徑。另有獨立組織資格時，只取得該組織的可見投影 |
| Team         | 自身有效關係與目前上層的類型、ID、Generation 全部相符                                                   | Team 需為 ACTIVE 且啟用；重新授予才會更新 ParentGeneration                 |

成員關係使用 channel 下的 memberships 集合，文件鍵為既有的 firestorekey.Encode(kind, id, user)。列舉用的 resourceType、resourceId、userId 應與文件鍵一致。角色改變保留連續成員的 Generation，移除後重新加入增加 Generation。缺少有效關係時不授權。

## 資料、事件與一致性

- **Data**。各領域持有資格、所有權及資源資料。授權模組持有聊天室指定與綁定核准。
- **Event**。核准、消耗與異動的稽核和重送收據依操作矩陣保存。
- **Consistency**。寫入於提交交易內重查相關資格及版本。

### 一致性

提交時點與外部事實的驗證要求依[寫入決定與提交](../standards/architecture.md#寫入決定與提交)。

LINE Platform 是 LINE 群員資格的唯一權威。需要群員資格的操作在執行前即時查驗，逾時、查無成員或無法確認時拒絕。Firestore 是站內角色、會員資格、資源關係與狀態的唯一權威，寫入交易重新讀取相關事實。LINE 查驗與 Firestore 提交之間可能發生離群，包含交易重試期間。這是接受的跨系統 TOCTOU 邊界，群員查驗結果僅用於當次操作。

## 介面、依賴與時序

- **Interface**。群組綁定核准、身分與資格介面見清冊。操作矩陣列出結果。
- **Sequence**。解析主體 → 讀取權威事實 → 判定 → 寫入交易重查 → 回傳結果。

### Context Mapping — 上下文映射

箭頭由資料或決策的提供方指向使用方。

```mermaid
flowchart LR
  n0["Identity"]
  n1["授權判定"]
  n2["Membership"]
  n3["資源領域"]
  n4["Authorization"]
  n5["Repository"]
  n6["Team"]
  n0 -->|"可信使用者識別"| n1
  n2 -->|"當前角色"| n1
  n3 -->|"資源歸屬及操作政策"| n1
  n4 -->|"ConsumeBinding 驗證並使用聊天室綁定同意"| n5
  n4 -->|"聊天室連結的授權決策"| n6
```

| 提供方        | 使用方     | 交換的資料或決策                        |
| ------------- | ---------- | --------------------------------------- |
| Identity      | 授權判定   | 可信使用者識別                          |
| Membership    | 授權判定   | 當前角色                                |
| 資源領域      | 授權判定   | 資源歸屬及操作政策                      |
| Authorization | Repository | ConsumeBinding 驗證並使用聊天室綁定同意 |
| Authorization | Team       | 聊天室連結的授權決策                    |

[領域實作](../../backend/internal/business/authorization/)

### 操作與呼叫端清冊

`group` 的 `setGroupBindingRequest` 連到本文件的聊天室連結授權。`identity` 提供可信操作者，`membership` 提供成員資格；各自的操作、契約與呼叫端見[身分設計](identity.md)及[成員資格設計](membership.md)。

相關能力鍵為 `group`、`identity`、`membership`。[契約清冊](../../api/contract/capabilities.json)

### 從公開契約追到業務實作

| 能力         | 契約                                                          | 傳輸介面                                                                            | 業務規則或用例                                                                           |
| ------------ | ------------------------------------------------------------- | ----------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `identity`   | [請求與回應](../../api/contract/identity/identity.yaml)       | [入口](../../backend/internal/business/identity/internal/adapter/http/identity.go)  | [核心](../../backend/internal/business/identity/internal/application/session/session.go) |
| `membership` | [請求與回應](../../api/contract/organization/membership.yaml) | [入口](../../backend/internal/business/membership/internal/adapter/http/members.go) | [核心](../../backend/internal/business/membership/internal/application/members.go)       |

## 驗收案例與待決事項

用同一申請核對範圍、到期及資源異動後的拒絕結果。[核准交易測試](../../backend/internal/business/authorization/internal/adapter/firestore/approval_test.go)

### 實作與驗證入口

- OpenAPI operationId、公開方法、Go handler、業務實作及前端消費端的逐筆對照保存在[操作清冊](../../api/contract/capabilities.json)。[企業契約](../../api/contract/enterprise/enterprises.yaml) · [組織名單契約](../../api/contract/organization/membership.yaml)
- 資格的交易判斷、父世代和候選索引見[資格讀取](../../backend/internal/business/membership/internal/adapter/firestore/qualification.go)。授權回歸覆蓋 [HTTP 操作鏈](../../backend/internal/business/organization/internal/adapter/http/routes_test.go)、[邀請與退出](../../backend/internal/business/membership/internal/adapter/firestore/invitations_test.go)與 [Team 交易與重送](../../backend/internal/business/team/internal/adapter/firestore/activation_test.go)。

### 規則驗收對照

| 情境             | 預期結果                                                          | 證據或完成條件                                                                                                                                                  |
| ---------------- | ----------------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 核准範圍與撤權   | 過期、改換設定人或資源歸屬後，舊核准不能提交綁定。                | [測試原始碼](../../backend/internal/business/authorization/internal/adapter/firestore/approval_test.go)中的 `TestDelegatedConsentScopeExpiryAndResourceChanges` |
| 讀取、貢獻及治理 | 以不同的 Owner 或成員資格執行相同資源操作，依各能力得到不同許可。 | [測試原始碼](../../backend/internal/business/authorization/ownership_test.go)中的 `TestOwnerQualification`                                                      |
| 指定防重         | 同一操作重送維持一致，指定修訂後舊版本不再有效。                  | [測試原始碼](../../backend/internal/business/authorization/internal/adapter/firestore/operators_test.go)中的 `TestNominationReplayAndRevision`                  |

## 第二階段目標：權限決策

現況、前置依賴與驗收條件見[開發清單](model/delivery_plan.md)。下列操作為第二階段目標。

授權輸入包含驗證後的 Actor、channel、目標真實 Owner、Action、當前治理及資源狀態。先排除跨租戶、不合生命週期及失效資格，再合併明確允許該 Action 的有效關係。最後套用企業上限或本庫啟用的限制。Owner 專屬動作查 Ownership，不能由角色集合拼出。各業務自行決定版本、作者、狀態轉換。對可存在性敏感的查詢統一遮蔽。能讀資源但不能執行的操作依該端點既有 403／404 契約處理。

### D05

**組織基礎權限**　Organization 保存 baseRole（none、read、write 或 admin，預設 none）。Repository 在目標組織庫彙合有效成員基礎、明示與團隊授權的具名 permission 聯集。依逐動作表判斷 Moderate，可分類與管理標籤，但單獨這個角色不包含參與 Discussion；正式 Owner 的專屬操作另查所有權。

**等價轉譯。** 組織基礎角色只及有效成員，較高直接或團隊權保留，外部人不繼承。動作集合取聯集可保留細分角色的個別例外。設定 admin 前顯示影響所有現在及未來組織成員，不能由基礎角色成為組織 Owner。

`GET／PUT org/base-permission` 已接線。Organization 透過現行有效 Owner 判定保護設定，更新需提供當前版次。Repository 在同一交易內重讀有效會員資格並彙合基礎與直接庫授權。團隊來源依 D06、D07 接入同一動作決策。[GitHub 產品參照](https://docs.github.com/en/organizations/managing-user-access-to-your-organizations-repositories/managing-repository-roles/setting-base-permissions-for-an-organization)
