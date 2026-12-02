---
name: docs-governance
description: 審查、撰寫或整併專案文件。適用於規格與實作漂移、文件責任重疊、導覽失效，以及文件或規範同步。
---

# 專案文件治理

從讀者要完成的事情開始。輸入可以是一個問題、一段操作說明、一組頁面或 Git 差異。輸出依任務而定：審查交付附證據的發現；更新交付權威頁面的最小修改及驗證結果。

## 按需參考

遇到需要專門方法或工具的問題時，再讀相應指南。相對路徑從指南目錄解析，工作範圍與操作授權依當次任務判定。

| 任務 | 完整流程與固定來源 |
| --- | --- |
| 編寫、審查、STE lint／改寫、治理指引、大型分片稽核、代理分工與修復規劃 | [技術文件工具箱](upstream/technical-documentation/guide.md) · [上游版本](https://github.com/vincentkoc/dotskills/tree/32d5dd47ad097b852be369fddff6749b7db6c07a/skills/technical-documentation) |
| 架構盤點、概念模型、失敗模式、ADR 與文件模板 | [架構文件指南](upstream/document-architecture/guide.md) · [上游版本](https://github.com/soderlind/skills/tree/ba09e3b76bfd779c218e07365ceff318b5bf6743/skills/document-architecture) |
| Diátaxis 四類文件、讀者目標與提綱設計 | [文件撰寫指南](upstream/documentation-writer/guide.md) · [上游版本](https://github.com/github/awesome-copilot/tree/2824beb742e016ff49afa323849982ffadecbf67/skills/documentation-writer) |
| 唯讀漂移掃描、嚴重度、反證、覆蓋缺口與修正交接 | [同步稽核指南](upstream/docs-sync-audit/guide.md) · [上游版本](https://github.com/github/awesome-copilot/tree/2824beb742e016ff49afa323849982ffadecbf67/skills/docs-sync-audit) |

英文簡化技術用語或批次漂移初篩可使用下列工具，從儲存庫根目錄執行。

```bash
python3 .agents/skills/docs-governance/upstream/technical-documentation/scripts/ste-lint.py README.md
python3 .agents/skills/docs-governance/upstream/docs-sync-audit/scripts/docs_drift.py --top 30
```

## 從問題到證據

1. 用 Git 確認分支、提交及工作樹。區分「檢查」與「修改」，辨識讀者、預期結果及最有影響的一項主張。全庫審查先以 `git ls-files --cached --others --exclude-standard` 盤點工作樹內的 README、AGENTS、規範、設計、流程、範例與設定，再優先查可能造成錯誤授權、錯誤操作或發布失敗的內容。
2. 依[文件規範的權威分工](../../../docs/standards/documentation.md#權威來源)選擇負責回答該問題的位置。用例與產品操作從[能力矩陣](../../../docs/design/business_capability_model.md#七要素用例矩陣)追到契約；系統責任從[架構邊界](../../../docs/architecture/boundaries.md)追到組裝與實作。操作指引核對工作目錄、身分、前置條件、成功結果及失敗後的下一步。
3. 用 `rg` 定位，再對照原始碼、契約、接線及相關測試。跨模組的規則或影響範圍仍有疑義時，可用[語意化開發](../semantic-development/SKILL.md)的追溯方法。只有需要交付來源包時，才依[來源打包指引](../repomix-explorer/SKILL.md)處理已知檔案。
4. 從入口追到判定、提交與可觀察結果，並檢查能否推翻原判斷。例如查「Journal 是否直接依賴其他儲存 Adapter」時，同看 bootstrap 接線、Store 欄位與交易呼叫。掃描器稱命令不存在時，先從文件指定的工作目錄解析。每項發現記錄文件主張、相符或矛盾的原始碼與測試位置、讀者影響；分清現況、提案、歷史與尚待查證的部分。

將掃描命中視為待核對項目。掃描器不可用時，直接核對範圍內的主張、連結及命令。以文件指定目錄解析命令及 Go 套件，以實作與部署設定查證動態環境變數及獨立 CLI 入口。上游範本內的示例路徑及工具專用設定按其使用情境驗證。

## 從證據到驗收

- **審查。** 依讀者影響排序，指出該改哪一個權威位置，分列已核實、排除的誤報與僅盤點範圍。若現行程式本身可能有缺陷，列為產品問題，避免把推測寫成規格。
- **撰寫與整併。** 依讀者是在學習、完成操作、查值或理解原因來安排內容。沿用專案用語，將現行規則寫入權威頁，其餘入口連到該節。刪除舊頁前，從現行索引走到每個仍有效的主題，並搜尋全庫的入站連結、舊路徑與錨點。若一頁只回答「舊檔移到哪裡」，依[文件生命週期](../../../docs/standards/documentation.md#生命週期)修正導覽，歷史位置交由 Git 追溯。
- **驗收。** 自儲存庫根目錄執行 `scripts/tooling/node.sh pnpm docs:check` 與 `git diff --check`。架構主張依[驗證流程](../../../docs/workflows/verification.md#後端架構測試)選測試；契約主張另核對清冊、Handler 及消費端。重新走一次原讀者入口，確認能找到答案與下一步。驗收失敗時回到對應主張修正。
- **交付。** 說明基準、查核範圍、關鍵證據、修正或建議、實際通過與未驗證項目。第三方掃描器、額外格式規則與報告檔僅在能解決當次問題時採用。
