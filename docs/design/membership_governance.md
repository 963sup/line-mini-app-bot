# 成員資格與治理操作

Identity 確認 Cookie、Bearer 或已驗簽 LINE 事件中的本人。Organization 擁有組織歸屬與單一 Owner；Enterprise 決定企業治理；Team 決定啟用、管理範圍及指派。Membership 保存這些決策所需的成員關係、世代與異動收據。前端根據後端查詢結果顯示操作，寫入時後端再次確認。

Team 使用獨立 UUID。開通時用 TeamID 定位 `teams/{teamId}`，用 GroupID 定位同一 channel 的 `teamLineGroups/{groupId}` 並查證 LINE 成員資格。交易核對聊天室連線與上層資格後，一次建立 Team、記下雙向識別、管理歸屬與首位 Maintainer。相同命令可重送；同一聊天室不能再開通另一個 Team。Membership 文件鍵、候選及指派都使用 TeamID。LINE 事件在聊天室文件保存連線與水位，改名時同步 Team 顯示名稱。群組選單核對正式資格及聊天室可用性，回傳實際 GroupID 供出勤補正使用。

## 權威與狀態

| 資源         | 資格與角色權威                                                                  | 管理狀態                                                                   |
| ------------ | ------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| Organization | memberships 中有效 member；resourceMembershipStates 的 Owner 本人也須有效       | 移轉只改 Owner 及 Owner 版本；成員退出保留 removed、版本與最近退出時間     |
| Enterprise   | 啟用資源與有效 owner、manager 或 member 關係；Owner 管理成員、Manager 管理 Team | removed、disabled 均阻止該路徑。另有獨立組織資格時，只取得該組織的可見投影 |
| Team         | 自身有效關係與目前上層的類型、ID、Generation 全部相符                           | Team 需為 ACTIVE 且啟用；重新授予才會更新 ParentGeneration                 |

成員關係使用 channel 下的 memberships 集合，文件鍵為既有的 firestorekey.Encode(kind, id, user)。列舉用的 resourceType、resourceId、userId 應與文件鍵一致。角色改變保留連續成員的 Generation，移除後重新加入增加 Generation。缺少有效關係時不授權。

## 操作矩陣

下表的「無事件」指沒有對外發布的業務事件。收據、稽核與 HTTP 或 LINE 結果分列。讀取入口不改寫業務狀態。

| Actor／Resource                      | Action                                       | Authority／Authorization                                     | Policy                                                          | Current → Next                                    | Event／Result                                      |
| ------------------------------------ | -------------------------------------------- | ------------------------------------------------------------ | --------------------------------------------------------------- | ------------------------------------------------- | -------------------------------------------------- |
| 訪客／Mini App                       | getMiniAppConfig                             | 公開設定                                                     | 限公開欄位                                                      | 唯讀                                              | 無事件；設定                                       |
| 本人／Identity                       | getCurrentUser                               | 已驗憑證                                                     | 限本人                                                          | 唯讀                                              | 無事件；使用者                                     |
| LINE 本人／Session                   | createSession、refreshSession、deleteSession | 驗 token 或現行 Session；依入口驗證 CSRF                     | 效期與撤銷檢查                                                  | 建立、更新或撤銷                                  | 無事件；Cookie                                     |
| 已登入者或已驗簽私聊者／Organization | createOrganization、LINE 建立組織            | 本人建立；首位 Owner 取自 Actor                              | 名稱有效；LINE 使用對話收據                                     | 不存在 → 組織資源、Owner 狀態、初始 member 同交易 | 無事件；組織或對話回覆                             |
| 本人／組織偏好                       | getOrganizationContext、selectOrganization   | 以成員關係列出候選，逐筆重驗資源及關係                       | 選取限可見組織                                                  | 讀快照或更新本人偏好                              | 無事件；排序後的導覽                               |
| Owner／組織邀請                      | LINE 邀請加入、撤銷邀請                      | 確認目前 Owner 及其有效成員資格                              | 原事件重送、24 小時效期；已接受的邀請不可撤回                   | 建立或標為 revoked                                | 無整合事件；私聊回覆                               |
| 成員／名單                           | listOrganizationMembers                      | 列出有效成員，Owner 須有效                                   | 回傳組織範圍的 memberId                                         | 唯讀                                              | 無事件；People 與能力                              |
| 成員或 Owner／組織關係               | leaveOrganization、removeOrganizationMember  | 本人退出；只准 Owner 移除他人                                | Owner 須先移轉；收據檢查目標                                    | 有效 → 退出；保留世代                             | departure 收據與稽核；204                          |
| 現任 Owner／Organization             | transferOrganization                         | 同一交易解析目標的有效名單與現任 Owner                       | 單一接任者；保留兩人的成員資格                                  | Owner 更換、Owner 版本遞增                        | 無事件；204，請求使用 memberId                     |
| 獲授權本人／Enterprise               | createEnterprise、LINE 建立企業              | 伺服器 entitlement；已開通的 API 重送核對當前 Owner          | 單次開通、有效名稱                                              | 未開通 → 企業與 Owner，連結 entitlement           | 無事件；企業或 LINE 回覆                           |
| 成員或關聯組織讀者／Enterprise       | getEnterprise                                | 讀目前角色與可見組織                                         | Member 限可見投影；Manager 可管理 Team                          | 唯讀                                              | 無事件；企業詳情及能力                             |
| 企業 Owner／Enterprise               | getEnterpriseMembershipState                 | 有效 Owner                                                   | 取得本次操作預期版本                                            | 唯讀                                              | 無事件；治理版本                                   |
| 企業 Owner／直接關係                 | setEnterpriseMemberRole                      | 有效 Owner；Manager、Member 無權修改                         | member、manager、owner 或 removed；版本相符；保留最後一位 Owner | 關係、治理版本與收據同交易；同鍵同內容重送        | membershipAudits；204，版本衝突或最後 Owner 回 409 |
| 企業與組織共同 Owner／組織           | attachEnterpriseOrganization                 | 同交易核對兩個資源各自的 Owner                               | 只能加入單一企業；相同連結重送                                  | 未連結 → 連結                                     | 無事件；企業連結                                   |
| 上層管理者／Team                     | setTeamManagement                            | 驗上層管理權及初始維護者的上層資格，必要時查 LINE            | 已啟用時只接受一致重送                                          | 未綁定 → 管理上層、初始 Maintainer                | team_opened 收據；204                              |
| 上層管理者或 Maintainer／Team 關係   | listTeamMembers、setTeamMember               | Team domain 檢查管理者、既有角色、目標角色；授予另驗目標上層 | 交易內驗版本；維護者不可任意授予維護者                          | 授予、重新授予或移除                              | team_member_change 收據；成功或衝突                |
| 組織讀者／Teams                      | listOrganizationTeams                        | 組織當前資格；Team 再驗衍生資格                              | 企業指派須仍符合同一管理範圍                                    | 唯讀                                              | 無事件；可見清單                                   |
| 企業 Owner 或 Manager／Team 指派     | assignEnterpriseTeam、removeEnterpriseTeam   | 交易讀企業角色與組織、Team 現況                              | 同企業、資源有效；只處理該組合                                  | 指派建立或解除                                    | 無事件；204                                        |
| Team 讀者／Group                     | listGroups、getGroup                         | 驗證 Team 關係與上層當代資格                                 | 候選逐筆核對；不同上層不可沿用舊世代                            | 唯讀                                              | 無事件；清單或詳情                                 |
| Repo、Project 操作者／組織擁有的資源 | Repository 及 Project 現有讀寫操作           | 以組織的當前資格作基本存取判斷，資源用例另行決定具體操作     | 個人 Owner、Creator 限制及資源版本仍由所屬領域檢查              | 依各命令改變資源                                  | 依各領域事件、歷史及回應                           |

