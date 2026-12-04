---
status: design_complete
owner: 各業務領域維護者
---

# GitHub 產品模型對齊與第二階段開發清單

本清單追蹤產品討論「分支 · 列出GitHub問題」原編號 1–57。讀每列先看現況，再點入領域文件的決策與操作契約，最後用本列情境判定可否交付。編號是討論序號，並非 GitHub issue number。第二階段處理進度見下方檢查點。現行七要素矩陣仍記錄已接線的行為。[現行能力](business_capability_model.md) · [API、入口與呼叫端](../../../api/contract/capabilities.json) · [授權驗收清冊](../../workflows/authorization_acceptance.md)

## 基準與設計證據

原始問題以 `4c5ed830` 檢視。工作期間，`work` 納入排程交付與候選 revision 隔離。最終實作基準為 `9746ad8f58e09886ded188109a17fb1fa94fee33`。兩版差異更新了內部 delivery 入口、服務身分、背景處理與發布流程，未新增這 57 項的公開操作。第二階段若接上自動化，執行器同時須符合該服務身分與業務 scope 的限制。[現行交付架構](../../architecture/execution.md) · [授權操作清冊](../../workflows/authorization_acceptance.md)

在新提交上重新核對 Repomix 原始碼清單與 XML 校驗和（762 檔），以及 Graphify 的 645 個輸入雜湊（8,301 個節點、23,098 條邊）。納入兩份清單的實作檔均與當時工作樹相符。設計文件以工作樹本文為準。Graphify 的 bootstrap 呼叫邊用於定位；gopls 解析 Store.CanContribute、Project.CanEdit、policy.CanReview，並追到 Project HTTP、application 與 Firestore 的 CanEdit 呼叫端。上述證據用來核對現況。各列的目標行為另須取得第二階段驗收證據。

