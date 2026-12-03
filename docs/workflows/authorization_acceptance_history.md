# 授權驗收歷史基準

此頁保留初次盤點的分母與差額。內容取自 `426459d5` 的驗收清單。現行操作狀態與測試證據見 [授權重建驗收清單](authorization_acceptance.md)。

## 操作分母與驗收差額

下表是初次盤點的歷史基準。現行 HTTP 操作以[能力契約](../../api/contract/capabilities.json)為準。盤點以可獨立觸發的入口及能力契約要求逐一追蹤的事件為計數單位。同一授權決策可服務多個入口；LINE 事件列與分派列保留交叉對照。靜態資產按已註冊路由樣式計數。此數字衡量清冊範圍；一個入口中有多個命令或欄位操作時，須逐一驗證才能結案。

| 範圍                     |    列數 |  已驗 |    待驗 | 授權依據與範圍                                                                                                                                                                                                                                                                                                                            |
| ------------------------ | ------: | ----: | ------: | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| HTTP 能力契約            |     115 |     1 |     114 | 含內部摘要 worker，見逐項矩陣。                                                                                                                                                                                                                                                                                                           |
| LINE 分派與事件          |      17 |     0 |      17 | 11 個分派及 6 個事件條目，見逐項矩陣。                                                                                                                                                                                                                                                                                                    |
| 背景執行                 |       2 |     0 |       2 | Summary 復原、Object outbox；服務只能處理已持久化且仍有效的工作。                                                                                                                                                                                                                                                                         |
| 維運命令                 |       5 |     0 |       5 | inspect、nominate、revoke、sync-line-navigation、check-firestore。指定與撤回須版本及工單；讀取檢查不得寫入或輸出文件內容。[指定 CLI](../../backend/internal/business/authorization/internal/adapter/cli) · [維運入口](../../backend/main.go)                                                                                              |
| 驗簽入口                 |       1 |     1 |       0 | 群組或個人事件進入分派前須通過渠道簽章驗證。[Webhook](../../backend/internal/transport/line/webhook.go) [已驗渠道金鑰、原始本文與拒絕後零分派](../../backend/internal/transport/line/webhook_test.go)。                                                                                                                                   |
| 診斷                     |       1 |     1 |       0 | 公開位置驗證限本次輸入，不授予出勤或身分證明。[診斷契約](../../api/diagnostics/openapi.yaml) · [實作](../../backend/internal/transport/http/geolocation.go) [允許、拒絕及公開欄位測試](../../backend/internal/transport/http/geolocation_test.go) · [前端](../../frontend/miniapp/src/diagnostics/geolocation-test/GeolocationTest.tsx)。 |
| 瀏覽器靜態路由           |      19 |     0 |      19 | 16 個 MINI App 路由、診斷頁與 2 個資產前綴。公開取得頁面不能取得使用者業務資料。[路由清單](../../backend/internal/transport/http/browser/routes.go)                                                                                                                                                                                       |
| **已識別入口與契約條目** | **160** | **3** | **157** | 每列須有業務依據、可達路徑及對應的反例證據。                                                                                                                                                                                                                                                                                              |

本輪確認 3 項具體差異，修正 2 項文件衝突。Milestone 編輯由當前庫角色決定；Journal 發表由交易核對當前庫寫權。當時只驗證到內部協作交易。後續新增的四項正式操作另見上方協作治理驗收。[授權設計](../design/authorization.md) · [日誌設計](../design/journal.md) · [協作交易](../../backend/internal/business/repository/internal/adapter/firestore/collaboration.go)

仍待查核操作內不同欄位、命令與生命週期狀態的組合。正式 IAM 與 LINE 渠道身分不由本機測試背書。

## 封裝與分批驗收紀錄

以下是 `2349594f` 驗收清單所載的身分、模組封裝及分批授權紀錄。當時的數字保留在此，現行操作狀態見[授權重建驗收清單](authorization_acceptance.md)。

## Identity 建構契約交接

已用反向套用檢查確認上述補丁完整存在於共享工作樹。獨立本地分支 `checkpoint/architecture-25a2a401-membership` 的提交 `d1c2f28ef6552624580bc8b2ba644a75ac6f5c9a` 以指定基準為父提交，Git tree 與在獨立 index 套用已校驗補丁所得的 tree 相同。此分支只包含上一輪已驗證的成果；共享工作樹另有並行文件修改。

Repomix 的 Bootstrap 身分組裝檔與工作樹一致。Graphify 定位到 `newLineAccounts`、`newSessions`、`newMiniAppAuthenticator`。gopls 確認 `newSessions` 的兩個呼叫點在服務啟動與身分整合測試。以目前建置環境執行 go list -deps，Identity 根套件的傳遞依賴含自身為 51 個套件，與現有 Firestore、HTTP、LINE adapter 的依賴取聯集為 555 個。後者是直接從根套件匯入這些 adapter 的估算，供檢驗建構設計是否把基礎設施依賴帶入只需帳號 ID 規則的消費端。本次交接未新增架構或授權通過項目。

Identity 已完成公開邊界封裝。根套件提供帳號 ID 契約，組裝入口供 Bootstrap 建構依賴，Domain、Application 和 Adapter 由 Go `internal` 封裝。架構測試限制正式組裝入口的消費者，並明列三個使用正式實作的跨模組測試檔。現行 `go list -deps` 計入套件自身，根套件仍為 51 個依賴，組裝套件為 555 個。gopls 核對 Session 組裝呼叫點為 Bootstrap 和 Organization 整合測試。[組裝入口](../../backend/internal/business/identity/composition/identity.go) · [架構測試](../../backend/tests/architecture/module_boundary_test.go)

此輪新增 Identity 架構證據。逐操作驗收維持 195 項已拆解、75 項完整與 120 項待驗。真實 LINE 渠道、正式 IAM、訂閱端交付仍待正式環境證據。下一個架構接點為 Authorization，須區分共用角色與權限契約、資源擁有者的交易判斷，以及 CLI 和 HTTP 等入口的組裝。

## Authorization 業務契約

Repository Role、Permission 與 OwnerScope 已收斂至 Authorization 根套件。權限矩陣、個人協作者限制及組織參與資格沿用既有行為，資源擁有者仍提供交易內資格查詢。既有依賴檢查禁止根套件引入其他模組或外部 SDK。Repository 和 Team 經同一根套件使用聊天室綁定契約與交易重試協調。核准與指定的 Firestore 組裝見下方封裝檢查點。本次只更新架構證據，逐操作驗收維持 75 項完整與 120 項待驗。[角色及權限](../../backend/internal/business/authorization/roles.go) · [擁有範圍](../../backend/internal/business/authorization/ownership.go) · [依賴檢查](../../backend/tests/architecture/dependency_test.go)

## Identity 與 Authorization 封裝檢查點

Identity 組裝入口以私有欄位封裝驗證器、Session、帳號解析與群員查詢。Bootstrap 透過建構與接線方法使用這些能力。Authorization 的 Domain、Application、HTTP、Firestore 與 CLI 實作已移入 Go `internal`。Bootstrap 注入核准、指定與消耗同意的操作，Repository 和 Team 仍擁有其資源交易及寫入責任。獨立維運指令是自己的程序入口，經同一組裝邊界呼叫 CLI。跨模組整合測試沿用正式組裝。架構檢查明列允許入口並禁止其他業務程式匯入組裝套件。

