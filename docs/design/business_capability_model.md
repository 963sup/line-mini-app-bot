---
status: draft
owner: 各業務領域維護者
---

# 業務能力模型

## 1. 產品定位與業務目標

本產品讓成員在 LINE 對話與 MINI App 中協作，從企業與組織管理、專案執行到現場出勤與日誌紀錄。產品目標是讓成員在所屬工作範圍完成任務，讓具管理權限的人員檢視成果、處理申請與驗收。

### 我想做什麼？從哪裡開始？

在 Bot 私聊或群組聊天室輸入「選單」，再依下表選擇。粗體是現行選單上的文字。

| 我想做的事     | 在哪裡點選          | 點選後會看到什麼                                                   |
| -------------- | ------------------- | ------------------------------------------------------------------ |
| 查我自己的出勤 | 私聊 → **我的出勤** | 選擇群組、月份，查看自己的月統計與逐日明細                         |
| 記錄上班或下班 | 群組 → **打卡**     | 顯示打卡選項，接著選擇本次要記錄的動作                             |
| 看群組出勤概況 | 群組 → **出勤**     | 在聊天室查看群組統計卡片，內含人數、資料時間與計算說明             |
| 漏打卡         | 群組 → **補卡**     | 開啟 MINI App 填寫遺漏打卡或班次                                   |
| 時間不正確     | 群組 → **更正**     | 開啟本人出勤紀錄，選擇既有班次後提出更正                           |
| 要請假         | 群組 → **請假**     | 收到表單入口，開啟 MINI App 填寫申請                               |
| 寫一筆工作日誌 | 群組 → **日誌**     | 開啟日誌填寫頁；群組有唯一有效的工作空間識別碼時，入口會帶入該空間 |
| 建立組織       | 私聊 → **建立組織** | 進入組織建立流程，完成後取得資源入口                               |
| 建立企業       | 私聊 → **建立企業** | 檢查開通資格後進入企業建立流程，完成後取得資源入口                 |

「日誌」需要有效的 HTTPS MINI App 網址才會出現在群組選單。其他入口的完整顯示條件見 [LINE 互動盤點](line_interaction_model.md)。

## 2. 業務領域（Business Domain）

每列以業務結果識別能力。契約鍵供查閱第 10 節的能力登錄檔。

| 業務領域     | 業務能力                           | 代表契約鍵                                                                                                                |
| ------------ | ---------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| Enterprise   | 企業管理                           | enterprise                                                                                                                |
| Organization | 組織管理                           | organization                                                                                                              |
| Team         | 團隊與群組管理                     | team                                                                                                                      |
| Membership   | 成員資格管理                       | membership                                                                                                                |
| Repository   | 工作空間、標籤、里程碑、Wiki       | repository.spaces、repository.labels、repository.milestones、repository.wiki                                              |
| Project      | 專案、項目、欄位、檢視、驗收       | project、project.items、project.fields、project.views、project.inspections                                                |
| Issue        | 問題管理                           | issue                                                                                                                     |
| Discussion   | 討論與留言                         | discussion、discussion.comments                                                                                           |
| Journal      | 日誌管理                           | journal                                                                                                                   |
| Attendance   | 打卡、出勤、工時、請假、補正、審核 | attendance.punch、attendance.records、attendance.worktime、attendance.leave、attendance.corrections、attendance.approvals |
| Object       | 物件、範本、文件擷取               | object、object.poppler                                                                                                    |
| Explore      | 跨領域資源搜尋                     | explore                                                                                                                   |
| Summary      | 訊息收集與摘要                     | summary.messagecollection、summary.summarization                                                                          |
| Weather      | 天氣資訊                           | weather.forecast                                                                                                          |

## 3. 業務能力（Business Capability）

能力描述使用者能達成的結果。例如「出勤查詢」讓本人檢視出勤紀錄；「出勤看板」讓獲授權者查看群組統計。兩者同屬 Attendance，但查詢對象與資料範圍不同。同一能力可有多個介面入口。

## 4. 行為主體（Actor）

