# LINE 互動標準

本標準是 LINE 一對一私聊、群組、Room 與 LINE MINI App 互動分配的唯一權威來源。業務領域擁有規則與資料；本標準擁有呈現方式、名稱、Action、路由與錯誤回覆的一致性。

LINE Adapter 必須將互動情境轉譯成既有業務用例；用例的 Actor、Resource、Action 或 Query、Authorization、State、結果與 Event 遵循[用例設計概念](../design/domain_rules.md#用例設計概念)。LINE 使用者、群組、Message、Postback、畫面可見性及客戶端輸入本身都不是業務授權證據。

每個 Messaging API Webhook、Message、Template、Quick Reply、Rich Menu、Postback、LIFF 或 MINI App 入口都必須能追溯到其互動目的與用例結果：

- 業務 Command 必須辨識 Actor、Resource 與 Action，由後端判斷 Authorization 與 State，成功提交後才記錄適用的 Event。
- 業務 Query 必須辨識 Actor、Resource 與 Query，由後端判斷 Authorization；不得為形式完整而修改 State 或產生 Event。
- Push、Reply 與畫面結果必須源自用例結果或已成立的 Event；Message 本身不得冒充業務 Event。
- Rich Menu 切換、返回及頁面導覽必須明列為互動操作；沒有業務狀態轉移時不得虛構 Resource 變更或領域 Event。
- 同一用例經私聊、群組或 MINI App 觸發時必須共用業務規則，只允許呈現與互動情境不同。

## 互動分配

選擇介面時必須先判斷互動目的，再選擇 LINE SDK 原生型別。

| 互動目的                                           | 必須使用                | LINE SDK 型別                               | 不得用於                           |
| -------------------------------------------------- | ----------------------- | ------------------------------------------- | ---------------------------------- |
| 純通知、結果與錯誤                                 | Text                    | `TextMessage`                               | 選項清單、資源入口、統計看板       |
| 暫時性選項與對話引導                               | Quick Reply             | `QuickReply` + `TextMessage`                | 永久導航、長期資源清單             |
| 單一資源操作與表單入口                             | Buttons Template        | `TemplateMessage` + `ButtonsTemplate`       | 多筆同類資源、二元確認             |
| 二元決策、審核與確認                               | Confirm Template        | `TemplateMessage` + `ConfirmTemplate`       | 三個以上選項、一般導航             |
| 多筆同類資源選擇                                   | Carousel Template       | `TemplateMessage` + `CarouselTemplate`      | 純統計、異質功能集合               |
| 多筆圖片資源選擇                                   | Image Carousel Template | `TemplateMessage` + `ImageCarouselTemplate` | 無圖片或圖片不影響選擇的資源       |
| 結構化資訊、統計看板或原生 Template 無法呈現的內容 | Flex                    | `FlexMessage`                               | 原生 Template 已能完整滿足的互動   |
| 固定功能入口                                       | Rich Menu               | `RichMenuRequest`                           | 暫時流程、查詢結果、動態資源       |
| 複雜表單、查詢與編輯                               | LINE MINI App           | LIFF／Web UI                                | 可由一個原生訊息動作完成的簡單操作 |
| 圖片區域操作                                       | Imagemap                | `ImagemapMessage`                           | 一般按鈕、純裝飾圖片               |

`TemplateMessage` 是 Buttons、Confirm、Carousel 與 Image Carousel 的傳輸外殼，不是獨立的互動目的。

## 選擇順序

1. 沒有使用者選擇且內容是通知、結果或錯誤時，使用 Text。
2. 選項只服務當前對話步驟時，使用 Quick Reply。
3. 一個資源或表單入口使用 Buttons Template；只有兩個互斥決策時使用 Confirm Template。
4. 多筆同類資源使用 Carousel；圖片是辨識資源的主要資訊時使用 Image Carousel。
5. 原生 Template 無法表達必要的結構或統計時才使用 Flex，並在「Flex 例外」記錄原因。
6. 長期固定入口使用 Rich Menu；需要複雜輸入、查詢或編輯時開啟 MINI App。
7. 點擊區域必須由圖片位置決定時才使用 Imagemap。

## Action

| Action                 | 使用時機                                             | 必要欄位與限制                                           |
| ---------------------- | ---------------------------------------------------- | -------------------------------------------------------- |
| `MessageAction`        | 使用者需要在聊天室看到送出的文字，且文字是已登錄指令 | `Label` 使用顯示詞彙；`Text` 使用命令詞彙                |
| `PostbackAction`       | 結構化選擇、分頁、切換或不應出現在聊天室的操作       | `Data` 使用 URL query encoding；必須只有一個 `action`    |
| `UriAction`            | 開啟 HTTPS 或 LIFF 入口                              | Label 描述目的；URI 必須由可信設定與經驗證的資源 ID 建立 |
| `DatetimePickerAction` | 使用者選擇日期或時間且不需要完整表單                 | 必須指定 mode、範圍與 postback action                    |
| `RichMenuSwitchAction` | 切換已發布的 Rich Menu alias                         | alias、label 與回復策略必須固定並受測試保護              |

領域 Adapter 可以直接建立符合本標準的 LINE SDK 原生型別。不得建立第二套 Message、Template、Action 或路由抽象；跨領域共用只限無業務語意的傳輸驗證與發送能力。

## 初始開發階段的 Rich Menu 資源管理

- 現行[選單定義](../../backend/internal/transport/line/navigation/rich_menu.json)與[圖片](../../assets/line/richmenu/)是內容的唯一權威來源。內容與遠端圖片一致時重用既有選單，不重建或重傳。
- 僅刪除 `managed-rich-menu-*` 命名空間內的過時選單，以及指向本系統選單但已不在現行定義中的 Alias。現行 Alias 若指向非本系統選單，必須停止，不得接管。
- 重置不保留舊選單的個別使用者連結。開發或測試 Messaging channel 可在確認無保留需求後重置；`LINE_MINI_APP_ENV` 僅選擇 MINI App 設定，不代表 Messaging channel 的環境。
- 同步前以 LINE 官方 token 驗證端點核對 access token 所屬 channel ID 與 `LINE_MESSAGING_API_CHANNEL_ID` 一致；不一致時不得寫入。現行使用的長效 token 支援此核對，變更 token 類型前須重驗官方端點。
- published Messaging channel 若需刪除既有選單或 Alias，必須先確認使用者綁定是否須保留，並依[治理授權](governance.md#授權與決策)核准重置。同步工作預設拒絕刪除；獲准時才設定 `LINE_RICH_MENU_RESET_ALLOWED=true`。無需刪除的相同內容同步可直接執行。
- 現階段不建立舊 Alias 對照、使用者批次遷移或多版本選單狀態。只有實際使用規模、相容性承諾、資料保留需求或正式營運風險成立時，才重新評估這些機制。
- 選單同步僅透過受控發布工作執行，並行發布由發布鎖排除；直接執行同步命令前須先確認沒有其他發布者。

## 一對一與群組

- 一對一私聊承載個人資料、個人紀錄、邀請、建立與管理入口。
- 群組承載群組範圍操作、群組統計與群組共同可見結果。
- 需要個人隱私的群組操作必須引導至一對一私聊或經授權的 MINI App。
- 需要群組資源的 URI 必須由已驗證的群組對應取得資源 ID；畫面是否顯示不是授權證據。
- Room 未有明確業務規則與測試前不得視同群組。
- LINE Group 與 Room MUST 僅作為互動情境；MUST NOT 將其視為 Repository、tenant、業務資源或權限授予。
- 群組與 Room MUST NOT 公開個人、出勤、成員資格、授權或其他敏感資料，除非用例明確授權該受眾與揭露範圍。
- 同一能力跨一對一與群組時必須使用一致且能辨識情境的功能名稱，例如私聊使用「我的出勤」、群組使用「出勤」。

## 命名與標籤

- 顯示名稱描述使用者目的；命令文字可以較短，但同一入口不得出現多個顯示名稱。
- 操作標籤使用動詞加受詞，例如「填寫請假」、「開啟組織」、「查看工程」。
- 建立、查看、編輯、審核、確認、取消與返回必須使用一致動詞。
- `AltText` 必須描述訊息目的，不得只寫「選單」或「訊息」。
- 群組與一對一的同名操作必須具有相同業務語意；不同語意必須使用不同名稱。

目前核准名稱如下：

| 功能             | 顯示名稱 | 命令或 action                    |
| ---------------- | -------- | -------------------------------- |
| 個人出勤歷史     | 我的出勤 | `出勤紀錄`／`attendance-history` |
| 群組出勤統計     | 出勤     | `出勤`                           |
| 打卡操作選擇     | 打卡     | `打卡`                           |
| 開始上班         | 上班     | `clock-in`                       |
| 結束下班         | 下班     | `clock-out`                      |
| 開始休息         | 休息開始 | `break-start`                    |
| 結束休息         | 休息結束 | `break-end`                      |
| 確認本班休息紀錄 | 確認休息 | `confirm-rest`                   |
| 支援作業指引     | 支援     | `support`                        |
| 請假表單         | 請假     | `請假`                           |
| 補卡表單         | 補卡     | `補卡`                           |
| 既有班次更正     | 更正     | `更正`                           |
| 群聊摘要         | 摘要     | `摘要`                           |
| 組織建立         | 建立組織 | `建立組織`                       |
| 企業建立         | 建立企業 | `建立企業`                       |
| MINI App         | MINI App | `miniapp`                        |

「定位」是上班、下班等打卡操作的驗證條件，不是功能名稱，也不得用來概括請假、支援、補卡或更正。支援只提供作業指引；不得命名為「轉場」，也不得暗示會自動轉移、結束或新增班次。「補卡」處理遺漏的打卡或班次，「更正」處理既有班次的錯誤時間；兩者可以共用補正與審核核心，但入口、標籤及引導不得合併。

## 路由與資源識別

- 文字命令與 postback action 必須在 `transport.Handler` 宣告，啟動時不得重複。
- Postback 必須以 `url.Values` 編碼並由 `ParsePostback` 解析；每個領域只驗證自己宣告的參數。
- URI 必須由可信的 `appURL` 與已驗證的資源 ID 建立，不得拼接未驗證的使用者輸入。
- 同一能力在 Message、Template、Rich Menu 與 MINI App 中必須使用同一個 action 名稱與資源 ID 格式。
- 分頁、月份、群組與其他選擇狀態放在 postback data；授權仍由業務 Adapter 或用例重新驗證。

## 錯誤與結果

- 可直接向使用者說明的通知、成功、拒絕、無資料、設定缺失與可修正錯誤使用 Text。
- 重試中的 Webhook 或外部服務失敗必須保留既有 HTTP 重試語意；不得先回覆成功訊息。
- 錯誤文字必須指出結果、是否有寫入及下一步；不得暴露 token、內部錯誤或資源存在性。
- 同一錯誤語意在一對一、群組與不同入口使用相同核心文字，僅加入必要的情境指引。

## Flex 例外

Flex 只允許下列已證明無法由原生 Template 完整表達的案例。新增例外必須先更新本表，記錄具體限制與替代方案。

| 實作                                                          | 原因                                                 | 原生 Template 的限制                                           |
| ------------------------------------------------------------- | ---------------------------------------------------- | -------------------------------------------------------------- |
| `transport/line/navigation.groupWelcome` 群組加入             | 同時呈現聊天室協作狀態、可用入口與重新取得選單的方式 | 本卡將公開情境說明與登入後操作分區呈現，按目前連結狀態配置動作 |
| `business/attendance/adapter/line.historyResultCard` 月度結果 | 同時呈現多項統計、逐日明細、狀態說明與月份／分頁操作 | Buttons 與 Carousel 無法在單一訊息內保持統計層級與可讀明細     |
| `business/attendance/adapter/line.groupStatus` 群組出勤統計   | 同時呈現上班、休息、已下班人數與資料時間、計算範圍   | Text 缺少結構層級；Template 無法清楚呈現統計看板               |

## 禁止事項

- 各業務領域不得自行建立不同的互動分配標準。
- 不得重複封裝 LINE SDK Message、Template 或 Action 型別。
- 原生 Template 可以完整滿足需求時不得使用 Flex。
- 不得以 Text 貼上 URL 取代 Buttons 或 Carousel 的資源入口。
- 不得以 Flex 模擬 Quick Reply、Buttons、Confirm、Carousel 或 Image Carousel。
- 不得建立只有轉送、重新命名或複製欄位的互動抽象層。
- 不得因介面方便而移動業務規則、授權或資料一致性責任。

## 驗證

- 架構測試必須拒絕未記錄的 Flex 使用及 LINE SDK 越界依賴。
- 每個 Message／Template 建構測試必須確認具體 SDK 型別、顯示名稱、Action、Payload、適用情境與 URI 資源範圍。
- Webhook 測試必須確認命令與 postback 唯一、無效參數不被處理、私聊與群組規則不互相越界。
- MINI App 實機驗收與 Webhook mock 證據必須分開記錄。

## 平台整合責任

- SHOULD centralize shared LINE platform capabilities.
- SHOULD NOT introduce duplicate ownership of LINE commands or postback actions.
- SHOULD NOT introduce independent LINE Messaging API clients outside approved composition boundaries.
- SHOULD NOT treat provider acceptance as proof of message delivery or user receipt.

## 選單素材

素材名稱、圖片尺寸、格式與點擊區域須與實際消費端一致。建置副本從同一來源產生；有變更時須驗證選單產物與容器建置輸入。獲授權發布前須確認可恢復前版。