逐操作授權仍為 75 項完整、120 項待驗。隔離封裝的回歸測試沿用既有授權證據。正式 LINE、IAM 與訂閱端交付仍需正式環境證據。後續可從 Repository、Team 與 Membership 的交易接線及已有端到端測試證據續作。[Identity 組裝](../../backend/internal/business/identity/composition/identity.go) · [Authorization 組裝](../../backend/internal/business/authorization/composition/authorization.go) · [架構檢查](../../backend/tests/architecture/module_boundary_test.go)

## Enterprise 封裝與會員治理驗收

Enterprise 只公開 `Link`、`Scope` 與企業開通拒絕契約。Organization 與 Team 透過消費端的交易函式取得資料。Bootstrap 經 `enterprise/composition` 註冊 HTTP，注入 Membership、Organization 與 Team 的交易操作。實作均由 Go `internal` 封裝。根套件依賴 34 個套件且只使用 Go 標準函式庫，組裝套件依賴 555 個套件，兩者都計入自身。[業務契約](../../backend/internal/business/enterprise/enterprise.go) · [組裝](../../backend/internal/business/enterprise/composition/enterprise.go) · [架構測試](../../backend/tests/architecture/module_boundary_test.go)

| 操作         | 本機證據                                                                                                                      |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------- |
| 讀取會員版本 | 當前 Owner 只取得版本。外部企業 Owner、無 Owner 資格者及停用企業的請求回傳 404，沒有版本欄位。MINI App 取得版本後才開放表單。 |
| 設為 Manager | 合法寫入使資格為有效 Manager，企業版本只提升一次。                                                                            |
| 設為 Owner   | 合法寫入使資格為有效 Owner，企業版本只提升一次。                                                                              |
| 設為 Member  | 合法寫入降為有效 Member。原 Owner 失去版本讀取與角色變更資格。                                                                |
| 移除會員     | 合法寫入撤銷資格。撤權後讀取與寫入均遭拒。                                                                                    |

四種寫入均在正式路由與 Firestore Emulator 檢查跨企業及停用狀態。拒絕後企業、會員資料與稽核收據未改變。合法重送不再寫入。既有案例同時涵蓋 stale version 與最後一位 Owner。前端按四種操作驗證版本讀取遭拒時無法提交，成功後重試保留角色、版本與請求識別。逐操作累計 195 項中 80 項已驗、115 項待驗。正式 LINE、IAM 與訂閱端交付維持待驗。[HTTP 與交易矩陣](../../backend/internal/business/organization/internal/adapter/http/routes_test.go) · [MINI App 矩陣](../../frontend/miniapp/tests/governance_workflows.test.tsx) · [API 契約](../../api/contract/enterprise/enterprises.yaml)

此批回歸通過 Go 全庫編譯、靜態分析、架構測試、Firestore Emulator 的 652 個測試及子測試、MINI App 型別檢查與 192 個測試、API 契約檢查與產物比對、文件連結檢查。Go 階段未跳過測試。

## Membership 封裝與組織成員驗收

Membership 根套件提供組織範圍的成員代碼及可供消費端判讀的資格錯誤，依賴只來自 Go 標準函式庫。私有用例、領域規則、Firestore 及 HTTP／LINE adapter 均由 Go `internal` 封裝。Bootstrap 經組裝入口注入資源讀取器及 Team 的管理政策。組織開通在同一 Firestore 交易中由 Membership 驗證並建立初始資格，再由 Organization 建立組織及 Owner 狀態。Team 仍負責團隊資源交易與角色管理政策。[業務契約](../../backend/internal/business/membership/member_ref.go) · [組裝入口](../../backend/internal/business/membership/composition/membership.go) · [架構測試](../../backend/tests/architecture/module_boundary_test.go)

- 組織成員列表只回傳該組織的成員代碼及當前能力。有效成員可讀取，跨組織、停用及移除後的請求遭拒。MINI App 依當前組織讀取名單並在資格失效後清除舊資料。
- 移除成員限當前 Owner。一般成員、其他組織的成員代碼及停用狀態均遭拒。拒絕不改寫關係，非 Owner 及跨組織拒絕不新增收據。合法移除立即撤銷讀取資格，同鍵重送不改寫資料，Owner 資格撤回後原請求重送遭拒且關係與收據不變。MINI App 依能力顯示移除操作，確認後才送出該組織及成員代碼，並重讀名單。

本機累計 195 項中已驗 82 項，待驗 113 項。正式 LINE、IAM 與訂閱端交付仍待環境證據。[HTTP 與 Firestore](../../backend/internal/business/membership/internal/adapter/firestore/invitations_test.go) · [MINI App](../../frontend/miniapp/tests/governance_workflows.test.tsx)

## Organization 封裝與組織情境驗收

Organization 根套件提供組織識別檢查、資源狀態投影與組織操作結果。Repository 和 Project 只依賴識別契約，成員資格與資源授權仍由原交易決定。Team 接收組織狀態投影並自行定義團隊操作錯誤，維持原 API 狀態碼與錯誤對照。Organization 透過組裝入口接上 Membership 與 Enterprise 的交易操作，私有領域、用例、Firestore 及 HTTP／LINE 實作由 Go `internal` 封裝。[識別契約](../../backend/internal/business/organization/identity.go) · [狀態投影](../../backend/internal/business/organization/scope.go) · [組裝入口](../../backend/internal/business/organization/composition/organization.go)

- 查詢組織情境會重新核對當前關係與資源狀態。HTTP 測試驗證有效成員可取得情境，其他組織、停用和撤權後不會出現在情境，讀取也不會重寫偏好。
- 切換組織只接受當前可見的組織。跨組織、停用及撤權後的寫入皆回傳 404，已保存的偏好未變。MINI App 在拒絕後重新載入清單，移除已撤權的選項，合法切換才導覽。

本機累計 195 項中已驗 84 項，待驗 111 項。正式 LINE、IAM 與訂閱端交付仍待環境證據。[HTTP 與 Firestore](../../backend/internal/business/organization/internal/adapter/http/routes_test.go) · [MINI App 切換測試](../../frontend/miniapp/tests/shell.test.tsx)

`go list -deps` 計入套件自身，Organization 根套件為 50 個，組裝套件為 565 個。根套件的相依項目來自標準函式庫。正式業務程式對 Organization 子套件的直接匯入由 5 條降為 0。Go 編譯、靜態分析、架構檢查、Firestore Emulator 的 655 個測試及子測試、MINI App 型別檢查與 195 個測試、API 產物比對及文件連結均通過。

## 跨模組依賴與群組查詢驗收

以 `go list` 的正式套件匯入建立模組依賴，再以本清單連接起始批次的 111 項待驗操作。圖譜記於工作樹的 `.artifacts/architecture-dependencies.json`，含套件層證據、操作識別、共用交易限制與驗收狀態。靜態依賴最長鏈由提供者至消費者為 Repository → Object → Project → Journal。Team、Repository、Attendance、Summary 都可由其契約開始，靜態匯入圖未涵蓋 Bootstrap 回呼或跨資源交易。

