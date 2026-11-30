# 操作執行與交付

同步 HTTP 從契約路由進入 Handler，驗證操作者並轉譯輸入，再由 Application 協調授權、Domain 規則及資料讀寫。Query 回傳可見投影；有跨文件不變條件的 Command 由持久化 Adapter 在交易中重新核對資格、版本與目前狀態。回應只描述已知結果。連線在提交後中斷時，具收據的操作可重送同一識別確認原結果。[公開契約](../../api/contract/openapi.yaml) · [交易邊界](persistence.md)

## Webhook 與背景工作

LINE Transport 驗簽後逐件分派。Observer 記錄外部平台事實，Command Handler 可執行用例，Reply 在處理後交付。批次失敗可能重送已處理事件；各寫入依自身水位、識別或收據處理。[LINE 分派與重送](line.md)

摘要請求先保存工作，worker 取得租約、核對來源、保存生成結果與推送進度。恢復路徑見[摘要工作恢復](#摘要工作恢復)。物件的外部發布走[數量事件投遞](#數量事件投遞)。[內部契約](../../api/contract/internal_openapi.yaml) · [事件與投遞契約](../design/event_model.md)

## 失敗與恢復

同步請求的 context 傳遞至儲存與外部 client；批次 Webhook 有整體 deadline，背景執行另有租約與重試窗口。拒絕、版本衝突、供應端暫時不可用、結果未知應分別呈現。排查時區分業務提交、任務排程及供應端接受三個時點，依請求或工作識別核對紀錄。[可觀測性](../operations/observability.md) · [狀態轉換](../design/state_transition.md)

## 數量事件投遞

伺服器運行期間每分鐘最多投遞 50 筆至設定的 Google Cloud Pub/Sub 主題，發布成功才移除待送紀錄。發布失敗會保留事件供重試。並行執行或回應遺失可能重送，訂閱端應依訊息屬性 `eventId` 防重。實例停止或無 CPU 時，待送資料留待實例恢復運行後處理。

數量事件分頁依文件 ID 輪巡，在嘗試發布前保存目前頻道的游標。單筆內容損壞、發布失敗或確認遺失時保留該筆，繼續其他事件；游標走到底後再從頭重試。同一事件重送沿用相同 eventId。

## 摘要工作恢復

Summary 以原 job 作為持久化的工作意圖。正常請求經 Cloud Tasks；伺服器另輪巡本頻道既有工作，對超過兩分鐘且沒有有效租約的 pending 工作沿用原 Claim、版本檢查與 Push retry key 執行。重啟後沿用 Firestore 游標。過期未完成的工作在 Claim 時標記 expired；未遭處理即被 TTL 移除的工作仍須依外部監控辨識。重複收到相同訊息收回事件時，既有 tombstone 阻止群組版本重複增加，交易後仍會重試清除來源快取。
