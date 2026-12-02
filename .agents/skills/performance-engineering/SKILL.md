---
name: performance-engineering
description: 以 Benchmark、Profiling 與前後對照驗證 CPU、Memory、Latency、Throughput 及 Firestore 查詢成本。
---

## 任務與範圍

先指定工作負載、改善目標與不可退化指標。純 Next.js 初始載入交由 next-bundle-optimizer。

## 執行

沿 docs/workflows/verification.md 的本機資料路徑效能基準，固定機器、資料量、快取及並行度，暖機後交錯重跑前後版本。記錄吞吐、延遲分布、讀寫量，用 Go benchmark 與 pprof 定位 CPU 或配置熱點。

## 證據與停止條件

附樣本數、離散程度、單位與正確性結果。成本推算列出計價假設；改善超過波動且護欄通過才宣稱淨效益。無 profiler 時先比時間與操作數；無相同環境時停止版本比較。