| 批次             | 需共同驗證的依賴與變更                                                                                                                                        |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 庫契約與內容授權 | Repository 為 Object、Issue、Discussion、Label、Milestone、Wiki、Search 等消費者提供資料與授權契約。先穩定庫契約，再以共享角色情境驗證各項操作。              |
| 專案與日誌       | Project 的來源讀取與 Repository、Object、Issue、Discussion 協作。Journal 消費 Project、Repository、Object 與 Team。須保留同一資源交易內重查權限及來源的責任。 |
| 群組與親本資格   | Team 與 Membership、Organization、Enterprise、Authorization 的交易接線需整合檢查。Team、Journal、Attendance 的群組讀取共用資格反例。                          |
| 事件及背景工作   | Attendance 與 Summary 可分開驗證。LINE 分派、Bootstrap 路由及 Firestore 共用測試環境的變更須協調。                                                            |
| 曝光與其他入口   | Search 經 Repository 投影供 Explore 使用，驗證可見性與分頁。維運、LINE 正式渠道、IAM 與訂閱端交付各有環境證據門檻。庫協作治理四項仍須處理正式入口缺口。       |

日誌讀取交易重新驗證主庫權限，引用依來源資源獨立授權。[交易驗收](../../backend/internal/bootstrap/journal_test.go)

Team 的群組列表及群組詳情完成本機驗收。正式 HTTP 路由經 Firestore Emulator 驗證有效成員、跨企業、匿名、停用及父層撤權。列表排除失權群組，單筆查詢回傳 404，請求前後資源、聊天室及親本資格未變。MINI App 驗證僅有的一個群組可使用，空列表無法送出補卡表單。詳情契約沒有登錄前端消費者。累計 195 項中 86 項已驗，109 項待驗。[HTTP 與交易矩陣](../../backend/internal/business/team/internal/adapter/firestore/assignment_lifecycle_test.go) · [前端群組列表](../../frontend/miniapp/tests/attendance_workflows.test.tsx)

## 團隊封裝與資源查詢批次

- Team 將 HTTP、LINE、Firestore、用例和領域實作移入 Go `internal`。Bootstrap 組裝群組觀察、Team 路由及 Journal 可見性查詢。Membership 的角色管理仍委派 Team 擁有的公開規則，Enterprise 組織與團隊清單仍使用原 Firestore 交易。Team 根套件沒有外部匯入。[Team 角色規則](../../backend/internal/business/team/membership.go) · [組裝與交易介面](../../backend/internal/business/team/composition/team.go)
- Repository–Project 批次只在已授權讀取後提供來源的 ID 與擁有者。Project 對照期望擁有者，並沿用既有來源交易重查。正式 Project 來源 adapter 的兩個 Repository 子套件匯入已移除。其餘 Repository 與物件、Issue、Journal 等消費端仍需收斂。[Repository 來源投影](../../backend/internal/business/repository/internal/application/repository.go) · [Project 消費端](../../backend/internal/business/project/internal/adapter/repository/sources.go)
- Search 的比對與游標契約留在根套件。Repository 曝光候選轉接移入 Go `internal`，由 Bootstrap 組裝。Explore 的根套件定義所需搜尋操作，HTTP 實作封裝於 `internal`。沿用 Repository 的曝光資格和已驗證的 Explore 授權行為。[Search](../../backend/internal/business/search/search.go) · [Explore](../../backend/internal/business/explore/explore.go) · [架構檢查](../../backend/tests/architecture/module_boundary_test.go)

Team 新增兩項本機驗收。群組對應 Team 的成功回應只在 LINE 群員查驗及正式 Team 資格都有效時提供識別。聊天室綁定讀取要求當前管理資格。兩個入口均驗證其他組織 Owner、撤權後成員與停用 Team 遭拒，讀取未改寫 Team 或聊天室文件。瀏覽器實測群組頁的團隊資訊，以及管理表單查詢綁定並顯示聊天室識別。累計 195 項中 88 項已驗、107 項待驗。正式 LINE、IAM 與訂閱端交付維持待驗。[HTTP 與 Firestore](../../backend/internal/business/organization/internal/adapter/http/routes_test.go) · [MINI App 瀏覽器驗證](../../backend/internal/business/organization/internal/adapter/http/testdata/team_browser.py)

## Project 封裝與摘要維運驗收

Project 的實作已移入 Go `internal`。Bootstrap 組裝 HTTP、Repository 參照及來源讀取工具。Journal 只辨識 Project 公開的資源不可見結果，透過組裝提供的操作在發表交易中重查來源。Project 的 Object 進度介面只包含來源名稱、類型、狀態、數量及版本，由既有 Object 讀取器在原交易提供，不再匯入 Object 的領域實作。存取政策及資料寫入仍由各資源擁有者管理。[Project 契約](../../backend/internal/business/project/project.go) · [組裝入口](../../backend/internal/business/project/composition/project.go) · [Journal 發表回歸](../../backend/internal/business/journal/internal/adapter/firestore/store_test.go)

摘要的兩項維運操作共用一組 Firestore fixture，分別執行正式 HTTP worker 與復原用例：

- 清除舊世代驗證錯誤憑證及同工作識別配錯群組時，工作和清理目標保持原狀。合法工作取得租約後只清理同渠道同群組的舊世代。當代、其他群組、其他渠道與未達復原門檻的工作均維持原狀。完成後重送無異動。
- 重新排程驗證只派送當前渠道且符合時間及狀態門檻的舊待處理工作。工作經實際服務執行完成，再掃描不重複派送。其他渠道與尚未達復原門檻的工作保留。既有租約、路徑及原子回滾測試繼續適用。

依賴圖依 Actor、Resource、Action、Policy、State、Ownership、Membership、Transaction 維度附上共用案例設定。每項操作仍保留獨立編號及驗收狀態。本機累計 195 項中已驗 90 項，待驗 105 項。正式 LINE、IAM 與訂閱端交付繼續另列。[摘要整合矩陣](../../backend/internal/bootstrap/summary_worker_test.go) · [摘要交易與回復反例](../../backend/internal/business/summary/internal/adapter/firestore/documents_test.go)

## Journal、Wiki 封裝與工作庫授權批次

Journal 與 Wiki 已完成封裝，累計 21 個模組中 13 個完成。Bootstrap 透過專用組裝入口接上 HTTP、Firestore、現有 Team 資格及 Repository／Project／Object／Space 的來源讀取。已發表日誌的參考資料仍由來源擁有者核對，庫內發表在同一交易重查庫權限。架構檢查限制組裝套件的消費端，且公開契約只依賴標準函式庫。[日誌公開契約](../../backend/internal/business/journal/operations.go) · [Bootstrap 接線](../../backend/internal/bootstrap/journal.go) · [架構檢查](../../backend/tests/architecture/module_boundary_test.go)

Wiki 由 Bootstrap 經組裝入口登記 HTTP 路由。Wiki 的頁面、修訂及交易實作均由 Go `internal` 封裝，Repository 依原來的庫範圍與交易權限介面提供查詢與授權。其他業務模組沒有 Wiki 呼叫端，HTTP 契約記錄允許的行為。原有五項 Wiki 操作的本機驗收維持有效。[Wiki 組裝](../../backend/internal/business/wiki/composition/wiki.go) · [HTTP 與交易測試](../../backend/internal/business/wiki/internal/adapter/http/routes_test.go)

Issue、Discussion、Label、Milestone、Wiki 與 Object 的消費端介面改用 Repository 公開的 `ContentScope`。此範圍只描述當前讀取觀察到的庫識別、擁有者及協作者角色。寫入交易仍由 Repository 的來源讀取介面重驗即時角色與擁有權。編號交易資料、Issue 統計輸入與搜尋投影亦改用公開契約。按 `go list` 量測，其他業務模組對 Repository 子套件的直接匯入由 46 降至 0。Repository 根套件包含 58 個傳遞依賴（計入自身），Bootstrap 與測試仍有接線待封裝。[Repository 公開契約](../../backend/internal/business/repository/scope.go) · [庫範圍查詢](../../backend/internal/business/repository/internal/application/repository.go)