| 主體           | 任務與範圍                                   |
| -------------- | -------------------------------------------- |
| 成員本人       | 打卡、查閱本人出勤、提出補正                 |
| 協作者         | 在獲授權的工作空間處理專案、問題、討論及日誌 |
| 管理者／審核者 | 在授權範圍管理資源或審核申請                 |
| 系統工作程序   | 代表系統處理訊息收集與摘要工作               |

這些名稱描述參與流程的身分；實際權限依[授權模型](authorization.md)判定。

## 5. 業務資源（Resource）

以出勤為例，Punch Event 記錄一次打卡，Attendance Record 是查詢出勤的對象，Attendance Board 呈現群組彙總，Correction 保存補正申請。Journal 是工作日誌。資源識別、歸屬與操作範圍見[資源模型](resource_model.md)。

## 6. 業務操作（Action）

Clock In 表示上班打卡，Create、Read、Update 分別表示建立、讀取與修改資源，Approve 表示審核通過。業務操作描述使用者意圖；LINE 的 Message、Postback 與 URI 描述觸發方式。

## 7. 跨領域業務流程（Workflow）

| 使用者目標         | 領域如何協作                                                                       | 結果                   |
| ------------------ | ---------------------------------------------------------------------------------- | ---------------------- |
| 搜尋並查看工作資源 | Explore 回傳搜尋結果，使用者開啟選定資源，由所屬領域依授權讀取                     | 查看資源詳情           |
| 查閱群組出勤       | 依 Team 與 Membership 所代表的群組與成員範圍確認存取資格，再由 Attendance 查詢統計 | 取得指定群組的出勤看板 |

此處描述業務參與關係。事件及狀態變更分別見第 10 節的事件與狀態模型。

## 8. 功能與互動介面對應

**下表是建議配置。要找今天可以點的按鈕，請看第 1 節。** 例如，建議配置將定位打卡放在 MINI App；現行群組選單也提供「打卡」，點選後會顯示打卡選項。

私聊與群組透過 Messaging API 顯示訊息。「入口」表示點選後前往另一個介面；「授權摘要」表示依權限顯示部分資訊；「通知」只傳達消息，審核者需到審核頁作決定。「—」表示這份建議未指定該介面的操作。

| 業務能力 | Resource          | Action   | 1：1 | 群組                   | MINI App |
| -------- | ----------------- | -------- | ---- | ---------------------- | -------- |
| 打卡     | Punch Event       | Clock In | 操作 | —                      | 定位打卡 |
| 出勤查詢 | Attendance Record | Read     | 查詢 | 授權摘要               | 詳細紀錄 |
| 出勤看板 | Attendance Board  | Read     | —    | 聊天室統計卡片（Flex） | 統計看板 |
| 建立日誌 | Journal           | Create   | 入口 | 入口                   | 表單     |
| 查詢日誌 | Journal           | Read     | 入口 | 授權摘要               | 列表     |
| 編輯日誌 | Journal           | Update   | —    | —                      | 編輯表單 |
| 補正審核 | Correction        | Approve  | 通知 | —                      | 審核頁面 |

## 9. 功能實作狀態

| 範圍                                 | 可確認的狀態                                     | 查核依據                                           |
| ------------------------------------ | ------------------------------------------------ | -------------------------------------------------- |
| 第 2 節各領域                        | 代表能力已有契約登錄，可依鍵追查 Adapter 與 Core | [能力登錄檔](../../api/contract/capabilities.json) |
| 打卡選項、個人月度出勤、群組出勤統計 | 現行互動盤點已記錄 Quick Reply 與兩個 Flex 案例  | [LINE 互動盤點](line_interaction_model.md)         |
| 第 8 節其餘介面配置                  | 建議設計，逐格實作與端到端驗收待確認             | 對照各能力契約、介面入口與行為測試                 |

## 10. 業務能力與契約索引

依第 2 節的契約鍵查[能力登錄檔](../../api/contract/capabilities.json)。每筆的 `contract`、`adapter`、`core`、`specification` 分別指向 API 契約、轉接層、核心實作與規格。

