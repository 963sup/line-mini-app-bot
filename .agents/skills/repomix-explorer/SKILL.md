---
name: repomix-explorer
description: 為交接、比對或指定交付建立 Repomix 來源包。輸入為來源工作樹及明確的檔案範圍。
---

# Repomix 來源打包

1. 依[開發流程](../../../docs/workflows/development.md#repomix-來源範圍)列出要交付的檔案，排除憑證及私人資料。指定工作樹與基準 SHA。只有明確需要完整來源包時才使用 `scripts/tooling/repomix_full.sh`。
2. 從儲存庫根目錄執行 `scripts/tooling/node.sh node .cache/codex-mcp/repomix/bin/repomix --include '<paths>' --style xml --parsable-style --output '<temporary-output>'`。用 XML parser 讀回產物，檢查封裝內的檔案清單及與工作樹內容的一致性。測試、fixture 和生成消費端如有必要，對照忽略規則並逐項查驗。
3. 交付產物位置、來源 SHA、範圍、遺漏和驗證結果。重用時依[查核結果重用規則](../../../docs/workflows/development.md#重用查核結果)核對內容，包含相關未提交與未追蹤檔。資料變動時重新打包。驗證完成後清除本次建立的暫存來源副本，保留交付檔。
4. 工具不可用且任務只需比對或交接證據時，交付原始路徑及必要片段。若指定交付 Repomix 產物，回報缺少的工具與尚未交付的產物。