| 完成本機驗收          | 個別授權與資料狀態證據                                                                                                                                                     |
| --------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Repository 列表       | 清單僅包含持有有效讀權的庫。既有候選在撤權與停用後被排除，跨庫及拒絕的權限判斷沒有改寫庫文件。MINI App 保留現有選取及導覽。                                                |
| Repository 詳情       | GET 回傳獲准的庫識別。停用、撤權與其他私人庫回傳 404。MINI App 直接重驗所選庫，遭拒後未顯示詳情。                                                                          |
| Repository 修改地址   | Maintain 與 Admin 可更新並增加版本。其他角色、跨庫、停用、撤權及舊版本請求皆無資料變更。MINI App 依資源能力提供編輯入口並採用權威回應。                                    |
| Repository 讀取統計   | 有庫讀取權限的角色可取得該庫計數與觀察時間。跨庫、停用及撤權後不回傳統計，庫文件保持原狀。MINI App 依目前選取的庫查詢，拒絕不顯示計數。                                    |
| Object 編輯描述性資料 | 建立者仍須有 Write，變更只新增一筆修訂。非作者、跨庫、舊版本、停用或撤權後不變更物件或修訂。                                                                               |
| Object 修改數量或單位 | 建立者具 Write 才可分別修改數量與單位。合法寫入增加修訂。變更數量時同交易寫入一筆待送事件。拒絕不變更物件、修訂或待送事件。                                                |
| Object 更新施工進度   | 建立者具 Write 才可更新累計完成量。合法寫入增加修訂，超過計畫數量的進度與其他拒絕皆不變更物件、修訂或待送事件。                                                            |
| Object 設定空間       | 建立者具 Write 才可將物件指派至同庫空間。其他庫的空間、非作者、停用、撤權及舊版本均遭拒。請求後核對物件、空間、修訂及待送事件。                                            |
| Object 解除空間       | 建立者具 Write 可送出空值解除既有指派。拒絕後保留既有指派；合法解除增加一筆修訂，原空間文件與數量事件保持原狀。                                                            |
| Journal 發表          | Write、Maintain、Admin 可發表；重送傳回原日誌並維持同一收據。跨庫發表、跨庫引用、停用、撤權後以原鍵或新鍵送出均不改寫日誌或收據。MINI App 依選取庫送出，失敗重試沿用原鍵。 |

本機累計 195 項操作中 100 項已驗、95 項待驗。正式 LINE、IAM 與訂閱端交付維持待驗。[HTTP 與 Firestore 矩陣](../../backend/internal/bootstrap/repository_test.go) · [MINI App 庫設定與統計](../../frontend/miniapp/tests/repository_editors.test.tsx) · [MINI App 物件流程](../../frontend/miniapp/tests/objects.test.tsx) · [MINI App 庫導覽](../../frontend/miniapp/tests/repository_navigation.test.tsx) · [日誌 HTTP 矩陣](../../backend/internal/bootstrap/journal_test.go) · [MINI App 日誌發表](../../frontend/miniapp/tests/journal_compose.test.tsx) · [MINI App 物件空間](../../frontend/miniapp/tests/object_spaces.test.tsx)

目前靜態依賴最長鏈為 Repository → Label → Issue → Milestone（提供者至消費者）。Repository 尚須封裝組裝與私有實作。Attendance 和 Summary 可獨立推進。

驗證涵蓋 Go 編譯、靜態分析、架構檢查、Firestore Emulator、MINI App 型別檢查與匯出、API 產物及契約相容性、Markdown lint 和文件連結。全庫 Prettier 尚有五份既有文件待整理，集中於架構邊界、授權、身分、業務能力及資源模型。

## Repository、Label、Milestone 封裝與庫治理驗收

Repository 的 HTTP、LINE、Firestore、業務規則和讀寫用例由 Go `internal` 封裝。Bootstrap 經組裝入口注入 Membership、Organization、Authorization 及統計讀取器，保留來源模組擁有交易的責任。Repository 公開契約仍有 58 個傳遞相依套件（計入自身），Firestore 與 LINE SDK 只由組裝及私有實作使用。[Repository 組裝](../../backend/internal/business/repository/composition/repository.go) · [Bootstrap 接線](../../backend/internal/bootstrap/repository.go)

Label 保有標籤識別、排序與數量上限的規則，Issue 與 Discussion 透過公開的 `NormalizeIDs` 驗證輸入。交易內確認標籤存在與屬於該庫仍由 Label 自己讀取。標籤 HTTP、資料儲存與名稱規則已封裝，既有三項操作仍有獨立本機驗收證據。[Label 契約](../../backend/internal/business/label/label.go) · [Label 組裝](../../backend/internal/business/label/composition/label.go)

| 新增本機驗收   | 個別證據                                                                                                                                               |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------ |
| 建立個人庫     | 僅本人可建立。成功時同交易寫入庫、稽核紀錄與候選索引。同識別、同內容重送維持原狀。跨帳號及同識別不同內容遭拒後無寫入。                                 |
| 建立組織庫     | 一般組織成員與其他組織的 Owner 均遭拒。停用或移交後前 Owner 無法建立或重送；新 Owner 可建立。拒絕前後比對庫、稽核紀錄與候選索引。                      |
| 查詢群組對應庫 | 交易核對庫讀權與啟用狀態，LINE 群員資格失效則無法解析。跨庫、無角色、撤權及停用都回傳 404，讀取不觸發寫入。                                            |
| 讀取聊天室綁定 | Admin 可讀；Read 至 Maintain、無角色、跨庫、撤權及停用均遭拒。核對庫、綁定與收據不變。                                                                 |
| 提交聊天室綁定 | 核對庫管理權與群組設定人及其即時會員資格；跨庫、無權、停用與驗證失敗均不寫入。成功提交有一筆收據，合法重送無寫入。另有不同操作者的核准與消耗交易證據。 |
| 解除聊天室綁定 | 無管理權、撤權、跨庫及停用庫皆遭拒。合法管理者在 LINE 群員資格已失效時仍可解除綁定；重送保持原狀。                                                     |
| 記錄群組觀察   | 本機 HTTP Webhook 驗簽後記錄群組事實及候選索引。錯誤簽章、重送與舊事件均不改寫相關資料。群組觀察不會授予候選人庫讀權。                                 |

MINI App 的個人與組織庫建立均驗證重試保留原庫識別及歸屬，遭拒不導覽。既有瀏覽器測試經真實 HTTP 路由驗證聊天室申請及核准、提交與讀取綁定、群組入口及解除綁定。[建立矩陣](../../backend/internal/bootstrap/repository_test.go) · [聊天室授權矩陣](../../backend/internal/bootstrap/repository_test.go) · [MINI App 建立測試](../../frontend/miniapp/tests/repository_editors.test.tsx) · [瀏覽器整合](../../backend/internal/business/organization/internal/adapter/http/testdata/team_browser.py)

Milestone 的 HTTP、資料存放與版本規則已移入 Go `internal`。Issue 在同一筆 Firestore 交易提供權威狀態計數，Milestone 消費計數投影。Milestone 不再匯入 Issue 的應用 DTO 或 Firestore adapter。六項既有操作的測試仍涵蓋以舊工作庫範圍重試、撤權、隔離及拒絕後資料狀態。[Milestone 組裝](../../backend/internal/business/milestone/composition/milestone.go) · [Issue 計數](../../backend/internal/business/issue/internal/adapter/firestore/store.go) · [跨層測試](../../backend/internal/bootstrap/repository_test.go)