| 要回答的問題               | 權威來源                                                                                                |
| -------------------------- | ------------------------------------------------------------------------------------------------------- |
| 系統能完成哪些業務目標？   | 本業務能力模型                                                                                          |
| 管理哪些資源？             | [Resource Model](resource_model.md)                                                                     |
| 遵守哪些業務規則？         | [Domain Rules](domain_rules.md)                                                                         |
| 誰可以操作？               | [Authorization](authorization.md)                                                                       |
| 操作如何改變狀態？         | [State Transition](state_transition.md)                                                                 |
| 發生哪些事件？             | [Event Model](event_model.md)                                                                           |
| 資料如何組織？             | [Data Model](data_model.md)                                                                             |
| 使用者如何操作並取得結果？ | [LINE Interaction Model](line_interaction_model.md) 與[互動分配標準](../standards/line_interactions.md) |

## 七要素用例矩陣

基準為 main 的 `b224924aa27d9ab620bece8ff40d5af7c75fd0cb`。下表依決策與提交邊界合併操作，保留 operationId 以便逐項查核。由兩份根契約展開 paths 的引用，可得公開 110、內部 1 個操作；另列產品外的 1 個定位診斷。40 個能力鍵包含型別、投影及事件入口，數量不能用作端點數。[公開契約](../../api/contract/openapi.yaml) · [內部契約](../../api/contract/internal_openapi.yaml) · [診斷](../../api/diagnostics/openapi.yaml)

「庫權」指啟用庫的個人 Owner 本人或目前符合組織資格者。「專案範圍」指 User 本人或可存取的 Organization；建立者另有編輯權。「無」表示沒有此操作的對外業務事件；收據、歷史及外部回覆另列。每列的 actor 來自後端已驗證的入口，欄位中的角色僅適用於該資源。

