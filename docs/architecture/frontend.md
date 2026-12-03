# MINI App 前端架構

Next.js Pages Router 在建置時靜態匯出頁面，由 Go 服務提供檔案。頁面在瀏覽器恢復身分、解析路由並呼叫 API；伺服器端的授權結果決定可讀資料與提交結果。[頁面入口](../../frontend/miniapp/src/pages/) · [部署](deployment.md)

## Shell 與資源範圍

MiniAppLayout 為首頁與 MINI App 路徑掛載 SessionProvider，再掛載 OrganizationSelectionProvider。Shell 組合側欄、切換器與 RouteContent。個人首頁是獨立入口；企業、組織、團隊與儲存庫頁由對應業務模組載入。組織選取影響導覽候選，深層連結仍以路由中的具體資源識別向後端查詢。聊天室入口帶外部 Group ID，再解析本人可見的連結。[組裝](../../frontend/miniapp/src/shell/MiniAppProviders.tsx) · [組織選擇](../../frontend/miniapp/src/business/organization/OrganizationSelection.tsx) · [LINE 旅程](../design/model/line_interaction_model.md)

## 身分、查詢與寫入

Session 元件集中處理 LIFF、憑證與型別化 API client；業務模組透過 Session 發出請求。元件保存表單及本次查詢狀態，shared 提供通用 UI、取消及錯誤處理。以 Explore 為例，最新請求才能更新列表，空頁有游標時可續查，失敗顯示錯誤。本人變更或重新登入後須依新身分取得資源；撤權後以前一次顯示的操作提交，仍由後端拒絕。TeamActions 在寫入結果未知時保存原操作供重試。[Session](../../frontend/miniapp/src/identity/Session.tsx) · [請求生命週期](../../frontend/miniapp/src/shared/http/lifecycle.ts) · [團隊操作](../../frontend/miniapp/src/business/team/TeamActions.tsx)

## 工具頁面與交易測試

側欄的文件辨識從 [DocumentRecognition](../../frontend/miniapp/src/business/document-recognition/DocumentRecognition.tsx) 進入。候選辨識與批次重試由該功能管理，單筆儲存使用[物件編輯器](../../frontend/miniapp/src/business/object/useObjectEditor.tsx)。儲存庫物件列表自行載入清單；切換使用者或儲存庫會重建編輯狀態。[文件辨識測試](../../frontend/miniapp/tests/document_recognition.test.tsx)涵蓋候選覆核、重試與還原。

物件範本與 PDF 文字擷取分別位於 [object-templates](../../frontend/miniapp/src/business/object-templates/) 和 [pdf-text-extraction](../../frontend/miniapp/src/business/pdf-text-extraction/)。定位測試位於 [diagnostics/geolocation-test](../../frontend/miniapp/src/diagnostics/geolocation-test/)。專案引用行為查[來源與參照案例](../../frontend/miniapp/tests/project_references.test.tsx)，跨身分、治理、出勤的流程測試依功能放在 [Mini App 測試目錄](../../frontend/miniapp/tests/)。

## 大型業務元件的責任

盤點以業務目錄中行數較多的元件為起點，依近期變更和回歸案例判定責任是否可獨立演進。草稿、版本、重送鍵和離開保護若共同維護同一筆操作，保留在同一個擁有者。可獨立執行的查詢或可獨立改變的規則才拆出。

| 候選                         | 變更案例與決定                                                                                                           | 驗證                                                                                                                                    |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------- |
| 物件範本                     | 樹形顯示、移動及移除共用父子關係。樹操作獨立於編輯器，編輯與套用仍持有各自的原始重試內容。                               | [範本流程](../../frontend/miniapp/tests/object_templates.test.tsx)                                                                      |
| Project 項目與頁面           | 來源端點和選項轉換可獨立調整，已移至來源目錄。項目寫入與 Project 表單共用阻擋與版本協調，兩者各自保留原本的操作狀態。    | [來源與參照](../../frontend/miniapp/tests/project_references.test.tsx) · [Project 導覽](../../frontend/miniapp/tests/projects.test.tsx) |
| Issue、Discussion、Milestone | 離開確認、版本衝突與結果未知的重送必須見到同一份草稿。三種資源保留各自的編輯與權限規則，沿用共用請求生命週期與導覽保護。 | [儲存庫編輯器](../../frontend/miniapp/tests/repository_editors.test.tsx)                                                                |
| 物件編輯器                   | 父子編輯互斥，子項重送阻擋父項導航；失敗後仍須保留原子項識別和表單。編輯器保留同一個協調狀態。                           | [父子物件流程](../../frontend/miniapp/tests/object_children.test.tsx)                                                                   |
| Journal 表單                 | 出勤參考只讀選定群組及日期，不參與日誌送出的資料。其查詢和顯示已移到獨立元件；日誌步驟仍共用同一份草稿和送出狀態。       | [日誌撰寫](../../frontend/miniapp/tests/journal_compose.test.tsx)                                                                       |
| Organization 頁面            | 基礎權限有自己的版本讀取、確認和衝突復原，已移至獨立元件。頁面繼續管理成員與治理頁籤的共同選取。                         | [治理操作](../../frontend/miniapp/tests/governance_workflows.test.tsx)                                                                  |
| Repository 頁面              | LIFF 和 Canonical URL 解析已集中。頁面保留實際選取與導覽守門，避免切換工作庫時遺失尚未提交的草稿。                       | [儲存庫導覽](../../frontend/miniapp/tests/repository_navigation.test.tsx)                                                               |
