# 成員資格與治理操作

Identity 確認 Cookie、Bearer 或已驗簽 LINE 事件中的本人。Organization 擁有組織歸屬與單一 Owner；Enterprise 決定企業治理；Team 決定啟用、管理範圍及指派。Membership 保存這些決策所需的成員關係、世代與異動收據。前端根據後端查詢結果顯示操作，寫入時後端再次確認。

## 權威與狀態

| 模式／資源          | 資格與角色權威                                                                  | 管理狀態                                                                   |
| ------------------- | ------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| Legacy Organization | ownerUserId、memberUserIds；舊式 Team 管理另有管理者欄位                        | 空模式與 legacy 沿用原路徑，disabled 阻止授權                              |
| 正式 Organization   | memberships 中有效 member；resourceMembershipStates 的 Owner 本人也須有效       | 移轉只改 Owner 及 Owner 版本；成員退出保留 removed、版本與最近退出時間     |
| Legacy Enterprise   | 單一或複數 Owner、managerUserIds；依附組織的讀者另依可見資源取得投影            | entitlement 控制開通與開通重送                                             |
| 正式 Enterprise     | 啟用資源與有效 owner、manager 或 member 關係；Owner 管理成員、Manager 管理 Team | removed、disabled 均阻止該路徑。另有獨立組織資格時，只取得該組織的可見投影 |
| 正式 Team           | 自身有效關係與目前上層的類型、ID、Generation 全部相符                           | Team 需為 ACTIVE 且啟用；重新授予才會更新 ParentGeneration                 |

正式關係使用 channel 下的 memberships 集合，文件鍵為既有的 firestorekey.Encode(kind, id, user)。列舉用的 resourceType、resourceId、userId 應與文件鍵一致。角色改變保留連續成員的 Generation，移除後重新加入增加 Generation。舊式文件的資格不參與正式成員判定。

## 操作矩陣

下表的「無事件」指沒有對外發布的業務事件。收據、稽核與 HTTP 或 LINE 結果分列。讀取入口不改寫業務狀態。

