# 群聊摘要

Summary 管理群聊訊息的摘要來源與產出工作。群組指令建立或取得工作，由背景 worker 生成並投遞。

## 操作與責任邊界

訊息、摘要工作與排程各用穩定識別處理重送。工作保存來源訊息 ID，並在投遞重試期間暫存生成結果。

[領域規則](#領域規則) · [摘要重送與訊息收回](#摘要重送與訊息收回) · [背景交付架構](../architecture/execution.md)

## 契約與驗證入口

[HTTP 契約](../../api/contract/summary/worker.yaml) · [實作與測試](../../backend/internal/business/summary/application/)

## 領域規則

- summaryJobs/{hash(eventID)}：Job 欄位。Sources 僅存訊息 ID，不複製原文；Result 僅暫存以供 Push 重試，工作結束清空 Result。

- 訊息以穩定 message ID 原子建立；命令以 event ID 原子建立工作；Cloud Tasks 也使用固定 task ID。佇列建立失敗回傳503，由 LINE 重送恢復。

[Summary 實作](../../backend/internal/business/summary/)

## 摘要重送與訊息收回

- 模型呼叫完成但結果尚未保存時若程序中斷，可能重新呼叫模型；不宣稱模型費用 exactly-once。不同摘要指令是不同工作，第一版沒有跨請求快取或頻率限制。

- 收到收回事件時覆寫為不含原文的 tombstone（保留48小時防止延遲原訊息恢復），清除實際採用該來源的結果。新結果保存時核對每則來源的編輯版本、撤回與到期狀態；推送前若群組版本變動，重查實際來源。舊結果缺版本資料時沿用群組版本檢查。群組世代變更仍使舊工作失效。 現行入口不接受「關閉摘要／開啟摘要」，也不會因這兩個指令切換版本或建立清理工作。worker 保留處理既有 purge 工作的相容分支；該分支清理較舊 Epoch 的訊息與工作子集合，不假設刪除父文件可連帶刪除。 發送前重查版本；已開始的外部 Push、已送出的 LINE 訊息或已提交給模型的請求無法藉由後續收回撤銷。

[摘要工作](../../backend/internal/business/summary/application/summarization/summary.go) · [資料保存](../../backend/internal/business/summary/adapter/firestore/summary.go)