全庫架構封裝累計 16／21。本機逐操作驗收達 107／195，仍有 88 項待驗。正式 LINE、IAM 與訂閱端交付繼續獨立追蹤。依賴圖更新了剩餘模組及逐操作狀態。

## 全部業務模組封裝與授權批次

本輪完成 Issue、Discussion、Object、Attendance、Summary 封裝。全庫 21 個業務模組都納入架構檢查，新的業務目錄必須宣告公開或組裝邊界。組裝入口依程序入口與整合測試核准。公開業務套件只匯入標準函式庫或其他業務契約；檢查明列 Identity 的私有帳號規則及 Weather 的 LINE 入口所需依賴。正式業務模組間沒有指向對方私有 Go 套件的匯入，靜態模組圖無環。[套件邊界與組裝檢查](../../backend/tests/architecture/module_boundary_test.go) · [靜態模組圖檢查](../../backend/tests/architecture/module_cycle_test.go)

| 模組              | 契約與交易責任                                                                                                                                            |
| ----------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Issue、Discussion | 公開命令與查詢值不依賴 SDK。工作庫編號、標籤與里程碑驗證透過消費端注入的交易介面。Project 與統計使用來源擁有者提供的查詢。                                |
| Object            | 公開 Object、範本與來源快照保留業務資料。HTTP、文件擷取、Firestore 與 Pub/Sub 接線由 Object 組裝；Project 與 Journal 仍在自己的交易內向 Object 讀取快照。 |
| Attendance        | HTTP、LINE 及時區設定由組裝入口建立。其他業務模組沒有正式 Go 呼叫端，公開 HTTP 契約及 LINE 操作定義服務入口。                                             |
| Summary           | 私有工作保留租約、來源版本與結果。排程介面只傳遞工作識別、群組識別及重送鍵，HTTP worker、復原與發布仍重查各自的授權與工作狀態。                           |

Firestore 所有權檢查新增出勤子集合、留言、物件收據及範本、公用空間、庫編號與摘要群組。以 `organizations` 或 `repositories` 作為子集合路徑的用例仍由各子集合擁有者負責，父層資格由所屬模組的交易讀取介面提供。[所有權與依賴規則](../../backend/tests/architecture/dependency_test.go)

| 新增本機驗收                | 個別證據                                                                                                  |
| --------------------------- | --------------------------------------------------------------------------------------------------------- |
| Object 建立根物件           | Write、Maintain、Admin 可建立。只新增物件及收據，不消耗庫編號。跨庫、停用、撤權及同鍵不同內容均無寫入。   |
| Object 建立子物件           | 當前 Write 以上可在另一位作者的同庫父物件下建立。跨庫父物件遭拒；合法建立與重送保留父物件原有內容及版本。 |
| Discussion 編輯正文         | 作者仍須具庫讀權。非作者、撤權、停用、跨庫與舊版本均無寫入。成功更新正文及一筆修訂。                      |
| Discussion 更新分類         | Triage 以上可使用同庫標籤。跨庫標籤、撤權及非作者混入正文變更被拒。成功時正文保持原狀。                   |
| Discussion 修改留言         | 留言作者仍須具當前庫讀權。其他作者、跨庫、停用、撤權及舊版本均不變更留言與修訂。                          |
| Attendance 查詢審核群組     | 目前指定群組才列出。移除所有群組回傳空清單，撤銷審核資格後遭拒。                                          |
| Attendance 讀取審核內容     | 指定群組的審核者可讀；其他群組、一般申請人及撤權者遭拒。                                                  |
| Attendance 列出本人更正     | 個人列表按登入帳號隔離。審核權不會增加個人列表的可見範圍。                                                |
| Attendance 查詢本人更正狀態 | 僅申請人可讀狀態。其他帳號與已撤權審核者遭拒。四種出勤讀取前後的工作文件與收據相同。                      |
| Object 建立個人範本         | 登入帳號只能建立在自己的範本庫。不同帳號可使用相同請求鍵而不共用收據；匿名、停用及同鍵異文均無寫入。      |
| Object 修訂個人範本         | 僅範本擁有者可發布下一版。舊版保留；其他帳號、匿名、停用與過時版本均不改變範本、收據及已封存版本。        |
| Object 列出個人範本         | 同一帳號可續頁，其他帳號只能列出自己的項目且不可沿用游標，匿名與停用帳號遭拒。讀取前後範本與收據不變。    |

本機逐操作驗收達 119／195，仍有 76 項待驗。正式 LINE、IAM 與訂閱端交付繼續單獨追蹤。Repository 協作治理中的查詢協作關係仍欠正式產品入口及契約證據。[Object 與 Discussion 矩陣](../../backend/internal/bootstrap/repository_test.go) · [MINI App 討論與留言](../../frontend/miniapp/tests/repository_editors.test.tsx) · [MINI App 子物件](../../frontend/miniapp/tests/object_children.test.tsx) · [Attendance 查詢矩陣](../../backend/internal/business/attendance/internal/adapter/firestore/correction_read_authorization_test.go) · [MINI App 出勤流程](../../frontend/miniapp/tests/attendance_workflows.test.tsx) · [個人範本 HTTP 與交易矩陣](../../backend/internal/bootstrap/object_templates_authorization_test.go) · [MINI App 個人範本](../../frontend/miniapp/tests/object_templates.test.tsx)

## 出勤與 Project 跨層驗收

本批完成 25 項，本機進度由 119／195 增至 144／195。下列子測試分別執行正式 HTTP 路由與 Firestore 交易。出勤更正另外核對申請人名下的收據路徑。

