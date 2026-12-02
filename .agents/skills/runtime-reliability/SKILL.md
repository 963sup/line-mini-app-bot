---
name: runtime-reliability
description: 診斷正式環境異常、部署驗收與故障恢復，追蹤 Cloud Run、Cloud Tasks、Pub/Sub 和 LINE 交付。
---

## 任務與範圍

依 docs/workflows/release.md 與 docs/architecture/execution.md 確認 revision、時間窗、影響範圍及最後健康版本。

## 執行

從 Metrics 比較錯誤率、延遲與 backlog，依 request 或 event ID 串接 Logs、Traces、worker 嘗試及 LINE 回應。以 Summary 區分排程、租約、生成與推送。依治理流程核對候選流量、恢復或回滾。

## 證據與停止條件

保存查詢條件、時間窗與恢復前後指標，確認新請求成功及積壓消退。缺少雲端讀權時，可依有時間戳的去識別日誌重建已觀察事件。發布閘門測試能驗證選擇候選與恢復的程式規則；正式事件時間線和恢復狀態須有該次發布的證據。
