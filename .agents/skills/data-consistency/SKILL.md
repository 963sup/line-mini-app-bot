---
name: data-consistency
description: 驗證 Firestore 交易、併發控制、冪等性、事件重送及部分失敗下的資料不變條件。
---

## 任務與範圍

依 docs/architecture/persistence.md 找寫入擁有者、交易讀集與寫集、版本或租約、外部副作用與事件收據。

## 執行

以 Summary 租約接手為例，安排兩個 worker、重複事件及提交後交付失敗。使用 docs/workflows/verification.md 的 emulator 流程，固定事件 ID、初始版本與交錯順序，再重讀持久化狀態。

## 證據與停止條件

對照每次提交、重試後的記錄數、版本、待送事件及副作用次數。所有交錯均維持業務不變條件才通過。emulator 不可用時以 fake 驗證應用決策並列出交易隔離缺口。
