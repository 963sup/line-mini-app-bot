# 操作執行與交付

同步 HTTP 從契約路由進入 Handler，驗證操作者並轉譯輸入，再由 Application 協調授權、Domain 規則及資料讀寫。Query 回傳可見投影；有跨文件不變條件的 Command 由持久化 Adapter 在交易中重新核對資格、版本與目前狀態。回應只描述已知結果。連線在提交後中斷時，具收據的操作可重送同一識別確認原結果。[公開契約](../../api/contract/openapi.yaml) · [交易邊界](persistence.md)

## Webhook 與背景工作

LINE Transport 驗簽後逐件分派。Observer 記錄外部平台事實，Command Handler 可執行用例，Reply 在處理後交付。批次失敗可能重送已處理事件；各寫入依自身水位、識別或收據處理。[LINE 分派與重送](line.md)

摘要請求先保存工作，再排程 Cloud Tasks 呼叫具身分驗證的 worker。工作取得租約、核對來源有效性、保存生成結果及推送進度。排程或交付失敗依工作狀態重試，輪巡補處理待辦。物件數量異動啟用外部投遞時，交易同時寫入 outbox；提交後發布 Pub/Sub，確認遺失可能重複送達，消費方依事件識別去重。[內部契約](../../api/contract/internal_openapi.yaml) · [事件與投遞契約](../design/event_model.md)

## 失敗與恢復

同步請求的 context 傳遞至儲存與外部 client；批次 Webhook 有整體 deadline，背景執行另有租約與重試窗口。拒絕、版本衝突、供應端暫時不可用、結果未知應分別呈現。排查時區分業務提交、任務排程及供應端接受三個時點，依請求或工作識別核對紀錄。[可觀測性](../operations/observability.md) · [狀態轉換](../design/state_transition.md)