| 操作             | 個別證據                                                                                                                       |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| 提出更正         | `submit` 驗證未打卡補登，交易同時保存申請與本人收據。其他群組、未完成時段、撤權及同鍵異文均無寫入。                            |
| 核准更正         | `approve` 驗證申請人不可自審。授權審核成功寫入班次、群組索引、狀態及稽核證據。不同群組與撤權重送均遭拒。                       |
| 駁回更正         | `reject` 驗證當前群組審核人可駁回且只改申請。自審、其他群組、後續撤回及撤權重送均無寫入。                                      |
| 撤回更正         | `cancel` 驗證只有申請人可撤回。審核人無代撤權限，已撤回的申請不可再核准。重送不改班次或稽核。                                  |
| 查詢日人數       | `daily_headcount` 驗證即時群員資格、臺北日期與同一人去重。拒絕及成功都無資料寫入，回應只含人數和時間。                         |
| 查詢本人群組     | `groups` 同時驗證舊清單與分頁。離開群組仍可查本人既有紀錄，其他帳號不可沿用原游標。                                            |
| 月摘要           | `monthly_summary` 驗證當月、指定群組及本人資料範圍。無本人資料的群組回傳零。                                                   |
| 列出紀錄         | `records` 驗證分頁完整性、跨帳號與跨群組游標拒絕、無資料群組的空回應。                                                         |
| 讀取紀錄詳情     | `record_detail` 驗證本人及正確群組，隱藏精確位置與原始事件。其他帳號與錯誤群組回傳 404。                                       |
| 建立空白專案     | `creation/blank` 驗證目的組織資格、收據和專案的交易一致性。跨租戶與撤權重送無寫入。                                            |
| 複製設定至新專案 | `creation/copy` 驗證雙端存取。複製產生獨立 ID，保留來源設定且不異動來源。                                                      |
| 修改正文         | `updates/body` 驗證建立者、當前資格與版本。正文及歷史同時更新，來源庫連結不變。                                                |
| 修改設定         | `updates/settings` 驗證建立者可保存欄位。非建立者、撤權、跨租戶及舊版本不寫入。                                                |
| 連結工作庫       | `updates/link` 驗證當前來源庫權限及目的專案資格。跨租戶來源與撤權不增加連結。                                                  |
| 解除庫連結       | `updates/unlink` 驗證建立者才可移除連結。工作庫與引用來源資料不變。                                                            |
| 修改項目進度     | `updates/progress` 驗證進度屬於 Project。成功後來源 Issue 仍為原狀態。                                                         |
| 列出項目         | `items/list` 驗證具有 Project 及來源庫讀權的成員可讀。失去任一資格即拒絕。                                                     |
| 加入項目         | `items/add` 驗證建立者與來源庫權限，同庫 Issue 才可引用，舊版本重送無寫入。                                                    |
| 移除項目         | `items/remove` 驗證建立者、來源庫權限與版本。成功只移除 Project 項目關聯。                                                     |
| 列出引用         | `references/list` 驗證失去來源資格後隱去來源內容，保留 Project 關聯。失去組織資格後拒絕。                                      |
| 加入引用         | `references/add` 驗證當前來源與專案資格、跨庫拒絕及冪等重送。                                                                  |
| 移除引用         | `references/remove` 驗證建立者於來源撤權後仍可清除關聯。非建立者、跨租戶與舊版本無寫入。                                       |
| 讀取驗收歷史     | `inspections/history` 驗證雙端可見性。任何一端撤權即拒絕，讀取不改寫驗收資料。                                                 |
| 提交驗收         | `inspections/submit` 驗證同時具有 Project 與來源讀權的成員可提交，重送回傳同筆結果，異文與撤權遭拒。有送件紀錄的引用不可移除。 |

[更正寫入矩陣](../../backend/internal/business/attendance/internal/adapter/firestore/correction_write_authorization_test.go) · [出勤讀取矩陣](../../backend/internal/business/attendance/internal/adapter/firestore/records_authorization_test.go) · [出勤前端](../../frontend/miniapp/tests/attendance_workflows.test.tsx) · [日誌出勤參考](../../frontend/miniapp/tests/journal_compose.test.tsx) · [Project 矩陣](../../backend/internal/bootstrap/project_source_authorization_test.go) · [Project 前端](../../frontend/miniapp/tests/projects.test.tsx) · [引用與送件介面](../../frontend/miniapp/tests/project_references.test.tsx)

### 執行期回呼與資料所有權

| 接線路徑                                                | 已核對的提交邊界                                                                                                                                                                                                                                                                                                      |
| ------------------------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Repository 統計 → Issue、Discussion、Milestone、Project | Repository 先查當前讀權，再傳入同一筆唯讀交易。各來源直接回傳自己集合的計數。Project 的計數接線只注入該查詢所需的儲存能力，沒有回到 Repository 權限查詢。[正式組裝](../../backend/internal/bootstrap/repository.go) · [統計交易](../../backend/internal/business/repository/internal/adapter/firestore/statistics.go) |
| Issue 更新 ↔ Milestone 讀取                             | Issue 寫入驗證里程碑存在於相同工作庫。Milestone 詳情讀 Issue 的狀態計數。兩個查詢各自終止於所屬集合，沒有重入彼此的用例。[Issue](../../backend/internal/business/issue/internal/adapter/firestore/store.go) · [Milestone](../../backend/internal/business/milestone/internal/adapter/firestore/milestones.go)         |
| Project → Repository 與來源模組                         | 來源預檢後，Project 交易重新讀取資格和來源，只有 Project 寫入項目、連結、驗收與變更歷史。HTTP 矩陣比對了本庫及其他庫的來源文件版本。[正式組裝](../../backend/internal/bootstrap/project.go) · [HTTP 與交易](../../backend/internal/bootstrap/project_source_authorization_test.go)                                    |
| Journal → Team、Project、Repository、Object             | 交易使用 Team 和 Repository 的資格讀取函式。Project 檢查在相同交易讀擁有者及專案文件。Journal 提交自己的日誌和收據。[正式組裝](../../backend/internal/bootstrap/journal.go) · [Journal 交易](../../backend/internal/business/journal/internal/adapter/firestore/store.go)                                             |
| Team、Organization、Enterprise ↔ Membership             | 資源模組啟動交易，Membership 交易回呼讀取資源狀態、Owner 版本或父層身分。成員資格由 Membership 寫入，企業與組織歸屬由 Organization 寫入。團隊變更測試使用過期資格核對提交遭拒。[治理組裝](../../backend/internal/bootstrap/server.go) · [團隊撤權測試](../../backend/internal/bootstrap/team_members_test.go)         |

此處紀錄已追蹤的接線與交易證據。其他待驗操作及正式 LINE、IAM、Pub/Sub 訂閱端交付仍按既有清單追蹤。

## 打卡入口與成員治理驗收

本批完成 18 項，本機累計 162／195。LINE 驗證使用簽章事件、受控資格回應與 Firestore Emulator。

| 操作                 | 個別證據                                                                                                         |
| -------------------- | ---------------------------------------------------------------------------------------------------------------- |
| 交換打卡連結         | `exchange` 驗證本人及當前群員資格。每張卡片、每位使用者只有一份請求。LINE 查驗後連結到期時，交易仍拒絕。         |
| 打卡預檢             | `preflight` 驗證當前群員、請求所屬帳號與定位需求。可執行的預檢不消耗收據或保存打卡。                             |
| 上班打卡             | `clock-in` 驗證本人、群員及新鮮位置。班次、不可變事件及收據一起保存，重送不增加紀錄。                            |
| 下班打卡             | `clock-out` 驗證同群、本人班次成功結束。其他帳號、撤權及過期位置不改班次、事件或收據。                           |
| 開始休息             | `break-start` 只更新本人同群班次，記錄休息起點並取消舊確認。拒絕及重送前後狀態一致。                             |
| 結束休息             | `break-end` 驗證本人的休息區間與事件序次。撤權、其他帳號與無效位置不產生事件。                                   |
| 確認休息             | `confirm-rest` 驗證已完成休息後可確認。請求重送保持原序次，撤權重送遭拒。                                        |
| 核發打卡入口         | `punch_menu` 驗證合法群組事件只核發五個已綁群組的短效動作。簽章錯誤、私訊及停用帳號不核發。                      |
| 核發請假入口         | `leave_menu` 驗證群組與有效身分。入口只保存短效連結，未提交請假或寫入出勤。                                      |
| 群聊看板             | `group_board` 驗證現任群員只讀取本群統計，回應無個人識別或事件證據。跨群及撤權不回傳看板。                       |
| 查詢本人的漏下班狀態 | `missing_clock_out` 驗證不揭露同群其他人或跨群班次。符合資格時僅核發下班入口，未直接修改出勤。                   |
| 團隊成員列表         | `list` 驗證管理者能力、一般成員的去識別化名單及上層資格撤回。讀取不改成員或稽核資料。                            |
| 設為一般成員         | `member` 驗證當前管理者可降級，成員資格與收據同時更新。其他租戶、一般成員、失去上層資格及舊版本無寫入。          |
| 設為 Maintainer      | `maintainer` 驗證正式父層管理者可提升角色，前端送出當前版本並刷新。拒絕及重送不新增收據。                        |
| 移除團隊成員         | `removed` 驗證撤銷狀態、版本及稽核一起保存。跨租戶與撤權後的請求遭拒。                                           |
| 建立企業             | `enterprise_creation_receipt` 驗證具有開通資格者建立企業及初始 Owner 會員。跨帳號、撤權及停用狀態的重送無寫入。  |
| 查詢企業             | `TestWorkspaceLifecycle` 核對成員與管理者的能力投影、外部帳號、停用及撤權。合法讀取不修改治理資源。              |
| 連結組織             | `attach_organization_requires_both_owners` 驗證雙端須同時具有 Owner 權限，停用亦拒絕。合法重送不更新組織或企業。 |