| Actor                   | Resource                      | Action／入口                                                                                                                                       | Authorization                                          | Policy                                           | State／交易邊界                                               | Event／可觀察結果                          |
| ----------------------- | ----------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------ | ------------------------------------------------ | ------------------------------------------------------------- | ------------------------------------------ |
| 訪客／登入者            | 設定／本人                    | getMiniAppConfig、getCurrentUser                                                                                                                   | 公開設定／僅本人                                       | 回傳允許欄位                                     | 唯讀                                                          | 無                                         |
| LINE 使用者             | Session                       | createSession、refreshSession、deleteSession                                                                                                       | 建立驗 token；續期或登出依目前憑證                     | 效期、撤銷、Cookie 保護                          | 建立、續期或失效；Session 保存                                | 無；Cookie                                 |
| 使用者                  | 組織／偏好                    | createOrganization、getOrganizationContext、selectOrganization                                                                                     | 建立者本人；選擇限可見清單                             | Owner 取自 actor；偏好限本人                     | 建立組織或寫偏好；清單讀快照                                  | 無                                         |
| 現任 Owner              | 組織                          | transferOrganization                                                                                                                               | 同組織有效成員接任                                     | 單一 Owner；建立者不變                           | 同交易更換 Owner、增加世代                                    | 無                                         |
| 成員／Owner             | 組織名單與成員關係            | listOrganizationMembers、leaveOrganization、removeOrganizationMember                                                                               | 成員可讀與自退；Owner 可移除他人                       | Owner 須先交接；依資源模式                       | 異動、退出時間、收據與稽核同交易                              | 稽核                                       |
| 開通者／企業讀者／Owner | Enterprise                    | createEnterprise、getEnterprise、getEnterpriseMembershipState、setEnterpriseMemberRole、attachEnterpriseOrganization                               | 開通資格／依可見範圍讀／Owner 管理；連結另核組織 Owner | 開通資格一次、不可跨既有歸屬                     | 建立與兌現同交易；連結由組織保存                              | 無                                         |
| 管理者／初始維護者      | Team 管理歸屬                 | setTeamManagement                                                                                                                                  | 依 legacy 管理者或啟用流程核對上層資格；需要時查 LINE  | 已啟用須匹配原歸屬與初始維護者                   | Team 與初始資格同交易；外部查驗在前                           | 無                                         |
| 組織讀者／有指派權者    | Team 指派                     | listOrganizationTeams、assignEnterpriseTeam、removeEnterpriseTeam                                                                                  | 讀組織或核企業管理權                                   | Team 與組織須同企業                              | 建立／移除組織與 Team 組合關係                                | 無                                         |
| 正式 Team 成員          | Group 目錄                    | listGroups、getGroup                                                                                                                               | membership 模式，含上層資格世代                        | 限 ACTIVE Team；候選須逐筆核驗                   | Team 與資格同交易                                             | 唯讀投影                                   |
| 庫使用者                | Repository／地址              | listRepositories、getRepository、updateRepositoryAddress                                                                                           | 讀取查庫權；地址限個人或組織 Owner                     | 地址格式與預期版本                               | 修改時同交易重查資格、Owner、版本                             | 無                                         |
| 登入者                  | Explore 摘要                  | searchExplore                                                                                                                                      | 可查已明確曝光的 ACTIVE 庫                             | 僅名稱比對，游標綁 actor 與條件                  | 逐頁查詢；詳情另行授權                                        | 無                                         |
| 庫使用者                | Space／Label                  | listRepositorySpaces、getRepositorySpace、createRepositorySpace、listLabels、createLabel、renameLabel                                              | 庫權                                                   | 空間同庫；標籤名稱唯一，改名核舊名               | 建立收據；改名與唯一索引同交易                                | 無                                         |
| 庫使用者／建立者        | Milestone                     | listMilestones、getMilestone、createMilestone、updateMilestone                                                                                     | 庫權；編輯限建立者                                     | 到期日、預期版本                                 | 建立收據、有效更新與歷史；進度按 Issue 計算                   | 歷史                                       |
| 庫使用者                | Wiki 頁與修訂                 | listWikiPages、getWikiPage、listWikiRevisions、createWikiPage、updateWikiPage                                                                      | 庫權                                                   | 同庫標題唯一、更新須同版                         | 頁與修訂同交易                                                | 版本歷史                                   |
| 庫使用者／作者          | Issue                         | listIssues、getIssue、createIssue、updateIssue                                                                                                     | 庫權；作者改正文與狀態，分類權限分判                   | 共用編號，分類引用同庫，支援關閉／重開           | 建立收據或版本更新                                            | 變更歷史                                   |
| 庫使用者／作者          | Discussion 與留言             | listDiscussions、getDiscussion、createDiscussion、updateDiscussion、listDiscussionComments、createDiscussionComment、updateDiscussionComment       | 庫權、正文編輯查作者、分類另判                         | 留言有自己的版本                                 | 建立鍵／版本檢查；新增留言不增加主題內容版本                  | Discussion 更新寫版本歷史                  |
| 庫使用者                | 庫統計                        | getRepositoryStatistics                                                                                                                            | 庫權                                                   | Project 僅計初始來源為本庫者                     | 同一讀取交易組合各域計數                                      | 無                                         |
| 專案使用者／建立者      | Project、欄位與檢視           | listOwnerProjects、getOwnerProject、createOwnerProject、updateOwnerProject                                                                         | 專案範圍；更新查建立者；複製另核來源與目的地           | 欄位被檢視引用時須先解開；複製只帶設定           | 建立收據；設定同 Project 版本                                 | 專案變更紀錄                               |
| 專案讀者／建立者        | Project Item／來源引用        | listOwnerProjectItems、addOwnerProjectItem、removeOwnerProjectItem、listProjectReferences、addProjectReference、removeProjectReference             | 讀專案；來源另授權；編輯查建立者                       | 來源庫須連結；有送驗歷史不可移除引用             | 引用與 Project 版本同交易；來源資格觀察時間見重構流程         | 變更紀錄                                   |
| 專案建立者              | 引用現況                      | getProjectReferenceState                                                                                                                           | 專案範圍及建立者                                       | 擇一使用 item ID 或完整來源鍵                    | 唯讀交易核是否存在                                            | 無；不作收據                               |
| 專案參與者              | Inspection Submission         | listInspectionSubmissions、submitInspection                                                                                                        | 專案範圍與來源庫存取                                   | 只收工程物件引用，pending 重送比對本人與內容     | 送件、來源版本及最新送件指標同交易；不改來源進度              | 送件紀錄                                   |
| 庫使用者／建立者        | Object 樹／數量歷史           | listObjects、getObject、createObject、updateObject、listObjectQuantityChanges                                                                      | 庫權；修改查建立者                                     | 同庫父節點；數量與進度符合精度、上下界           | 物件與歷史同交易；啟用投遞時併寫 outbox                       | 有效總量異動可發布 object.quantity_changed |
| 本人／庫使用者          | 個人或庫範本、實例            | listObjectTemplates、getObjectTemplate、createObjectTemplate、listPersonalObjectTemplates、createPersonalObjectTemplate、instantiateObjectTemplate | 來源依其庫權或本人；實例另核目標庫                     | 範本版本、樹結構與建立鍵                         | 目標節點與套用收據同交易；後續獨立                            | 無                                         |
| 登入者                  | 文件、候選、範本草稿          | ExtractPopplerText、extractObjectCandidates、prepareObjectTemplateDraft                                                                            | 工具查登入；庫內候選另核庫權                           | 大小、格式、候選驗證與人工確認                   | 轉換／模型在交易外；確認前不建物件                            | 回傳文字或草稿                             |
| 日誌作者／讀者          | Journal                       | createJournal、listJournals、getJournal                                                                                                            | 新稿查主庫權；歷史群組範圍另查 Group                   | 日誌不可變；保存當下物件與空間名稱               | 主庫寫權、快照與收據同交易                                    | 發表紀錄                                   |
| 本人                    | 打卡請求與班次                | exchangeAttendanceLaunch、preflightAttendancePunch、submitAttendancePunch                                                                          | 群組連結、本人與群組資格                               | 依班次判斷合法動作，必要定位；既有收據可重送     | 預檢不保留班次；送出核時間、狀態並保存結果                    | 成功的打卡事實／收據                       |
| 本人                    | 班次、工時與月份              | listAttendanceGroups、listAttendanceGroupPage、listAttendanceRecords、getAttendanceRecord、getAttendanceMonthlyReport、getAttendanceMonthlySummary | 本人紀錄                                               | 月摘要按完整月份計算                             | 查詢投影                                                      | 無                                         |
| 群組成員                | 群組出勤人數                  | getAttendanceDailyHeadcount                                                                                                                        | LINE 即時群組查驗                                      | 按台北工作日、依人去重                           | 外部查驗後讀取已記錄班次                                      | 無                                         |
| 申請人                  | 更正／補卡                    | proposeAttendanceCorrection、listAttendanceCorrections、getAttendanceCorrectionStatus、cancelAttendanceCorrection                                  | 本人申請與查閱、撤回                                   | 目標班次、申請類型、狀態                         | 建立待審，待審或過期可撤回                                    | 申請／決定紀錄                             |
| 獨立審核者              | 更正決定                      | listAttendanceReviewerGroups、getAttendanceCorrectionReview、approveAttendanceCorrection、rejectAttendanceCorrection                               | attendanceReviewers 配置；禁止自審                     | 待審可核准，過期仍可駁回                         | 交易重查班次與決定；核准套用更正                              | 審核稽核                                   |
| 本人                    | 假單                          | listOwnLeaveRequests、submitLeaveRequest                                                                                                           | 本人讀；登記另查連結與群組成員                         | 時段及理由有效                                   | 交易核連結與重送，保存登記                                    | 登記完成，無核准事件                       |
| 已驗簽私聊者            | Organization Invitation       | LINE 發邀／接受／撤銷                                                                                                                              | Owner 發邀、撤銷；接受者為本人                         | 依模式讀取資格、效期、Owner 世代及最近退出時間   | 兌換、成員與稽核同交易                                        | 提交後回覆                                 |
| 本人／組織 Owner        | Repository                    | createRepository                                                                                                                                   | 個人 Owner 須為本人，組織 Owner 須有管理資格           | 明示 Owner、名稱與獨立 ID                        | 建立資源與候選；相同建立意圖可重送                            | 提交後確認建立                             |
| 已登入群員／指定設定人  | 聊天室綁定申請                | setGroupBindingRequest                                                                                                                             | 兩者均驗當前 LINE 群員；核准另驗營運指定               | 種類、資源、指定版本及 24 小時效期               | 提出或核准，只記錄同意                                        | 私下交付申請編號，資源端另行提交           |
| 上層管理者／庫管理者    | Team、Repository 的 LINE 綁定 | setTeamLineBinding、setRepositoryLineBinding                                                                                                       | 各自資源管理權；連結還須當前聊天室資格與指定設定人     | 唯一性、目前綁定、重送檢查                       | 交易內建立或解除關係；離群後仍可解除                          | 變更結果／收據                             |
| 上層管理者／庫管理者    | 資源端綁定                    | getTeamLineBinding、getRepositoryLineBinding                                                                                                       | 各自資源管理權                                         | 以內部資源 ID 查詢                               | 唯讀                                                          | 私下顯示目前連結                           |
| 已登入群員              | 聊天室內的 Team 或 Repository | getGroupTeam、getGroupRepository                                                                                                                   | 當前聊天室資格及相應資源讀取資格                       | 各自按聊天室解析；無可見結果回覆 404             | 唯讀，無資格變更                                              | 僅本人可見的資源入口                       |
| 私聊使用者              | 個人資源導覽與建立對話        | LINE follow、我的工程、建立或取消組織／企業                                                                                                        | 工程清單逐庫授權，企業另須開通資格                     | follow 開啟選單；建立對話依既有流程驗證          | 追蹤不寫入業務資源                                            | 個人功能選單或對話結果                     |
| 已驗簽使用者／平台      | 群組觀察與庫綁定              | LINE 觀察、啟用／停用互動                                                                                                                          | 可信事件來源；觀察只記錄聊天室事實                     | 依事件水位拒絕較舊的加入與離群事件               | Team 與 Repository 觀察各自提交；資源建立及綁定依明確指令提交 | 外部入群／離群事實                         |
| 群聊／私聊使用者        | 出勤看板、歷史、導覽          | LINE 看板／漏下班／本人歷史／開表單                                                                                                                | 依對話範圍及本人                                       | 群內只顯示允許的彙總；開表單後再次驗資格         | 讀取或發短效入口                                              | 回覆卡片                                   |
| 群聊使用者／平台        | 訊息、摘要工作                | LINE 收集／收回／要求摘要                                                                                                                          | 已驗簽群組事件                                         | 收回優先、防止舊訊息復活；摘要命令依事件 ID 去重 | 訊息或 tombstone；先存工作再排程                              | 收回是外部事實；排程為命令                 |
| 工作身分                | Summary Job                   | runSummary、輪巡重試                                                                                                                               | worker 驗證服務身分；輪巡限本頻道                      | 租約、版本、來源有效期                           | Claim、保存結果、Push 分段；外部傳送可重試                    | 完成／過期及外部推送                       |
| 群聊使用者              | Weather                       | LINE 分享位置查預報                                                                                                                                | 已驗簽群組位置事件                                     | 取有效時段與可接受距離                           | 外部預報查詢，不保存位置                                      | 回覆預報                                   |
| 瀏覽器訪客              | 定位樣本                      | validateLocation                                                                                                                                   | 公開診斷                                               | 格式、來源防護、大小限制                         | 單次驗證，不保存                                              | 無                                         |

Team 成員管理者透過 listTeamMembers 讀取正式資格與版本，setTeamMember 依 Team 管理權、目標角色及上層世代授予或撤銷資格。交易寫入關係與請求收據，拒絕過時版本。[成員異動](../../backend/internal/business/membership/application/team_members.go)

同一意圖可由不同介面觸發。私聊建立企業／組織沿開通流程；「物件範本」及「我的工程」提供導覽。按鈕出現不代表伺服器已授權。登錄檔中的 issue.comments、issue.types、discussion.categories 等鍵須回查根契約才可認定有獨立操作。

Identity、Enterprise、Organization、Membership 與 Team 的逐操作模式、狀態及結果見[資格治理矩陣](membership_governance.md)。
