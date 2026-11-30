# 0005 業務身分、授權與庫內內容模組

狀態為 Accepted。2026-11-30 專案維護者核准以五個業務模組實作首條用例。後續產品政策依各領域設計核定。

## 背景與選擇

基準 main 24b616cd。當時平台驗證器傳遞 LINE subject；Repository Firestore adapter 分別實作 labels、milestones、wiki。Issue 及 Discussion 使用 Repository 定義的分類型別，架構測試明列例外。維持集中管理可少改接線，但改動分類會波及無關庫用例。集中於 Platform 則令技術層承擔資格、命名與版本政策。拆微服務將引入跨服務一致性成本。

採用[五個領域模組與公開協作邊界](../architecture/boundaries.md#目標模組與資料所有權)。保留資源路徑、部署及原有六邊形結構；分拆的理由是每項政策具有可識別的唯一寫入端。設計依據見 [GitHub 對照](../references/github_resources.md)。

## 遷移與驗收

1. 依開發期基準，從空白 Emulator 建立帳號、會員及資源。驗證同 provider 的兩個入口解析至同一平台 UserID，Owner 與 Creator 引用正確，服務主體與使用者無碰撞。身分抽取不需要搬遷或還原既有資料。
2. 在原用例旁比對新授權決策，覆蓋個人庫、組織庫、世代失效、撤權及交易重試。預期以外決策差異為零再切換；移除舊判定。不得雙寫成員關係。
3. 分別抽出 Label、Milestone、Wiki 儲存與用例；先保持 URL、Firestore 路徑及回應。Issue／Discussion 改走分類驗證 Port。每次只切換一個寫入端，回退只切回原接線。新欄位與退役功能另行設計契約相容性。
4. 核對能力清冊所有既有操作、執行架構與 Firestore emulator 併發測試。驗收為零新增跨域 adapter import、零遺留分類型別例外、既有 API 測試全過；出勤與其他既有功能保留。

## 實作收斂

三個庫內內容模組只消費已授權的庫範圍，分類驗證直接參與呼叫端交易。Repository 仍提供資源識別格式、可安全表示的數值上限與有效庫權；Identity 的 LINE adapter 負責 provider 綁定及拒絕語意。跨域測試留在組裝層，Wiki 修訂上限由 Domain 測試驗證。[依賴與資料所有權](../architecture/boundaries.md#業務套件的實際匯入) · [跨庫分類整合測試](../../backend/internal/bootstrap/classification_test.go)

主要風險為錯綁帳號、權限擴張、分類競爭與版本歷史分叉。未決項目為建立者退出後的里程碑交接權責。完成決策前維持原資格限制。架構測試基準見 [依賴測試](../../backend/tests/architecture/dependency_test.go)，契約基準見 [能力清冊](../../api/contract/capabilities.json)。

聊天室提名及委派同意授予一次連結資格，歸 Authorization 保存。Team 與 Repository 各自決定資源可否連結，並將現行交易傳給 Authorization 以核對及消耗提名。營運 CLI 與 HTTP 申請共用同一份提名資料，CLI 保留獨立的 IAM 信任邊界。這個拆分保留現有文件鍵、重送收據及撤權時點。[聊天室連結授權](../design/authorization.md#聊天室連結授權)

成員資格查驗由 Membership 讀取關係和資格世代，資源生命週期由 Enterprise、Organization 或 Team 在呼叫端交易提供。Organization 擁有既有 Owner 狀態文件，邀請交易向它取得版本。這個安排保留原有撤權和邀請失效時點，也讓保存路徑只由資料所有者管理。[交易內的事實來源](../architecture/boundaries.md#交易內的事實來源)