`revoked_capability_before_receipt` 重現團隊維護者被降為一般成員後，變更舊請求內容會先得到 `409`。Membership 現在先判斷當前權限再比較收據。撤權後相同及不同內容均回 `404`，其成員資料與收據維持原版本。合法操作者重用相同識別但提交不同內容仍回 `409`。

[打卡 HTTP 矩陣](../../backend/internal/business/attendance/internal/adapter/firestore/punch_authorization_test.go) · [LINE 出勤矩陣](../../backend/internal/business/attendance/internal/adapter/firestore/line_authorization_test.go) · [出勤前端](../../frontend/miniapp/tests/attendance_workflows.test.tsx) · [Membership 寫入交易](../../backend/internal/business/membership/internal/adapter/firestore/team_members.go) · [團隊 HTTP 矩陣](../../backend/internal/bootstrap/team_members_test.go) · [治理前端](../../frontend/miniapp/tests/governance_workflows.test.tsx) · [企業整合測試](../../backend/internal/business/organization/internal/adapter/http/routes_test.go) · [企業重送測試](../../backend/internal/business/enterprise/internal/adapter/firestore/provisioning_test.go)

## 範本與企業團隊指派驗收

本批完成 6 項，本機累計 168／195。

| 操作         | 個別證據                                                                                                                            |
| ------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| 建立庫內範本 | `object_template_mutations/create` 驗證 Write、Maintain、Admin 可建立同庫範本及收據。其他角色、其他庫、停用及撤權不寫入。           |
| 套用庫內範本 | `object_template_mutations/instantiate_repository` 驗證目標庫寫入權、同庫範本與父物件。成功保存物件來源及一筆收據，重送不改原物件。 |
| 套用個人範本 | `object_template_mutations/instantiate_personal` 驗證目標庫寫入權、本人範本、目前版本及同庫父物件。其他帳號、跨庫及撤權均無寫入。   |
| 組織團隊列表 | `organization_team_list` 驗證管理者可見已指派團隊，撤權後的成員無法取得團隊內容，其他租戶無法讀取名單。                             |
| 指派企業團隊 | `assign_enterprise_team` 驗證管理者與同企業範圍；未授權者無法建立連結。重送仍只有一筆指派，團隊及會員資格不變。                     |
| 移除企業團隊 | `remove_enterprise_team` 驗證管理者可刪除指派，非管理者或停用團隊無法修改。合法重送仍維持解除狀態。                                 |

[範本 HTTP 與交易矩陣](../../backend/internal/bootstrap/repository_test.go) · [範本前端](../../frontend/miniapp/tests/object_templates.test.tsx) · [組織及團隊 API 整合測試](../../backend/internal/business/organization/internal/adapter/http/routes_test.go) · [治理前端](../../frontend/miniapp/tests/governance_workflows.test.tsx)

## 組織、聊天室授權及維運驗收

本批完成 23 項，本機累計 191／195。當時四項 Repository 協作治理仍無正式入口，後續證據見下方驗收。

| 操作                         | 個別證據                                                                                                                                                                                 |
| ---------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 建立組織                     | `organization_creation` 驗證有效身分建立自己的組織，組織、初始 Owner 狀態和會員資格在同一交易提交。匿名與無效資料無寫入。                                                                |
| 組織 Owner 治理              | `TestOrganizationMultiOwnerGovernance` 驗證提升、降級、退出、版本競爭、最後有效 Owner 保護、失效凍結與獨立庫權。[整合驗收](../../backend/internal/bootstrap/organization_owners_test.go) |
| 發出邀請                     | `TestInvitationAuthorizationMatrix/issue` 驗證當前 Owner 私聊發出。群組、其他租戶及停用遭拒，合法事件重送沿用同碼。                                                                      |
| 接受邀請                     | `TestInvitationAuthorizationMatrix/accept` 驗證當代 Owner 的一次性邀請。交易提交目標組織的成員關係和稽核，其他組織無異動。                                                               |
| 撤銷邀請                     | `TestInvitationAuthorizationMatrix/revoke` 驗證 Owner 可取消未用邀請，其他租戶遭拒，撤銷後不可建立成員資格。                                                                             |
| 請求連結 Team                | `TestRoomApprovalAuthorizationMatrix/team/request` 驗證當前群員、唯一作業識別及 Team 目標，同鍵異文與撤權無寫入。                                                                        |
| 核准連結 Team                | `TestRoomApprovalAuthorizationMatrix/team/approve` 驗證指定人與指定版本；不同目標、無指定及撤權無寫入。                                                                                  |
| 請求連結 Repository          | `TestRoomApprovalAuthorizationMatrix/repository/request` 獨立驗證工作庫目標、群員資格、跨聊天室及重送。                                                                                  |
| 核准連結 Repository          | `TestRoomApprovalAuthorizationMatrix/repository/approve` 獨立驗證工作庫核准、指定版本輪替及拒絕後狀態。                                                                                  |
| 記錄團隊群組觀察             | `TestSignedTeamObservationWritesOnlyRoomFacts` 驗證簽章、加入、離開、舊事件及重送。只寫聊天室觀察，未開通團隊、工作庫或會員資格。                                                        |
| 啟用團隊管理                 | `enable_team_and_save_qualified_maintainer` 驗證 LINE、父層權限與群組指派。失敗不建 Team，成功保存啟用及群組連結。                                                                       |
| 指定初始 Maintainer          | `initial_maintainer_requires_parent_membership` 驗證受指定人須具父層資格。拒絕無 Team 或收據，合法啟用同時保存 Maintainer。                                                              |
| 提交團隊聊天室綁定           | `room operator approves and a different manager links the team` 驗證分人批准、管理者與即時群員。未核准、撤權及核准者代管均遭拒，重送保持資料狀態。                                       |
| 解除團隊聊天室綁定           | `manager can disconnect offline and old receipt cannot undo a later link` 驗證無權者不能解除，管理者失去 LINE 資格仍可解除，舊收據不能拆除後來的連結。                                   |
| 預備範本草稿                 | `TestTemplateDraftAuthorizationDoesNotPersist` 驗證認證主體與輸入，拒絕不觸及模型替身，成功不寫入範本或物件。                                                                            |
| 抽取文件候選                 | `TestCandidateExtractionRechecksRepositoryAccessBeforeProvider` 驗證具有當前讀權者可處理自己提交的文件。其他庫及撤權不呼叫外部服務替身，成功不保存物件或收據。                           |
| PDF 文字抽取                 | `TestPDFExtractionAuthorizesAndProcessesOnlyCurrentUpload` 驗證登入、來源及每次上傳範圍。MINI App 登出移除已呈現文字並忽略舊請求。另用本機 Poppler 擷取單頁測試文件。                    |
| 查詢群組指定                 | `TestOperatorCLILifecycle` 驗證指定的 channel 與群組，只輸出版本及指定人。其他 channel、群組與無效識別不讀取原資料。                                                                     |
| 指定聊天室設定人             | 同一 CLI 案例驗證指定人與稽核同一交易保存，缺參數與同鍵異文無寫入。                                                                                                                      |
| 撤銷聊天室指定               | 同一 CLI 案例驗證舊版本遭拒，成功刪除指定並保存稽核，重送不恢復已撤銷指定。                                                                                                              |
| 同步 LINE 導覽               | `TestLINENavigationRequiresTheConfiguredChannel` 驗證渠道不符時不發布。正確渠道在 HTTP 替身完成四個選單的內容、圖片、別名及預設項讀回。                                                  |
| 執行 Firestore 連線檢查      | `TestFirestoreConnectionCheckReadsOnlySelectedDocument` 驗證缺少專案、無效或不存在的文件不能確認讀取。合法文件檢查後所有文件版本不變。                                                   |
| 由站內帳號反查供應端 subject | `TestGroupMembershipResolvesOnlyActiveProviderBinding` 驗證當前帳號與供應端綁定，群員撤回、外部回應不符與外部服務失效均不授權，帳號與綁定無寫入。                                        |