| 原判斷需要修正之處                 | 現行證據與設計後果                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| ---------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 庫 Admin 即可管理協作者            | 現行由 formalOwner 驗權。目標採組織庫 Admin 管存取、正式 Owner 管歸屬，外部人員先接受邀請。[Firestore 協作治理](../../../backend/internal/business/repository/internal/adapter/firestore/collaboration_governance.go) · [HTTP 與交易測試](../../../backend/internal/bootstrap/repository_collaboration_test.go)                                                                                                                                    |
| 專案只對應一個庫                   | entity 有 LinkedRepositoryIDs，引用保有來源庫；CanEdit 仍比對建立者。多庫已有可回歸的行為，授權模型仍需擴充。[Project 實體](../../../backend/internal/business/project/internal/domain/entity/project.go) · [引用測試](../../../backend/internal/business/project/internal/adapter/firestore/references_test.go)                                                                                                                                   |
| 建企業、補正審核及日誌需要另建流程 | 已有企業資格與開通 UI、獨立審核者與審核頁、儀表板唯讀圖表和轉往日誌撰寫的連結。保留可用流程並驗證直接網址與撤權。[企業入口](../../../frontend/miniapp/src/business/enterprise/Enterprise.tsx) · [審核規則](../../../backend/internal/business/attendance/internal/domain/policy/review.go) · [日誌頁面分支](../../../frontend/miniapp/src/business/journal/Workspace.tsx)                                                                          |
| 契約或圖中有名稱即表示功能已開放   | operation 清冊中 Issue 僅四個操作，Discussion 有留言；Search 用例僅接受 repository，Topic 分類為提案。按入口、用例、來源、消費端四者核對。[Issue 契約](../../../api/contract/issue/issues.yaml) · [Search](../../../backend/internal/business/search/search_test.go) · [Topic](../topic.md)                                                                                                                                                        |
| GitHub 的公開行為等於本產品現況    | 讀取 GitHub 公開 REST 的 github/docs Repository、Issues 與 Labels，觀察到 public 庫、issue 編號與狀態、庫內標籤，Wiki 可獨立停用。另從官方文件核對 base permission 排除外部協作者、父隊存取、移轉後分類對應、watch 訂閱與 star 收藏等規則。每項決策的領域章節連至對應文件；補正審核使用本產品來源。未操作外部帳號權限或修改 GitHub 資源。[公開庫](https://api.github.com/repos/github/docs) · [外部模型對照](../../references/github_resources.md) |

### 審查依據與證據界線

底層產品程式以 `9746ad8f` 核對。共用工作樹同時有獨立的工具與維運文件變更；最終驗收在暫存 checkout 固定該提交，覆蓋本次 docs/design，重建 Repomix 及 Graphify。逐檔比對 XML、圖譜輸入雜湊、交付文件與目前的 API、Go、前端原始碼。此基準允許下一位開發者以同一提交及同一份設計重現結果。以 gopls 定位 Store.repositoryRole，在 Firestore 交易與角色矩陣核對「已實作」欄；新規則均列在 D01–D57 的領域段落。每項標示直接對齊、等價轉譯、合理調整或不適用，以及採用條件。26 份決策文件的 59 個相異 GitHub Docs 參照經 HTTP 驗證可達；行為判讀另依固定版本的文件內容與外部讀取觀察。現行驗收測試鎖定舊行為；遇到有意變更，以對應目標及相容閘門設計新的行為驗收。

GitHub 基準選用 GitHub.com 與 Enterprise Cloud 的官方產品文件，固定 `github/docs@25e3666845c5e8b5958c3cce76acc0d72e48bd6c`。實際以未帶登入憑證的 GET 讀取 github/docs 庫、Issues 與 assignees 清單，均回 200；庫為 public、未封存，Issue 回傳 assignees 集合。這組觀察只驗證公開讀取與回應形狀。internal、Owner 異動、刪除還原與留存政策以官方規格比對，未更動外部庫或讀取正式企業稽核。[固定版官方文件](https://github.com/github/docs/tree/25e3666845c5e8b5958c3cce76acc0d72e48bd6c/content) · [逐動作角色表](https://github.com/github/docs/blob/25e3666845c5e8b5958c3cce76acc0d72e48bd6c/data/tables/repository-roles.yml) · [Issue 類型及階層上限](https://github.com/github/docs/blob/25e3666845c5e8b5958c3cce76acc0d72e48bd6c/data/variables/projects.yml) · [公開 API](https://api.github.com/repos/github/docs/issues?per_page=1)

| 交叉審查情境                                                             | 目標結果與失敗判準                                                                                                           |
| ------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------- |
| public 庫的匿名訪客開 Issue、Wiki、出勤和地址頁，再由 Owner 切為 private | 可讀啟用的協作內容，無法取得出勤或位置。匿名寫入被拒。切換後舊 URL、歷史、搜尋、計數、片段、公開快取均不可繼續提供受限內容。 |
| 同企業 A 組織成員查看 B 組織 internal 庫，然後退出 A                     | 退出前可讀，退出後除獨立 grant 以外一律拒絕。僅有企業管理職或 B 的另一個單庫邀請不能取得此庫讀權。                           |
| A、B 是僅有的兩位組織 Owner，同版相互降級；另一人開舊移轉表單            | 只一筆成功，有效 Owner 至少一人，未改 CreatorID。舊命令依版本拒絕，不能刪除剩餘集合。                                        |
| 已有十位負責人時同時新增兩位                                             | 兩個命令都超出上限，均不更新集合。移除一位後，兩個依同一版次競爭的新增至多一個成功。                                         |
| 刪除後於 restoreUntil 之前及恰好截止各提交還原，另有舊清除重送           | 前者可恢復同 ID、原號碼與內容；後者拒絕。舊世代工作不能刪除新還原資源。保全只中止實體清除，不能讓使用者回復已過期內容。      |
| 專案公開，但引用 private Issue；使用者由有權變無權                       | 公開專案仍可開啟。來源標題、詳情、項目統計及反向連結不揭露來源；另一個 public 來源仍可見。                                   |

## 子域、所有權與契約

治理子域由 Identity 供應可信人員識別，Enterprise／Organization 定義各自治理範圍，Membership 持有資格、邀請與世代，Team 持有階層。Repository 持有庫歸屬與庫授權，Project 持有自己的 grant；Authorization 定義可重用的角色到動作決策。Team 頁呈現庫關係，寫入一律由 Repository 處理（D07）。問題類型字典與指派歸 Issue，個人與組織分別提供 Owner 資格（D31）。[資源模型](resource_model.md) · [授權設計](../authorization.md)

工作管理子域沿用 Issue、Discussion、Label、Milestone、Wiki、Project 各聚合；庫是作用域，庫內內容由各來源持有。搜尋與協作使用來源的公開讀取埠、修訂或事件。通知保存收件狀態，Audit 保存治理追溯，Change 表達內容差異，Feed 與 Shell 組合投影。Journal、Attendance、Object、Summary、Weather、Integration 依既有入口與資料所有權運作；涉及引用、通知或授權時只使用其明示契約。首頁、設定、統計與儀表板不另建上下文。

領域章節中的 R 代表一個庫，I 代表該庫的一項 Issue，P 代表 Owner 路徑內的一個 Project，org、team、enterprise、resource、target 皆指已定位的具型別資源。新增路徑只描述第二階段操作形狀，既有操作按 OpenAPI 執行。Go 應用層在使用端宣告最小介面，由 bootstrap 注入提供者。跨聚合命令需要共同提交時，提供者以同一交易查資格、資源版本或寫入自己的資料；HTTP 與 LINE adapter 都不能直接讀另一領域的內部集合。

**授權及交互時序。** Session／LINE 解析 Actor → 載入真實歸屬、有效關係及版本 → 來源核對 action、狀態及限制 → 同交易提交變更、必要的收據及待交付事實 → 回傳新版本或可解析位置 → 畫面重讀。客戶端的 owner、team、角色與 allowedActions 都不能作為授權依據。候選、游標、號碼、別名及歷史收據都須重驗當前身分。401 提示登入，遮蔽資源回 404；有資格看但資料過期回 409，保留輸入並重載。驗證錯誤不寫入，未知提交結果以原 key、原 payload 重試，已失去資格者不能讀回歷史結果。

**事件及一致性。** 會產生跨域效果的提交提供 channel、scope、resourceType、resourceId、sourceVersion、eventId、occurredAt、actor 與必要的因果識別。來源擁有事件語意；投影以訂閱者與 eventId 去重，以來源版本淘汰過時資料。失敗保留待處理水位，可從權威事實重建；候選索引延遲不得延長讀權。治理稽核、使用者通知、時間軸與自動化分別確認消費結果。事件來源與消費端由各列明列，無須新增通用事件服務。

## 開發與驗收清單

各列的優先級已覆核。P0 固定所有權、可見性與授權判定；P1 完成管理與核心工作；P2 組合資訊；P3 擴充治理及社交。D03 的介紹曝光、D12 的進階生命週期與 D14 的導覽移至 P1，因為現行私有名單、啟用庫及 Shell 已可支撐 P0。D13 的穩定定位及 D15 的治理事實仍為 P0。驗收欄是第二階段必須觀察的結果。檢查點未列項目為「待開發驗收」，已有能力優先執行回歸。

### P0

| 編號與項目       | 責任與設計決策                                  | 現行實作／缺口                                                                                   | 前置項        | 開發驗收條件                                                                                                                        |
| ---------------- | ----------------------------------------------- | ------------------------------------------------------------------------------------------------ | ------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| D01 儲存庫所有權 | [repository 決策](../repository.md#d01)         | User／Organization 歸屬、穩定庫 ID、必要 slug 與正式名稱索引已接線。                             | 無            | 省略 slug 拒絕且零寫入。同 Owner 同 slug 並發僅一筆成功。異 Owner 同 slug 可並存，換聊天室不改歸屬。                                |
| D02 組織擁有者   | [organization 決策](../organization.md#d02)     | 正常治理與失效保護已接線。例外權屬復原等待外部信任來源。                                         | 無            | 兩位 Owner 同時降級對方至多一方成功。降級不移除成員資格。最後一位失效後凍結治理，獨立資源授權照常重驗。                             |
| D04 儲存庫可見性 | [repository 決策](../repository.md#d04)         | 三態可見性、五個協作領域、公開署名規則與企業關聯世代已接線。跨入口回歸見最新檢查點。             | D01、D02      | 匿名可讀 public 的 Issue，無法讀同庫出勤或群聊。internal 允許同企業另一組織的成員，拒絕只有外部資格者；撤權後清單與舊網址同步生效。 |
| D05 組織基礎權限 | [authorization 決策](../authorization.md#d05)   | 已接通組織基礎角色與直接授權的動作聯集。團隊來源隨 D06、D07 驗收。                               | D01、D02      | 一般成員因 read 得讀取，外部人仍被拒；移除基礎權後獨立 Write 授權仍有效，private 庫僅有 Moderate 時不獲討論參與權。                 |
| D06 團隊階層     | [team 決策](../team.md#d06)                     | 同組織父子關係、祖先查詢與 D07 繼承庫權已接線及驗證。                                            | D02           | 把上級移到孫隊下遭拒；移出子樹後重讀父隊庫立即失權，仍可用自己的直接授權。                                                          |
| D07 團隊儲存庫   | [repository 決策](../repository.md#d07)         | 已接通直接與繼承庫權、管理介面及交易收據。                                                       | D05、D06      | 同隊可有兩庫不同角色；移除父隊 grant 不刪子隊直接 grant；跨組織、個人庫拒絕建立此關係。                                             |
| D08 外部協作者   | [repository 決策](../repository.md#d08)         | 外部名單由組織會員與當前直接 grant 推導。具名庫邀請於接受交易建立 grant，管理授權待完整驗收。    | D02、D05、D11 | 外部人收到 A 庫邀請仍無讀權，接受後可讀 A 的私有內容但不能讀 B，取消邀請與接受並發只一個終態。                                      |
| D09 專案權限     | [project 決策](../project.md#d09)               | 來源撤權遮蔽及專案列表、詳情與項目狀態授權已有本機證據。[驗收](../project.md#驗收案例與待決事項) | D02、D04、D06 | 專案 admin 無來源權看不到標題也不能送件；建立者退出後，組織 Owner 可維護，歷史 CreatorID 不變。                                     |
| D10 多儲存庫專案 | [project 決策](../project.md#d10)               | 已具 linkedRepositoryIDs、逐筆來源及獨立撤權，主要為回歸。                                       | D01           | 同一專案引用 A/B 同號 Issue 可區分，撤 A 權後仍可查 B；複製後沒有原連結及引用。                                                     |
| D11 成員邀請     | [membership 決策](../membership.md#d11)         | 具名七日邀請已接入 LINE 與 MINI App；接受、拒絕、撤銷、期限及簽發者資格由 Membership 核對。      | D02           | 取消與兌換競爭只有一種終態；過期、舊世代、離開前簽發的邀請無法重開權；回應遺失不重複加人。                                          |
| D13 資源網址     | [Application Shell 決策](resource_model.md#d13) | 共用資源編號與 ID 已有，頁面仍有 query 導覽。                                                    | D01           | 改名後有權者從 LINE 舊連結抵同一 Issue；無權者得相同不存在畫面，不獲新位置；跨庫同號不混淆。                                        |
| D15 稽核日誌     | [audit_log 決策](../audit_log.md#d15)           | 已接組織／企業 Owner 查詢 API 與介面。受控匯出、保全及實體保存待驗。                             | D02           | 驗 180 日查詢界線、重送去重、scope 變更、保全期及清除恢復水位。拒絕不能成為成功改動，匯出不可繞過當前讀權。                         |

### P1

| 編號與項目         | 責任與設計決策                                  | 現行實作／缺口                                                                     | 前置項                                      | 開發驗收條件                                                                                                                 |
| ------------------ | ----------------------------------------------- | ---------------------------------------------------------------------------------- | ------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------- |
| D03 組織可見性     | [organization 決策](../organization.md#d03)     | 已有成員名單與目前組織情境，缺對外組織介紹及個人公開資格選擇。                     | D02                                         | 開放簡介後第三人可讀名稱，無法讀管理名單；本人撤回列名後續頁與直連均隱藏。                                                   |
| D12 儲存庫生命週期 | [repository 決策](../repository.md#d12)         | 改名與歷史別名已驗證，封存及解除封存已接線。刪除及還原已有本機驗收，移轉仍待完成。 | D01、D02、D04、D07、D08、D13、D15           | 不必先封存即可刪除。還原截止前可回復原 ID，截止時拒絕；移轉保留合規直接授權，舊組織基礎權、團隊與 LINE 綁定不隨行。          |
| D14 全域導覽       | [Application Shell 決策](resource_model.md#d14) | 已有 Shell、側欄與多頁入口，部分組織／庫情境依查詢參數。                           | D13                                         | 由搜尋進庫再返回保留原篩選；A 組織的慢回應不出現在 B，直接輸入管理網址仍須驗權。                                             |
| D16 組織建立       | [organization 決策](../organization.md#d16)     | 已有 createOrganization 與私聊入口，MINI App 需要可發現的建立流程。                | D02、D14                                    | 中斷後以原操作身份恢復同一組織；建庫前先能看到自己是 Owner；選取失敗仍能重開已建組織。                                       |
| D17 企業建立       | [enterprise 決策](../enterprise.md#d17)         | 已有 Enterprise 表單、createEnterprise 與 entitlement，不重造開通。                | D14                                         | 同一資格重送只產生一個企業；失去資格時 API 拒絕，UI 顯示原因並保留輸入。                                                     |
| D18 團隊建立       | [team 決策](../team.md#d18)                     | 已有從上層啟用及設定管理者；需補與 LINE 觀察可分離的組織入口。                     | D06、D14                                    | 不綁群也可建團隊；綁定失敗不再建一隊；普通成員及他組操作者不得建隊。                                                         |
| D19 組織設定       | [organization 決策](../organization.md#d19)     | 已有 People 與 Owner 移轉，缺組織介紹、基礎權限及公開範圍的完整設定。              | D03、D05、D11                               | 兩位管理者同版修改不互相覆蓋；更改個人目前組織不改任何組織屬性。                                                             |
| D20 企業設定       | [enterprise 決策](../enterprise.md#d20)         | 已有企業成員角色與旗下組織連結，缺集中政策設定。                                   | D02、D04、D15、D17                          | 收緊政策後舊公開連結立即受限，重新允許不自行擴權；Manager 不能降低上限。只有具同企業有效組織資格者取得 internal 讀權。       |
| D21 團隊設定       | [team 決策](../team.md#d21)                     | 已有成員、管理上層和 LINE 綁定操作；缺階層與授權來源呈現。                         | D06、D07、D18                               | Maintainer 可管一般成員，不能從設定提升自身庫權；只繼承的庫清楚標示來源且不能在子隊撤除。                                    |
| D22 儲存庫設定     | [repository 決策](../repository.md#d22)         | 已有地址、綁定及協作者；缺一般資料、曝光、功能開關與危險操作整合。                 | D04、D07、D08、D12                          | 有 Maintain 的外部人可改地址、簡介與 Wiki 開關，不能移轉庫；關閉 Wiki 後舊編輯拒絕，復開原歷史可查。                         |
| D23 專案設定       | [project 決策](../project.md#d23)               | 已有欄位、檢視及跨 Owner 複製；缺結案、重開與刪除生命週期。                        | D09、D10                                    | 已結案可重開；有送件證據拒刪，其餘經確認可永久刪且不刪來源；副本的欄位與權限獨立。                                           |
| D24 個人檔案       | [identity 決策](../identity.md#d24)             | 已接通唯一 handle、歷史名稱、可撤回的檔案投影與顯示設定。                          | D13                                         | 同名可藉 handle 區分；大小寫重名拒絕，撤回後直連、搜尋均隱藏；不回 LINE subject。                                            |
| D25 帳戶設定       | [identity 決策](../identity.md#d25)             | 本人偏好已接入 API 與畫面，時區與語系設定已驗證帳戶隔離及版本衝突。                | D24                                         | 偽造 userId 無法改他人偏好；改時區只改顯示，不挪動原出勤瞬間；版本衝突保留表單。                                             |
| D26 首頁           | [Application Shell 決策](resource_model.md#d26) | 已有 HomeView 與多種資源入口，缺一致的個人工作總覽。                               | D14                                         | 新帳號顯示可執行的首步；庫撤權後從最近項目消失；一個來源逾時仍可進入其他資源。                                               |
| D27 儀表板         | [Application Shell 決策](resource_model.md#d27) | dashboard 呼叫 JournalWorkspace 的查詢圖表分支，撰寫由 onCloseComposer 分支啟動。  | D14                                         | 在 dashboard 檢視、切日及續頁不發 createJournal；只有使用者進入撰寫並提交才產生一筆日誌。                                    |
| D28 出勤補正審核   | [attendance 決策](../attendance.md#d28)         | 已有 review 頁與群組獨立審核者決策，需明確操作名稱及回歸。                         | D14                                         | 本人或錯群不能核准；同核准重送一次生效，相反決定被拒；請假登記不進補正佇列。                                                 |
| D29 問題留言       | [issue 決策](../issue.md#d29)                   | 已接入留言建立、重送與列表作為 D30 資格來源。編輯、撤回與主管處置待驗收。          | D05、D12、D13                               | 同鍵重送一則；其他作者不能改正文，撤回後歷史檢視也遮蔽正文；封存庫拒寫。                                                     |
| D30 多人指派       | [issue 決策](../issue.md#d30)                   | Issue 採單一 assigneeIds 集合；新增對象的資格與版本在同一交易核對。                | D05、D29                                    | 本人、合資格留言者、Write 與具 Read 組織成員可入選，第十一位或無當前讀權則全拒。以單一集合儲存和更新，越權及版本衝突零寫入。 |
| D31 問題類型       | [issue 決策](../issue.md#d31)                   | 已有 issue.types 骨架，無個人／組織字典及指派操作。                                | D02、D05                                    | 個人、兩個組織可有同名不同 ID；停用使目前指派隱藏，復啟恢復，刪除後同名重建不復活。                                          |
| D32 子問題         | [issue 決策](../issue.md#d32)                   | 目前狀態與分類沒有父子結構。                                                       | D05、D13                                    | A→B 與 B→A 同時送出至多一筆成功；移除子項即更新分母，無子項顯示尚無事項。                                                    |
| D33 問題依賴       | [issue 決策](../issue.md#d33)                   | 目前沒有阻塞關係。                                                                 | D05、D13                                    | 兩端各顯示同一關係；反向成環遭拒，移除一端後兩視圖均消失，結案不自動關閉對方。                                               |
| D34 跨庫移轉       | [issue 決策](../issue.md#d34)                   | 現行 Issue 由庫內 ID／編號定位，缺移轉命令與舊址解析。                             | D12、D29、D30、D31、D32、D33、D35、D36、D10 | 禁止 private Issue 移到 public。合規移轉換本庫號碼，舊連結依目的權重驗；同時提交僅一個有效位置。                             |
| D35 標籤           | [label 決策](../label.md#d35)                   | 已有建立與改名；描述、色碼、退役與組織預設仍缺。                                   | D01、D02                                    | 初始化重試不覆蓋人工標籤；刪除後兩種來源的當前指派消失，歷史保留，重建同名不自動重新指派。                                   |
| D36 里程碑         | [milestone 決策](../milestone.md#d36)           | 已實作 open／完成／重開、Issue 指派與進度，保留既有語意。                          | D01                                         | Issue 移出後分母下降；一件已關閉與一件已開啟顯示一半；零件顯示尚無事項。                                                     |
| D37 討論分類       | [discussion 決策](../discussion.md#d37)         | discussion.categories 為骨架；現有分類可指派 Label。                               | D05                                         | 跨庫分類遭拒；改名保留主題，退役過程新建主題不落入舊分類；標籤仍可並用。                                                     |
| D38 討論形式       | [discussion 決策](../discussion.md#d38)         | 現有主題與留言，缺公告、問答與投票規則。                                           | D37                                         | 公告一般讀者可依既有規則留言但不能發文；跨題留言不能標答案；重送投票不重計、截止後拒改。                                     |

### P2

| 編號與項目       | 責任與設計決策                                | 現行實作／缺口                                                                   | 前置項                  | 開發驗收條件                                                                               |
| ---------------- | --------------------------------------------- | -------------------------------------------------------------------------------- | ----------------------- | ------------------------------------------------------------------------------------------ |
| D39 全站搜尋     | [search 決策](../search.md#d39)               | 現行 Explore 只接 Repository 名稱來源。                                          | D03、D04、D24、D40、D41 | 同詞跨類游標拒絕；隱藏帳號不出現在名稱建議、數量或結果，來源失敗顯示重試。                 |
| D40 儲存庫內搜尋 | [search 決策](../search.md#d40)               | 查詢骨架尚未提供同庫 Issue、Discussion 與 Wiki 內容。                            | D05、D13、D29、D38      | A 庫游標不能查 B；撤權後續頁無內容與片段；同號從結果開啟正確類型與庫。                     |
| D41 主題         | [topic 決策](../topic.md#d41)                 | 待接上儲存、API 與使用者入口。                                                   | D04、D05                | 重送增加一次，移除只影響一庫；私人庫不出現在公開主題清單及數量，有讀權者可依主題搜尋該庫。 |
| D42 探索         | [explore 決策](../explore.md#d42)             | 已有名稱分頁，缺主題瀏覽與撤回後整合驗證。                                       | D39、D41                | 兩庫同名仍可辨認 Owner；撤回後重新搜尋、主題、舊連結一致遮蔽；空頁有游標仍可繼續。         |
| D43 資源時間軸   | [collaboration 決策](../collaboration.md#d43) | 來源有個別歷史及討論留言，缺資源時間軸。                                         | D29、D44                | 相同事件重送只列一次；同時間兩筆不漏頁；讀者只可見自己仍有權的另一端內容。                 |
| D44 變更紀錄     | [change 決策](../change.md#d44)               | Issue 與 Wiki 差異 API 已通過本機 Emulator 與 Race 測試，完整驗收待完成。        | D13                     | 重開 Issue 顯示狀態及原因前後值；跨資源版本拒絕，已遮蔽的文字不從差異重現。                |
| D45 跨資源引用   | [collaboration 決策](../collaboration.md#d45) | Project typed reference 已有，正文引用及反向查詢待接。                           | D13、D43                | 刪除引用文字後反向連結消失；私庫指向公開資源時，未授權讀者在公開端看不到來源。             |
| D46 提及         | [collaboration 決策](../collaboration.md#d46) | 缺 handle、Team mention 解析與通知事實。                                         | D18、D24、D29           | 同人重複出現只觸發一次；未知名稱保留文字，撤權時不交付標題；團隊提及不能授權讀取。         |
| D47 訂閱         | [notification 決策](../notification.md#d47)   | 已有特定渠道交付，尚無本人 Watch 偏好。                                          | D05、D13                | 取消 watching 不取消收藏；mute 後不生成該串通知，舊可讀權消失時也不投遞。                  |
| D48 通知中心     | [notification 決策](../notification.md#d48)   | 缺跨資源收件匣及已讀狀態。                                                       | D46、D47                | 訂閱與被提及同時命中只一筆，跨帳號改已讀遭拒；渠道失敗不回滾收件匣或來源提交。             |
| D49 活動動態     | [activity_feed 決策](../activity_feed.md#d49) | feed 頁有日誌工作牆，跨資源讀取仍為提案。                                        | D43、D47                | 兩人看同一期間得到各自可見集合；分頁中途撤權不顯示舊標題，讀動態不更改通知已讀。           |
| D50 洞察         | [repository 決策](../repository.md#d50)       | 現有 statistics 與總覽，openIssues 與 inProgressIssues、初始來源專案屬現行欄位。 | D09、D10、D36           | 兩筆已開啟 Issue 合計二；同專案多筆引用只算一，隱藏專案不洩漏。                            |
| D51 知識庫       | [wiki 決策](../wiki.md#d51)                   | 已有頁面、改名、修訂歷史與並發保護，缺還原命令。                                 | D05、D13、D22           | 還原版本 1 產生較新的修訂，版本 2 仍可讀；並發修改時提示衝突並保留草稿。                   |

### P3

| 編號與項目     | 責任與設計決策                                | 現行實作／缺口                                         | 前置項        | 開發驗收條件                                                                                     |
| -------------- | --------------------------------------------- | ------------------------------------------------------ | ------------- | ------------------------------------------------------------------------------------------------ |
| D52 規則集     | [ruleset 決策](../ruleset.md#d52)             | 現有領域政策，無可配置規則集。                         | D05、D15      | 已無寫權者即使規則通過仍拒；換版競爭重驗；停用後回復來源原規則，稽核可追到修訂。                 |
| D53 工作流程   | [workflow 決策](../workflow.md#d53)           | 已有特定背景工作，尚無使用者配置的工作流程。           | D15、D43、D52 | 相同事件及規則版本至多一次業務效果；永久拒絕終止，暫時故障可原鍵重試；同一因果鏈不能反覆自觸發。 |
| D54 專案自動化 | [project 決策](../project.md#d54)             | 來源狀態及專案欄位已有，無規則自動更新。               | D09、D10、D53 | 重送事件不重複更新；來源脫鉤、欄位已刪或人工較新版本均略過並記原因；不回寫 Issue。               |
| D55 收藏       | [social 決策](../social.md#d55)               | 尚無 Star 關係；原提案的庫關注用例需區分收藏與 Watch。 | D04、D13      | 收藏與取消重送結果一致，收藏不開啟通知；撤權後清單與數字均排除此庫。                             |
| D56 追蹤       | [social 決策](../social.md#d56)               | 尚無帳號間 Follow 關係。                               | D24、D49      | 不能追蹤自己；單向關係不自動互追；撤回公開檔案後無法從動態推得私有庫活動。                       |
| D57 互動回應   | [collaboration 決策](../collaboration.md#d57) | Issue、Discussion 及留言尚無 reaction 集合。           | D29、D38      | 兩次按同一表情只計一人；可移除自己的反應不能移除他人；刪除留言或撤庫權時不顯示反應名單。         |

## 第二階段交付順序

同列按箭頭先後，每組內仍以逐項前置欄為準。平行工作各自有一條可驗證的真實操作路徑。

| 批次與結果            | 工作次序                                                                         | 離開批次的證據                                                                                                           |
| --------------------- | -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------ |
| P0 治理與定位         | D01、D02 → D04、D05、D06、D10、D11、D13、D15 → D07、D08、D09                     | 兩個企業、兩個組織、個人與組織庫、父子隊、外部人、失效成員各用同一網址與不同入口操作；拒絕無寫入，合法治理有可追溯收據。 |
| P1 資源與入口         | D03、D12、D14、D23、D24 → D16、D17、D18、D19、D22、D25、D26、D27、D28 → D20、D21 | 從列表建立到設定再重開、舊網址、權限撤回與晚回應均在 UI 驗證；生命週期覆蓋保存失敗後重試。                               |
| P1 庫內工作           | D29、D31、D32、D33、D35、D36、D37 → D30、D38 → D34                               | 用兩庫同號案例證明指派、分類與留言不串庫；移轉競爭時僅有一個現行位置。D29 同時等待上一批 D12。                           |
| P2 發現與知識         | D40、D41、D50、D51 → D39 → D42                                                   | 搜尋、計數、直連、修訂及舊游標都用同一組撤權資料重驗。                                                                   |
| P2 記錄與協作         | D44、D46、D47 → D43、D48 → D45、D49                                              | 同一事件重送並打亂順序，時間軸、反向引用、收件匣與動態各保有正確筆數及可見性。                                           |
| P3 治理、自動化、社交 | D52、D55、D56、D57 → D53 → D54                                                   | 以停用規則、撤銷委派及重送測一次業務效果；驗證收藏、訂閱、追蹤與回應互不授權。                                           |

每批先更新受影響的公開契約及操作範例，再接 domain／application、adapter、bootstrap、MINI App。測試包含 Go 的政策與聚合、Firestore Emulator 交易競爭及收據、HTTP 直接呼叫、前端載入／衝突／舊狀態和跨入口旅程。已有能力若符合本列案例就交付回歸證據，毋須另建端點。逐項記錄實作 SHA、測試名稱與結果、API 回應、儲存後讀回及 UI 結果；把現行 operationId 連回授權清冊。新增設計測例和既有測試檔都不能充當已通過的執行結果。

## 第二階段檢查點

開工時的 HEAD 為 `56aa4b271e18730a8c86496fa089f2fe1b5e806a`，工作樹已有第一階段設計及工具、維運與測試變更。核對後工作目錄的分支切換至 `main`，基準改記為 `cbf7f5a3162c6fe946fbf1877681b45429a81dd9`。中間三筆提交收錄了工程規範、第一階段設計與部署文件。D01 和 D10 的產品程式與契約在這兩版基準之間相同。實作證據指向本次工作樹，尚無實作提交 SHA。

| 比對範圍         | 後續開發使用的參考實作與現行約束                                                                                                                                                                                                                                                                                                                                                                                                                                                                    |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 邊界、命名與組裝 | Repository、Project、Organization 等模組使用 `internal/domain` 表達實體和不變量，`internal/application` 定義用例與使用端埠，`internal/adapter` 處理儲存與傳輸。`composition` 輸出具名能力，bootstrap 注入跨域讀取。Repository 的 Address 值物件及版本化地址寫入是單域規則與交易的參考。[邊界](../../architecture/boundaries.md) · [Repository 實體](../../../backend/internal/business/repository/internal/domain/entity/repository.go) · [組裝](../../../backend/internal/bootstrap/repository.go) |
| ID、路徑與契約   | 庫使用不透明 ID，Issue 與 Discussion 的號碼在庫作用域內共用。Project 的型別化 Owner 路徑用於對照。公開方法、Operation ID、產物、消費端與錯誤由 OpenAPI 及能力清冊核對。D01 保留現行 PUT 的 ID 重送行為，另以 owner namespace 提供查詢。[能力清冊](../../../api/contract/capabilities.json) · [API 規範](../../standards/api.md)                                                                                                                                                                     |
| 授權、資料與交易 | Repository 交易讀取現行角色，候選索引再逐筆驗權。Project 群組來源用來源擁有者提供的唯讀埠同交易核對，不以連結授權。Membership 管資格，Organization 管現行 Owner 狀態。D02 以 Organization 的現行集合及會員、帳戶資格計算有效 Owner。[持久化](../../architecture/persistence.md) · [授權清冊](../../workflows/authorization_acceptance.md)                                                                                                                                                           |
| 錯誤與觀測       | HTTP adapter 統一產生錯誤碼、訊息與重試提示，服務端錯誤只記錄允許的追蹤欄位。權限拒絕查驗狀態與副作用。[錯誤轉譯](../../../backend/internal/transport/http/json.go) · [可觀測性](../../operations/observability.md)                                                                                                                                                                                                                                                                                 |
| 前端及驗證       | Pages Router 與既有 Shell 持有頁面和導覽。使用 Session 與產生的 client 取得資料，共用 ResourceAction 保留未確認的命令。以 Firestore Emulator、HTTP 授權矩陣與 MINI App 元件旅程查結果，不透過畫面控制代替授權。[前端架構](../../architecture/frontend.md) · [測試規範](../../standards/testing.md) · [CI](../../../.github/workflows/check.yml)                                                                                                                                                     |

初始 Repomix 765 筆來源中 13 筆已變更，Graphify 647 筆來源中 6 筆已變更。D01 的 Repository 資料來源雜湊一致；D10 另以 Project 原始碼、公開契約和實際 HTTP 路徑核對。gopls 用於追蹤建庫埠、儲存與組裝。修改前 `pnpm api:check`、`pnpm docs:check`、P0 相關 Go 套件，及 Emulator 的 Repository 與 Project 來源選定用例通過。驗收基線依 [驗證流程](../../workflows/verification.md) 重跑。

| 決策     | 實作狀態與可重現證據                                                                                                                                                                                                                                                                            | 相容與待驗證                                                                                                  |
| -------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------- |
| D01      | 必要 slug 與正式索引。Repository 同交易寫庫、建立紀錄、候選索引及名稱占用，HTTP 解析重驗目前讀權。[HTTP 驗收](../../../backend/internal/bootstrap/repository_test.go)                                                                                                                           | 正式環境需通過目標 Schema 和真實 LINE 裝置驗收。                                                              |
| D10      | 既有功能通過回歸。Emulator 的 `TestProjectSourceAuthorizationMatrix/independent_repository_sources` 驗證 A／B 同號 Issue、撤 A 後仍能讀 B、複製只帶設定且無來源連結或引用。[Project](../project.md#d10) · [HTTP 驗收](../../../backend/internal/bootstrap/project_source_authorization_test.go) | D09 的公開專案須另驗來源身分及統計遮蔽。D10 的證據涵蓋現行專案用例。                                          |
| D02      | 正常治理與失效保護採唯一 Owner 集合。Organization 提供有效 Owner 及 revision，Membership 沿用該判定核對邀請及成員操作。[整合案例](../../../backend/internal/bootstrap/organization_owners_test.go)                                                                                              | 例外復原為 `BLOCKED_EXTERNAL_TRUST_SOURCE`，須提供按 Organization ID 核驗的權屬來源與獨立批准者的作用域委任。 |
| D13      | 儲存庫首頁、Issue 與 Discussion 沿用 D01 的正式名稱索引。LINE 工程入口使用正式 menu 與穩定 ID；首頁和 Issue 別名走同一授權與正式路由。[整合案例](../../../backend/internal/bootstrap/repository_test.go)                                                                                        | 真實 LINE 裝置待目標環境驗收。                                                                                |
| D12 改名 | 版本化改名原子更新名稱、保留舊別名與資源 ID，復用 D01/D13 的命名空間。驗證拒絕、過期版次、同內容重送及別名占用。[治理交易](../../../backend/internal/business/repository/internal/adapter/firestore/governance.go)                                                                              | 本列只涵蓋改名。移轉、封存、刪除、還原、清除與原依賴仍待實作。                                                |

上一個檢查點重跑既有整合矩陣。生成物檢查、217 個前端測試、19 個靜態頁面、Emulator 下的 210 個 Go 套件及 955 個測試與子測試結果皆通過。瀏覽器從 MINI App 建庫送出 slug，使用同一登入情境解析回原 ID。[瀏覽器驗收](../../../backend/internal/business/organization/internal/adapter/http/testdata/team_browser.py) · [驗證命令](../../workflows/verification.md)

續跑驗收保留同一基準 SHA，逐位元核對上個檢查點差異，並驗證 57 個決策、六批次、124 條前置依賴。全庫 `pnpm verify` 通過 API 相容性、218 個前端測試、19 個靜態頁面與 Firestore Emulator 的 956 個測試及子測試。D13 瀏覽器案例使用本地 Session 測試憑證與真實 Repository、Issue、Firestore 解析路徑，覆蓋舊別名、LIFF 巢狀路徑及重新整理。前端另驗證登出後晚回的解析不能替換 URL。D02 正常移轉與 D13 解析均記為本機整合驗收，例外復原及實際改名各依上列條件續驗。[瀏覽器案例](../../../backend/internal/bootstrap/testdata/repository_location_browser.py) · [可重跑驗證](../../workflows/verification.md)

本輪以最新工作樹重跑新 Owner 指令、People 升降級與實際儲存庫改名。沒有可用 Owner 時，既有直接 Admin 的維護與內容權限仍有效，治理動作及其前端能力標記被遮蔽。改名端到端案例使用本地 Chromium、測試身分及實際 Firestore 別名寫入。前置工作原清單仍有 57 項、六批與 124 條依賴。

### 唯一模型檢查點

本次沿用 `cbf7f5a3162c6fe946fbf1877681b45429a81dd9` 與既有未提交差異。未結案項目沿用原依賴。57 個決策、六個開發批次及 124 條前置依賴已重新檢查。P4 仍須在各批交付後執行。

| 範圍                   | 本機驗收證據                                                                                                                                                                        | 尚未交付的範圍                                                               |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| D01                    | HTTP 與 Firestore 驗證 slug 必填、名稱索引原子提交、同名競爭、不同 Owner 隔離及拒絕零寫入。                                                                                         | 正式 Schema 與 LINE 裝置。                                                   |
| D02 正常治理與失效保護 | Owner 只有集合與治理版次。原單人移轉操作、單值文件讀法及專用 UI 均已移除。People、Repository 和 Membership 讀取現行資格。整合矩陣驗證併發、失效凍結、邀請世代、治理收據及獨立庫權。 | 例外復原為 `BLOCKED_EXTERNAL_TRUST_SOURCE`。其餘授權批次依各自前置能力推進。 |
| D10                    | 保留現行多庫模型及逐筆來源。Emulator 驗證同號來源、單側撤權與複製行為。                                                                                                             | D09 的目標專案權限仍待實作。                                                 |
| D12 改名、D13          | Chromium 實際驗證庫首頁與 Issue 的舊 slug、LIFF 巢狀連結及重新整理。HTTP 驗證授權失效、來源消失及跨庫同號。                                                                         | D12 移轉、封存、刪除及還原。D13 真實 LINE 裝置。                             |
| D36                    | 既有行為通過本機回歸。新增跨領域驗收確認一開一關顯示一半，解除指派後分母下降，里程碑狀態與版次獨立。                                                                                | 相關 Issue 模型收斂後重跑。                                                  |

P0 尚待完成 D04、D05、D06、D07、D08、D09、D11 和 D15。公開可見性工作先追蹤 Repository 正式決策、各協作內容讀取埠以及受保護投影，再同步調整公開契約、Firestore 和 Shell。組織庫基礎權限、團隊階層、邀請與治理稽核依各自已滿足的前置條件推進。

### P0 基礎權限檢查點

工作從 `85c17eea` 的乾淨工作樹開始。D05 已接通 Organization 擁有的 `baseRole` 與版次、Owner 設定 API、MINI App 管理頁及交易內庫權決策。Repository 合併資格有效的角色所允許的動作，組織資格與直接庫權各自判定。操作者的帳戶狀態由 Identity 提供。基礎權限異動的成功事實與設定同交易提交，供 D15 的稽核查詢使用。[Organization 交易](../../../backend/internal/business/organization/internal/adapter/firestore/base_permission.go) · [Repository 決策](../../../backend/internal/business/repository/internal/adapter/firestore/collaboration.go)

`TestOrganizationBasePermissionHTTPAuthorization` 已在 Firestore Emulator 驗證普通成員讀取及列表、外部 Write 授權、個人庫隔離、Moderate 與基礎 Read 的 Discussion 參與聯集、成員退出、帳戶停用及基礎權撤除。同版次兩筆並發修改只提交一筆，重送保留單一成功事實，拒絕及撤權後重送維持原討論筆數。[HTTP 與交易驗收](../../../backend/internal/bootstrap/repository_base_permission_test.go)

以 `cbf7f5a3` 為契約檢查基準，全庫驗證通過 218 個前端測試、210 個 Go 套件及 957 個 Go 測試與子測試。本輪新增的 Chromium 子案例另以同一版靜態匯出及隔離 Firestore Emulator 重跑，觀察確認對話、提交、重新整理後讀回角色。基礎權限 HTTP 矩陣通過 `-race`，變更的 Go 檔案通過 gopls 診斷。[Chromium 案例](../../../backend/internal/bootstrap/testdata/repository_base_permission_browser.py)

協作讀取與穩定資源網址解析已採獨立動作。工程物件使用受保護的庫範圍，庫詳情與 Project 來源仍使用其當前庫權。D04 接續更新可見性欄位及交易讀權，為公開投影移除內部帳戶識別，並驗證地址、群組、工程物件、專案驗收與統計等受保護讀取。匿名入口、有效企業組織資格及 Explore 候選重驗須和正式可見性一起驗收。D05 的團隊來源仍須由 D06、D07 接入同一決策。D08、D09、D11、D15 及 P1～P4 沿用各自前置條件。

### P0 可見性與團隊階層檢查點

Repository 建立時保存 private。公開總覽、編號網址解析與 Explore 依目前資料及授權判定，總覽只回傳 ID、名稱及 slug。Internal 用同企業下有效組織資格判斷範圍，直接庫權獨立保留。Explore 搜尋正式 public 欄位並重驗候選。D04 尚需交付協作內容的公開署名、匿名讀取、可見性設定及異動驗收。[可見性矩陣](../../../backend/internal/bootstrap/repository_visibility_test.go) · [總覽操作](../../../backend/internal/bootstrap/testdata/repository_visibility_browser.py)

Team 提供同組織的父隊設定、解除與祖先查詢，MINI App 團隊頁可操作。異動在同一交易寫入團隊及組織拓撲版本。驗收涵蓋跨組織、企業團隊、停用團隊、成員與 Owner 的作用範圍，以及相反搬移的併發競爭。D06 的庫權繼承仍須與 D07 和 D05 的來源聯集一起驗收。[階層異動](../../../backend/internal/business/team/internal/adapter/firestore/hierarchy.go) · [階層驗收](../../../backend/internal/bootstrap/team_hierarchy_test.go)

### P0 團隊庫權檢查點

D07 已接通同組織 Team 的直接庫權、父隊繼承、Repository 管理介面、Team 庫權來源查詢及同筆交易的治理收據。D05 從 Repository 的既有決策合併個人、組織及團隊授權動作。Membership 驗證團隊關係對應的當前組織資格與世代，Team 讀取當前階層，Repository 保存唯一授權關係。團隊庫權查詢及一般庫清單的游標以可讀項目定位。[D07 實作](../../../backend/internal/business/repository/internal/adapter/firestore/team_grants.go) · [跨領域驗收](../../../backend/internal/bootstrap/repository_team_grants_test.go)

驗收矩陣涵蓋直接與繼承來源、組織基礎權聯集、跨組織拒絕、Repository Admin 與 Team Maintainer 界線、冪等命令、撤除與重掛接。正式環境及 D04 匿名協作內容的跨情境回歸仍未驗收。

### P0 可見性設定與匿名標籤檢查點

D04 已接通 Owner 的可見性設定、Repository revision 預期比對、重送與交易變更收據。匿名總覽可顯示按當前授權讀取的標籤，標籤回應不包含作者帳戶欄位。已登入與匿名請求共用 Repository 決策，標籤寫入仍須有效帳戶與操作權限。[可見性交易](../../../backend/internal/business/repository/internal/adapter/firestore/visibility.go) · [HTTP 與瀏覽器驗收](../../../backend/internal/bootstrap/repository_visibility_test.go)

D04 仍待其他公開協作內容、公開署名、企業關聯世代及跨入口完整驗收。

### P0 跨領域整合工作樹檢查點

接續 `85c17eea` 的 main 工作樹。前次驗收日誌為 `.artifacts/p0-visibility-settings-verify.log`，其中 Go 結果為 210 個套件及 965 個測試與子測試。下表追蹤後續未提交變更。既有 57 項決策及六批相依表繼續適用。

| 決策 | 工作樹及可重現證據                                                                                                                                                                                                                                                                                       | 尚待驗收                                                  |
| ---- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------- |
| D04  | Issue、Discussion、Milestone、Wiki 與 Label 共用協作讀權。可揭露署名由 Identity 決定，匿名省略。API／Firestore／Chromium／Race 測試涵蓋列表、詳情、留言、修訂、舊網址、失效 Session、匿名寫入拒絕與工程物件隔離。企業關聯 GET/PUT 在同一交易檢查兩端 Owner 及 revision，同企業與跨企業重掛皆須重新確認。 | 以最後整合工作樹核對全庫矩陣、Explore、聚合及受保護資料。 |
| D08  | 以既有直接 grant 與組織成員關係計算外部協作者。具名邀請接受、授權與撤權經 API 及 Emulator 驗證。                                                                                                                                                                                                         | 管理者委派邊界、多來源治理及全庫回歸。                    |
| D09  | 專案回應與引用分頁在計算數量、游標前排除已撤權來源。Emulator 及 HTTP 授權矩陣驗證單一來源撤權。                                                                                                                                                                                                          | Project 自身的角色、可見性與管理介面整合。                |
| D11  | Membership 負責具名邀請、七日效期、拒絕與接受。組織邀請已以 Chromium 雙角色操作走過建立與接受。                                                                                                                                                                                                          | 失效資格、治理副作用、全庫回歸及真實 LINE。               |
| D15  | 組織及企業 Owner 可經 API 與 MINI App 查詢受限時間、作用域及關聯世代的治理收據。Emulator 與 Chromium 涵蓋撤權、重掛、篩選及分頁。                                                                                                                                                                        | 各治理來源的拒絕事實、受控匯出、實體保存及正式政策。      |
| D12  | 封存／解除封存的初步交易與 API 測試驗證唯讀、歷史網址與恢復寫入。                                                                                                                                                                                                                                        | 移轉、刪除、還原、跨域影響及完整生命週期驗收。            |

本輪 `.artifacts/p0-public-collaboration-matrix.log` 記錄 `TestIssueDisclosureBeforeDelivery` 與 `TestRepositoryVisibilityHTTPAuthorization` 的 Firestore Emulator、Chromium 及 Race Detector 結果。交付前撤回署名或改為 private 時，後端會拒絕送出原回應。前端以當次後端授權取得資料，匿名舊網址通過解析後更新為正式網址。下一個門檻是完整工作樹的 `pnpm verify`、來源雜湊及 57 項相依表復核。D02 例外復原維持 `BLOCKED_EXTERNAL_TRUST_SOURCE`。本檢查點未放行 P0、正式 LINE 或正式環境。

本次前端套件完整重跑為 224/224，見 `.artifacts/p0-full-frontend.log`。Go build、vet 及前端型別檢查已各自通過。API inventory 通過 153 個操作，全庫 verify 在公開契約相容性門檻停止。全套 Go 執行曾在邀請撤回測試、已登入者歷史網址及架構邊界失敗；邀請與網址已修正後分別以實際 HTTP／Emulator／Chromium 重跑通過。Audit 游標已由資料 Adapter 處理，協作者測試資料寫入已移回 Repository Adapter，架構邊界全套重跑通過。全套 Go／Firestore／Chromium 重跑記錄於 `.artifacts/p0-full-go-final.log`，結果檢查器確認 214 個套件、984 個測試與子測試通過，沒有跳過的測試案例。D09 額外的 Project access 開發另存 `.artifacts/d09-project-access-candidate.tar.gz`；該隔離候選尚未併入主工作樹。

D24／D25 已接通 Profile、帳戶顯示偏好與介面，`TestProfileAndPreferencesHTTP` 已在 Firestore、Chromium 及 Race Detector 驗證公開同意、歷史 handle、撤回、版本衝突與帳戶隔離。D15 的組織基礎權限及企業角色拒絕可追溯，受控匯出、保全與物理保存尚待驗收。

### 整合中的工作樹

D04 的 D24 署名受眾限登入者，須經作者同意並於交付前重驗。逐項覆核另發現儲存庫回應交付前重驗、資源定位 403 契約及團隊稽核狀態列舉仍須修正。D09 候選已開始選擇性整合，D08、D11 委派及 D15 匯出正在接入。中途全庫驗證的 `.artifacts/contract-governance-verify.log` 記錄兩項失敗：稽核匯出 handler 尚未就緒及 Project owner ID 引用不符正式 Schema。待整合後須重新生成並重新執行完整驗證。先前通過的套件數與測試數僅適用於上一個快照。

### main 4b08098a 的 CI 與本機整合

57 個決策共 124 條明列依賴。傳遞相依數見 `.artifacts/ci-1023-dependencies.txt`，D02 的正常治理可支援下游，僅例外復原需要外部權屬來源。D14 全域導覽與 D44 變更紀錄分別連到 10 與 6 個下游決策。D14 修改後執行前端套件測試，225/225 通過，見 `.artifacts/d14-full-frontend.log`。D04/D24 目前讀取矩陣見 `.artifacts/d04-d24-current.log`。D11 的 LINE 具名庫邀請與 MINI App 取消、拒絕、接受路徑使用 Emulator、Chromium 及 Race Detector 驗證，見 `.artifacts/d11-invitation-race-browser.log`。D15 保全、恢復清除及匯出下載在 `.artifacts/ent-audit-4b08098a.log` 與 `.artifacts/ent-audit-browser-4b08098a.log`。正式保存政策與真實裝置驗收待環境放行。

本地另在整合 D12 刪除還原、D09 專案交付前授權與 D50 所有開啟 Issue 及可見連結專案計數。整合中途 `pnpm verify` 發現能力清冊所列 D12 前端檔案尚未就緒，詳 `.artifacts/ci-1023-worktree-verify.log`。每次契約更新須重新生成與檢查。工作樹尚未通過全庫驗收，P4 待前置批次整合。

D50 增加 totalOpenIssues 與 linkedProjects，分別由 Issue 狀態及 Project 的已連結且可見集合計算。既有 openIssues、inProgressIssues 與初始來源 projects 保留正式語意。統計送出前重驗憑證與來源計數。10／100 筆資料的 Emulator、HTTP 與 Race 驗證均通過，見 `.artifacts/d50-statistics-delivery.log`；交付前數量改變與 principal 重驗案例見 `.artifacts/d50-statistics-guard.log`，跨 Owner 授權計數見 `.artifacts/d09-statistics-matrix.log`。

D14 已通過新版 Chromium 的搜尋、進入及返回流程，見 `.artifacts/d14-chromium.log`。D12 新增刪除與還原交易、90 日邊界及事件投影，見 `.artifacts/d12-deletion-race.log`。D44 來源比較與 D16 組織建立仍在整合。D44 註冊修正後，11 項 dispatch 測試均通過。重新生成後 Go build 與 vet 通過；獨立的全庫 Emulator 回歸發現 Journal／Project 行為需修正，見 `.artifacts/ci-1023-go.jsonl`。後續驗收以當次工作樹為準。

D12 實際 Owner 刪除後由復原清單還原的 Chromium 旅程已通過，見 `.artifacts/d12-chromium-recovery.log`。D44 的 Issue 與 Wiki 版本差異 API 已通過 Emulator 與 Race 測試，見 `.artifacts/d44-emulator.log`。Journal 的 Project 建立測試已接上與正式 bootstrap 一致的授權讀取埠，原有提交及重送時查不到 Project 的拒絕斷言通過，見 `.artifacts/review-journal-d09-race.log`。API 清冊在 166 個操作的快照通過消費端與 dispatch 檢查，見 `.artifacts/ci-1023-inventory.log`。最新全庫重跑紀錄為 `.artifacts/ci-1023-final-local.log`。全庫整合回歸仍待結案。

該輪 166 項能力清冊、OpenAPI 與生成一致性檢查通過。D16 已通過組織建立的併發與撤權重送矩陣，D09 已通過匿名協作與受保護工程資料隔離。Graphify 全庫最後一次重建偵測來源在擷取期間變更，須在穩定快照重建。

### 4b08098a 執行回顧

本輪依 129 份仍可讀的日誌與產物重建失敗及重跑路徑。逐檔索引、雜湊、責任與證據限制見 `.artifacts/execution-retrospective.md`。

生成器已驗證固定契約快照、暖快取離線生成與來源變更拒絕發布；Chromium 測試使用單次建置快照；指定測試的 Emulator 接受條件已改為核對具名 Go 測試事件。執行證據按嘗試保留，避免重跑覆寫最初錯誤。根因分類、重跑條件及記錄方式見[驗證流程](../../workflows/verification.md#失敗重現與重跑)。舊網址子案例已在實際 Chromium 與 Race Detector 下具名通過，見 `.artifacts/retrospective-deep-link-after-composition.log`。全庫重跑另查到複製私人專案的測試帳戶資格缺失，已在相同拒絕斷言下修正並通過，見 `.artifacts/project-copy-active-outsider-race.log`。

### 2fc0906b Team 驗收

指定提交的獨立 checkout 在 512 MiB V8 old-space 上限下通過 Team 三例、問題與里程碑焦點兩例及全前端 226 例。舊 Team 失敗快照混用候選元件與前版測試；可存取名稱與表單調序修正另外以工作樹 patch 留存。核對來源、角色、額外驗收及剩餘阻塞見 `.artifacts/2fc0906b-delivery.md`。

### 相依能力的放行

| 工作                             | 實際所需前置能力                                                                       | 目前狀態                                                  |
| -------------------------------- | -------------------------------------------------------------------------------------- | --------------------------------------------------------- |
| D04、D05、D06、D11、D15          | D02 正常 Owner 判定與變更世代。D04、D05 同時沿用 D01。D15 可消費已提交的正常治理事實。 | 例外復原的外部信任來源不阻擋這些工作。                    |
| D07、D08                         | 沿用逐列前置，分別等待團隊授權與外部邀請等已列能力。                                   | 尚未通過對應前置驗收。                                    |
| D12 改名與 D13 本機整合          | D01 名稱索引、D02 正常 Owner 與既有庫 Admin 授權，以及 D13 對同一索引的解析。          | 改名可先整合。D12 的移轉、刪除與還原保留原前置條件。      |
| D02 例外復原以及復原事件專用驗收 | 指定組織權屬及獨立批准的可信來源，再實作並驗證受控命令。                               | `BLOCKED_EXTERNAL_TRUST_SOURCE`。保護與正常操作仍可驗收。 |

其餘項目尚未結案。正式 Schema 核對、真實 LINE 裝置與發布驗收依適用批次及環境執行。

## 第一階段文件變更清單

| 文件用途                                   | 權威位置                                                                                                                                                                                                                                       |
| ------------------------------------------ | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 工作清單、現行能力入口、Shell 定位與所有權 | 本頁、[業務能力模型](business_capability_model.md)、[資源模型](resource_model.md)、[資料模型](../data_model.md)                                                                                                                                |
| 帳號、資格及治理                           | [Identity](../identity.md)、[Enterprise](../enterprise.md)、[Organization](../organization.md)、[Team](../team.md)、[Membership](../membership.md)、[Authorization](../authorization.md)、[Audit Log](../audit_log.md)                         |
| 工作庫與工作管理                           | [Repository](../repository.md)、[Project](../project.md)、[Issue](../issue.md)、[Discussion](../discussion.md)、[Label](../label.md)、[Milestone](../milestone.md)、[Wiki](../wiki.md)、[Attendance](../attendance.md)、[Object](../object.md) |
| 發現與協作                                 | [Search](../search.md)、[Topic](../topic.md)、[Explore](../explore.md)、[Collaboration](../collaboration.md)、[Change](../change.md)、[Notification](../notification.md)、[Activity Feed](../activity_feed.md)                                 |
| 政策、自動化與社交                         | [Ruleset](../ruleset.md)、[Workflow](../workflow.md)、[Social](../social.md)                                                                                                                                                                   |

設計驗收逐列比對原編號與歸屬、領域決策錨點、驗收案例、依賴項和實際排入的批次。57 列各指向一個主要決策，124 條前置依賴均排在使用方之前。跨域特例另以正式 Owner 與 Admin、團隊組織指派與庫授權、Project 編輯與來源讀取、Watch 與 Star 四組操作核對資料所有者與拒絕條件。

以[全庫驗收流程](../../workflows/verification.md)核對已接線的產品入口。

## 唯一目標模型與發布邊界

每個領域直接使用其正式 Schema、API、授權及當前生命週期。Organization 使用 Owner 集合，Repository 建立需要名稱與 slug，Issue 指派使用集合，庫能見度使用 private、internal、public。穩定識別、正式別名、稽核、收據及刪除還原仍是業務資料。命令重放須重驗當前身分、scope、payload 及適用版次。

本機與隔離環境以正式 Schema 初始化。正式資料不符合正式 Schema 時，發布阻塞並由有權責者處置。變更不包含正式環境資料操作。

## P4 全庫收斂驗收

P4 接在 P0～P3 的六批之後，使用來源、依賴圖、gopls、契約與授權測試逐域查核資料與規則的唯一權威。驗收核對全部 57 項原始決策，不另加編號。被移除的入口須同時從正式契約、生成物、呼叫端及測試矩陣消失。對外發布另需正式環境證據。

### 舊制與相容路徑盤點

以 `7fbc3cce` 的 Repomix 內容快照（863 個檔案）查找舊制、相容及歷史路徑，並回讀快照排除的測試。這批證據涵蓋下列項目。P4 仍以逐項對照 57 個原始決策完成驗收。

| 項目                      | 基線行為                                                                                       | 證據                                                                                                                                                                                                                   |
| ------------------------- | ---------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Object 數量事件           | 事件必須帶 `occurredAt`。缺少時間的事件保留待處理，掃描繼續處理其他事件。                      | [讀寫實作](../../../backend/internal/business/object/internal/adapter/firestore/store.go) · [掃描測試](../../../backend/internal/business/object/internal/adapter/firestore/store_test.go)                             |
| Repository 名稱與歷史網址 | D01 建立契約使用名稱及 slug。D12 保留改名前的網址，解析時重驗當前讀權。                        | [儲存庫設計](../repository.md#d01) · [別名交易](../../../backend/internal/business/repository/internal/adapter/firestore/governance.go)                                                                                |
| Identity 舊 Session       | 舊格式無法登入或續期；登出依既有 Channel 與 CSRF 憑證撤銷文件。                                | [Session 儲存](../../../backend/internal/business/identity/internal/adapter/firestore/session_store.go) · [生命週期測試](../../../backend/internal/business/identity/internal/adapter/firestore/session_store_test.go) |
| Cloud Run 歷史部署版本    | 發布前檢查所有仍可透過標籤存取的版本，並拒絕具有舊角色設定的版本。                             | [發布檢查](../../../scripts/release/promote.py)                                                                                                                                                                        |
| Mini App 退役控制器       | 靜態匯出只使用現行 Next.js 產物。移除停用控制器的產生步驟與舊資產 HTTP 路由。                  | [靜態匯出](../../../frontend/miniapp/scripts/static_export.sh) · [HTTP 路由](../../../backend/internal/transport/http/browser/routes.go)                                                                               |
| Object 類型               | 未分類、施作及非施作分別使用空字串、`work`、`non_work`。建立、更新、範本與持久資料採同一組值。 | [API 契約](../../../api/contract/object/objects.yaml) · [Object 驗證](../../../backend/internal/business/object/internal/domain/entity/object.go)                                                                      |

## 環境參數的放行條件

下列是第二階段使用的配置與量測契約。本階段不改環境。每筆配置需帶適用租戶／環境、有效起日、政策版本、依據、核准人與回退版本。安全語意、產品期限與物理作業水位分開管理。

| 參數與決策者                                       | 量測及配置依據                                                                                                                                                                                                                                                  | 驗收與停止條件                                                                                                                                                         |
| -------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 資料量與範圍，由資料所有者盤點                     | 在一致水位按 channel、Owner、資源種類與版本分桶，統計活躍、歷史、孤兒、刪除與持有保全令的資料。只輸出彙總、識別摘要及水位。                                                                                                                                     | 權威資料與投影逐桶對帳，遺漏或新增無主資料列入隔離。樣本不足以取代授權關係全數核對。                                                                                   |
| 併發、節流及查詢成本，由維運配置                   | 以代表性大小、熱點、最深父鏈及最大關聯測量交易大小、延遲、重試、成本和線上讀寫餘裕。批量受供應商交易上限及已核准服務目標中較嚴者約束。以最小批演練後逐步增大，每批保存游標與版本。                                                                              | 模擬崩潰、重送、超時及同時更新；結果等價且不擴權。超出預算即縮批或暫停；任何資料丟失或隔離失敗即停止。候選查詢超出預算可用可重建索引，仍由來源驗權。                   |
| 稽核查詢、封存、清除與備份，由治理與資料責任人核准 | 預設治理查詢 180 日、產品刪庫還原 90 日均有官方參照。實際物理保留依資料分類、司法地、業務必要性、法定上下限與保全令。以事件量、大小、備份輪替及刪除吞吐量估算成本；不能因空間不足縮短已承諾窗口。各類分別配置查詢期、封存期、刪除期限、備份到期及清除服務延遲。 | 法規上下限衝突或配置缺失即阻擋該類上線，不任選天數。到期後立即關閉業務讀取。以可控時鐘測邊界、保全與解除、批次部分失敗、舊備份還原後重新套用刪除清冊，並對帳殘存副本。 |
| 推出日期與流量，由發布責任人排定                   | 依目標 Schema、尖峰時段、量測結果與還原演練決定，設定 scope 名單與觀察期。觀察期涵蓋實際尖峰、支援客戶端的重試與離線重連週期。                                                                                                                                  | 比對權限矩陣、資料核對、延遲與錯誤預算及還原演練。任一未過不得擴大流量；恢復時從同水位重跑。排程日期本身不構成放行。                                                   |