一般有效 Team 成員可檢視有效名單中的角色與團隊限定識別。維護者與上層管理者取得操作所需的目標身分及版本。受上層資格撤銷影響的舊關係不列為有效成員。上層管理者可從團隊清單，或在管理區輸入已知團隊 ID 進入。

## 實作與驗證入口

- OpenAPI operationId、公開方法、Go handler、業務實作及前端消費端的逐筆對照保存在[操作清冊](../../api/contract/capabilities.json)。[企業契約](../../api/contract/enterprise/enterprises.yaml) · [組織名單契約](../../api/contract/organization/membership.yaml)
- 資格的交易判斷、父世代和候選索引見[資格讀取](../../backend/internal/business/membership/adapter/firestore/qualification.go)。授權回歸覆蓋 [HTTP 操作鏈](../../backend/internal/business/organization/adapter/http/routes_test.go)、[邀請與退出](../../backend/internal/business/membership/adapter/firestore/invitations_test.go)與 [Team 交易與重送](../../backend/internal/business/team/adapter/firestore/activation_test.go)。

## 開發資料與契約切換

對本機隔離的 Firestore Emulator 執行 `FIRESTORE_EMULATOR_HOST=127.0.0.1:18080 python3 scripts/db/seed_membership.py`。固定的 `demo-membership` 專案與 `development` channel 會取得一組企業、組織、Team 及對應資格。重跑會驗證內容；遇到同 ID 異值時會停止。舊開發資料應在經核准的環境重新建立。

本版刻意移除 `addEnterpriseOwner`，由 `getEnterpriseMembershipState` 搭配 `setEnterpriseMemberRole` 接替。`transferOrganization` 只接受 `memberId` 並回傳 204。`setTeamManagement` 要求 `initialMaintainerUserId`。以核准新版契約的提交設定相容性基準，後續改動繼續通過既有 public 與 worker 相容性檢查。

### 開發環境重建範圍

以新的隔離 Firestore project／database，或經核准的開發 channel 初始化。需要重建的是企業、組織、Team 資源及其成員關係、Organization Owner 狀態與現行 Team 管理歸屬。舊邀請、退出紀錄、異動收據、選擇偏好及組織下的企業 Team 指派都綁定原資源與世代，應由現行操作重新產生。開通權益須指向本次環境的企業或由開通流程重新兌現。

先確認 project、database、channel 和 LINE 測試身分，再套用該環境的 Firestore 索引。測試可直接執行前述 Seed。開發環境以現行操作依序開通企業、建立組織、連結組織、建立上層資格、觀察 LINE 群組、啟用 Team 並指派初始 Maintainer，再產生邀請及成員異動。Repository、Project、Journal 以測試操作建立或連到新建的組織，由新組織的現行資格驗收讀寫。既有產品資料與獨立稽核紀錄須保留，任何原地清除須另外核准目標與範圍。

驗收包含 Seed 重跑、Organization Owner 移轉、Enterprise 最後 Owner 保護、Team 上層撤權與重新加入、外部使用者遭拒，以及三種下游資源的讀寫。部署前還須確認新舊 revision 的資料隔離與回退條件。

### 合併驗收

[Public 契約核准清單](../../api/contract/approved-public-changes.json) 固定這次三項操作的前後內容指紋。Public 檢查仍比對事件基準、設定的支援基準及可達的正式 Tag 中由工作流程選定的版本。只有操作、舊內容和新版內容全部一致才套用核准，Worker 不套用這份核准清單。基準更新應指向已進入 main 的完整 SHA；使用 squash 或 rebase 時，採實際合併後的 SHA。
