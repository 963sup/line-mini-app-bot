# 前端規範

MINI App 使用 Next.js Pages Router、React 與靜態輸出。前端負責呈現、互動、即時輸入回饋與必要的頁面狀態；授權與權威業務判斷由後端完成。

## 結構

- `business/` 按業務能力組織頁面與互動。
- `identity/` 擁有登入、Session 與身分切換生命週期。
- `platform/` 封裝 LINE 等平台 SDK。
- `shared/` 只放真正跨功能且不擁有業務規則的能力。
- `shell/` 擁有共用頁框與導航。
- `pages/` 只負責路由組裝。

## 命名

- TypeScript 變數、函式與屬性識別字使用 `camelCase`，例如 `repositoryId`。
- React 元件使用 `PascalCase`，例如 `ServiceSidebar`。
- 外部契約欄位與框架約定的名稱依各自的來源，例如 Next.js 的頁面路徑。

## 資料與狀態

- 使用產生的 API client，不自行維護第二份 DTO 或錯誤碼。
- 身分、資源範圍或查詢條件改變時，取消舊請求並拒收遲到回應。
- 不把可由 props、查詢結果或渲染推導的值另存成 state。
- 寫入操作要區分成功、拒絕、可重試失敗與結果未知；不得因 timeout 自動假設未提交。
- 表單需保留可修正輸入，分清未填、清除與未變更。

## 瀏覽器生命週期

React Strict Mode 下 effect 必須可清理且不重送副作用。離頁、登出、身分世代改變與 BFCache 恢復時，需取消或重新驗證相關工作。定位 watcher、timer、subscription 與 request 都必須有對稱清理。

## UI 與可用性

畫面必須回答使用者目前範圍、操作對象與下一步結果。載入、空資料、失敗、無權限與成功狀態不可混用。鍵盤、焦點、標籤、錯誤提示與非滑鼠操作必須可用；圖表的重要數值不能只靠 hover。

## 驗證

前端變更至少執行 TypeScript 檢查與相關測試。路由、靜態資產或建置設定變更需驗證 production build；LINE 登入、瀏覽器權限與真實裝置行為須另外驗收。

## 前端實作邊界

- MUST 維持 TypeScript strict。外部 `unknown` 輸入須先縮窄；不得用 `any`、未驗證的斷言或抑制註解繞過契約與狀態檢查。
- MUST 透過 `@repo/api-client` 與產生型別存取 API；具展示語意的模型留在功能內。授權、計算、狀態轉換與持久化責任屬於後端。
- MUST 清除越權或已離開範圍的私有資料，並保留未知寫入的原請求與冪等識別。讀取清單成功或前端預測不能確認先前寫入結果。
- MUST 使用共用主題 token 表達已有的視覺角色。功能特有的樣式與行為由功能擁有，透過公開介面組合 shadcn/ui 和共用元件。
- SHOULD 使用符合行為、無障礙及響應需求的現成元件與 Tailwind utilities。替換元件或新增依賴依[工程規範](engineering.md#最低必要複雜度)評估，新增替代 UI 元件庫仍須取得授權。
- MUST NOT 直接修改官方 shadcn/ui 元件來源。MUST NOT 在靜態匯出應用依賴逐請求的伺服器執行或以 Next.js API 路由替代後端。