[組織及團隊整合測試](../../backend/internal/business/organization/internal/adapter/http/routes_test.go) · [簽章邀請](../../backend/internal/business/membership/internal/adapter/firestore/invitations_test.go) · [兩類聊天室同意](../../backend/internal/bootstrap/room_approval_authorization_test.go) · [團隊群組觀察](../../backend/internal/bootstrap/line_extension_test.go) · [文件候選](../../backend/internal/business/object/internal/adapter/firestore/store_test.go) · [範本草稿](../../backend/internal/business/object/internal/adapter/http/drafts_test.go) · [PDF 後端](../../backend/internal/business/object/internal/adapter/http/document/pdf_text_extraction_test.go) · [PDF 前端](../../frontend/miniapp/tests/pdf_text_extraction.test.tsx) · [維運 CLI](../../backend/internal/business/authorization/internal/adapter/cli/operators_test.go) · [維運接線](../../backend/internal/bootstrap/maintenance_authorization_test.go) · [反查行為](../../backend/internal/bootstrap/identity_test.go)

### Repository 協作治理驗收

四項操作經正式 HTTP 路由、Identity 驗證、Bootstrap 接線與 Firestore Emulator 驗證。各操作有獨立子案例。完整的 MINI App 操作測試從儲存庫總覽進入，使用產生的 API client 觸發四項操作，核對版本、重試、CSRF 標頭及撤回結果。[HTTP 與 Firestore](../../backend/internal/bootstrap/repository_collaboration_test.go) · [前端流程](../../frontend/miniapp/tests/repository_editors.test.tsx)

| 操作         | 驗收案例                                              | 結果與狀態證據                                                                                                                                                       |
| ------------ | ----------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| 授予         | `grant`                                               | 現任 Owner 可對有效帳號授予庫角色，授權、索引及稽核同交易生效。未登入、非 Owner、其他庫、對擁有者授權、無效帳號、個人庫越級及 Admin 提升均拒絕。相同請求只提交一次。 |
| 查詢協作關係 | `query`、`query_pagination_and_insecure_cookie_write` | 現任 Owner 只取得該庫的直接授權及版本。非 Owner（含既有 Admin）無法讀名單。游標範圍隔離，分頁沒有重複帳號，唯讀查詢不改變資料。                                      |
| 變更角色     | `change_role`、`parallel_role_changes`                | 現任 Owner 可用正確版本改角色，稽核保存前後角色。非 Owner、其他庫、Admin 提升與舊版本均拒絕。同一版本的並行變更只有一筆成功及一筆稽核。                              |
| 撤回         | `revoke`                                              | 現任 Owner 撤回後，目標仍可讀取另外授權的庫，但無法再讀本庫。非 Owner、其他庫、舊版本均拒絕。撤回重送不改動稽核或之後重新授予的版本。                                |

`inactive_and_transferred_owner` 比對四項入口在庫停用及 Owner 移交後的結果。拒絕後逐筆重讀授權、庫、索引與稽核版本，確認沒有變更。Cookie 無 CSRF 的寫入遭拒，使用有效 CSRF 則可提交。新 Admin 委派與邀請接受的政策留待單獨定義。[Repository 協作規則](../design/repository.md#協作治理) · [公開契約](../../api/contract/repository/repositories.yaml)

本機逐操作由 191／195 增至 195／195，公開契約新增四項操作。21 個模組維持封裝，正式業務匯入圖仍有 40 條模組邊（含共用套件）、零跨模組私有匯入、零靜態模組循環。個人及組織 Owner 的授權決策在交易內完成，Identity 和 Organization 只提供交易讀取，Repository 提交自己的授權與稽核。正式 LINE、IAM 與 Pub/Sub 訂閱端交付仍須各自的環境證據。

## 全庫驗收

下列勾選與各批次的通過數字代表當次執行紀錄。要將目前工作樹標為通過，須取得同一份來源的成功執行證據，並核對實際命中的測試與子案例。[錄證與重驗](verification.md)

- [x] 核對未列入能力契約的背景工作、內部呼叫與入口。
- [x] 逐操作確定目標政策、關係、狀態限制及資料路徑。
- [x] 核對正式入口、交易內政策與各資源的資料所有權。
- [x] 核對契約、設計、後端與前端授權語意。
- [x] 驗證允許、拒絕、撤權、隔離及拒絕後資料一致性。
- [ ] 核對目前工作樹的全庫建置、靜態檢查、單元、整合及本機瀏覽器測試證據。
- [ ] 取得正式 LINE 渠道及正式 IAM 的驗收證據。
- [ ] 取得正式 Pub/Sub 訂閱端的交付證據。

## 本輪不變量驗證

| 操作                              | 授權依據與修正                                                                                                                     | 驗證證據                                                                                                                                                                                                 |
| --------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Repository 角色決策               | 六級角色與無授權者的每個權限分別指定預期值。矩陣從 6 種權限擴至全部 9 種，增加 OpenIssue、ParticipateInDiscussions、ManageLabels。 | [集中政策測試](../../backend/internal/business/authorization/roles_test.go)                                                                                                                              |
| 聊天室分人核准與提交              | 有效期自建立時刻起算，滿 24 小時失效。拒絕未生效的同意、空簽署人與缺少指定版本的委派。Firestore 指定文件的更新時間提供版本。       | [領域邊界測試](../../backend/internal/business/authorization/internal/domain/consent_test.go) · [交易測試](../../backend/internal/business/authorization/internal/adapter/firestore/approval_test.go)    |
| MINI App Bearer 身分與摘要 worker | 一個請求只能提供一個 Authorization 標頭。兩個入口均在身分查驗前拒絕重複標頭；worker 在解析工作前驗證服務身分。                     | [身分測試](../../backend/internal/business/identity/internal/adapter/http/identity_test.go) · [worker 測試](../../backend/internal/business/summary/internal/adapter/http/summarization/summary_test.go) |

本輪重新執行授權、Repository 與 Team 的 Firestore Emulator 測試，以及 Identity 與 Summary 的 HTTP 套件測試。上述證據涵蓋集中角色判定、分人同意及兩個 Bearer 入口。領域表中 22 項仍待完成跨層驗收；先前的 handler 敘述分數保留為歷史量測。