| Actor／Resource                      | Action                                       | Authority／Authorization                                                | Policy                                                          | Current → Next                                    | Event／Result                                      |
| ------------------------------------ | -------------------------------------------- | ----------------------------------------------------------------------- | --------------------------------------------------------------- | ------------------------------------------------- | -------------------------------------------------- |
| 訪客／Mini App                       | getMiniAppConfig                             | 公開設定                                                                | 限公開欄位                                                      | 唯讀                                              | 無事件；設定                                       |
| 本人／Identity                       | getCurrentUser                               | 已驗憑證                                                                | 限本人                                                          | 唯讀                                              | 無事件；使用者                                     |
| LINE 本人／Session                   | createSession、refreshSession、deleteSession | 驗 token 或現行 Session；依入口驗證 CSRF                                | 效期與撤銷檢查                                                  | 建立、更新或撤銷                                  | 無事件；Cookie                                     |
| 已登入者或已驗簽私聊者／Organization | createOrganization、LINE 建立組織            | 本人建立；首位 Owner 取自 Actor                                         | 名稱有效；LINE 使用對話收據                                     | 不存在 → 正式資源、Owner 狀態、初始 member 同交易 | 無事件；組織或對話回覆                             |
| 本人／組織偏好                       | getOrganizationContext、selectOrganization   | 依每個組織模式取資格；正式候選重驗資源及關係                            | 選取限可見組織                                                  | 讀快照或更新本人偏好                              | 無事件；排序後的導覽                               |
| Owner／組織邀請                      | LINE 邀請加入、撤銷邀請                      | 依模式解析目前 Owner                                                    | 原事件重送、24 小時效期；已接受的邀請不可撤回                   | 建立或標為 revoked                                | 無整合事件；私聊回覆                               |
| 受邀本人／Membership                 | LINE 接受邀請                                | 當前 Owner、邀請的 Owner 版本與本人當前資格                             | 未消耗、未過期、晚於最近退出；相同已接受事件重送                | Legacy 更新陣列；正式建立或重新啟用關係           | 接受稽核；私聊回覆                                 |
| 成員／名單                           | listOrganizationMembers                      | 模式對應名單，Owner 須有效                                              | 回傳組織範圍的 memberId                                         | 唯讀                                              | 無事件；People 與能力                              |
| 成員或 Owner／組織關係               | leaveOrganization、removeOrganizationMember  | 本人退出；只准 Owner 移除他人                                           | Owner 須先移轉；收據檢查目標                                    | 有效 → 退出；正式保留世代                         | departure 收據與稽核；204                          |
| 現任 Owner／Organization             | transferOrganization                         | 同一交易解析目標的有效名單與現任 Owner                                  | 單一接任者；保留兩人的成員資格                                  | Owner 更換、Owner 版本遞增                        | 無事件；依舊版 userId 或 memberId 契約回應         |
| 獲授權本人／Enterprise               | createEnterprise、LINE 建立企業              | 伺服器 entitlement；已開通的 API 重送核對當前 Owner                     | 單次開通、有效名稱                                              | 未開通 → 正式企業與 Owner，連結 entitlement       | 無事件；企業或 LINE 回覆                           |
| 成員或關聯組織讀者／Enterprise       | getEnterprise                                | 依資源模式讀目前角色與可見組織                                          | Member 限可見投影；Manager 可管理 Team                          | 唯讀                                              | 無事件；企業詳情及能力                             |
| 企業 Owner／Enterprise               | getEnterpriseMembershipState                 | 正式、有效 Owner                                                        | 取得本次操作預期版本                                            | 唯讀                                              | 無事件；治理版本                                   |
| 企業 Owner／Enterprise               | addEnterpriseOwner                           | 依現行模式確認 Owner                                                    | 保留原公開操作；相同有效 Owner 重送無異動                       | 新增 Owner；正式模式遞增治理版本                  | 無整合事件；企業連結                               |
| 企業 Owner／直接關係                 | setEnterpriseMemberRole                      | 正式 Owner；Manager、Member 無權修改                                    | member、manager、owner 或 removed；版本相符；保留最後一位 Owner | 關係、治理版本與收據同交易；同鍵同內容重送        | membershipAudits；204，版本衝突或最後 Owner 回 409 |
| 企業與組織共同 Owner／組織           | attachEnterpriseOrganization                 | 同交易核對兩個資源各自的 Owner                                          | 只能加入單一企業；相同連結重送                                  | 未連結 → 連結                                     | 無事件；企業連結                                   |
| 上層管理者／Team                     | setTeamManagement                            | 既有綁定驗舊 Team 管理人；提供初始維護者時驗上層正式資格，必要時查 LINE | 已啟用時只接受一致重送                                          | 未綁定 → 正式上層、初始 Maintainer                | team_opened 收據；204                              |
| 上層管理者或 Maintainer／Team 關係   | TeamMembers.Change 內部用例                  | Team domain 檢查管理者、既有角色、目標角色；授予另驗目標上層            | 交易內驗版本；維護者不可任意授予維護者                          | 授予、重新授予或移除                              | team_member_change 收據；成功或衝突                |
| 組織讀者／Teams                      | listOrganizationTeams                        | 組織當前資格；正式 Team 再驗衍生資格                                    | 企業指派須仍符合同一管理範圍                                    | 唯讀                                              | 無事件；可見清單                                   |
| 企業 Owner 或 Manager／Team 指派     | assignEnterpriseTeam、removeEnterpriseTeam   | 交易讀企業角色與組織、Team 現況                                         | 同企業、資源有效；只處理該組合                                  | 指派建立或解除                                    | 無事件；204                                        |
| Team 讀者／Group                     | listGroups、getGroup                         | 依模式查 LINE 或正式 Team 與上層當代資格                                | 候選逐筆核對；不同上層不可沿用舊世代                            | 唯讀                                              | 無事件；清單或詳情                                 |
| Repo、Project 操作者／組織擁有的資源 | Repository 及 Project 現有讀寫操作           | 以組織的當前資格作基本存取判斷，資源用例另行決定具體操作                | 個人 Owner、Creator 限制及資源版本仍由所屬領域檢查              | 依各命令改變資源                                  | 依各領域事件、歷史及回應                           |

## 實作與驗證入口

- OpenAPI operationId、公開方法、Go handler、業務實作及前端消費端的逐筆對照保存在[操作清冊](../../api/contract/capabilities.json)。[企業契約](../../api/contract/enterprise/enterprises.yaml) · [組織名單契約](../../api/contract/organization/membership.yaml)
- 資格的交易判斷、父世代和候選索引見[資格讀取](../../backend/internal/business/membership/adapter/firestore/qualification.go)。授權回歸覆蓋 [HTTP 操作鏈](../../backend/internal/business/organization/adapter/http/routes_test.go)、[邀請與退出](../../backend/internal/business/membership/adapter/firestore/invitations_test.go)與 [Team 交易與重送](../../backend/internal/business/team/adapter/firestore/activation_test.go)。
- 遷移所需的唯讀預演、逐操作決策比較、切換前置條件與異常恢復見[遷移流程](../workflows/membership_migration.md)。

正式 Owner 降級或撤銷時，交易會記錄該使用者的異動版本。舊版新增 Owner 操作缺少請求識別與預期版本；對曾被降級的對象回覆 409，以免較早的請求重送使資格重新生效。有意再次授權時，Owner 先取得最新治理版本，再呼叫 setEnterpriseMemberRole。
