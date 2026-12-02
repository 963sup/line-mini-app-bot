---
name: semantic-development
description: 業務規則的擁有者、跨層接線或受影響的消費端尚待定位時使用。
---

# 語意化開發

1. 依 [AGENTS.md](../../../AGENTS.md) 核對工作樹與適用指引。把需求寫成可觀察的結果。從現有入口、契約、規則擁有者與測試找出基準；有衝突時分別記錄承諾與現行行為。
2. 從意圖沿規則、契約、入口及接線追到實作符號與驗收。從預計或實際變更的符號反查引用、組裝、資料與消費端，再對回受影響規則與檢查。遇到跨邊界的未知點才擴大搜尋。保留能改變決策的具體路徑、符號與未查範圍。
3. 在規則擁有者做範圍內最小修正。依 [驗證流程](../../../docs/workflows/verification.md) 執行與風險相稱的檢查；依受影響規則確認成功、拒絕、相容性或重送行為。交付時附執行命令、結果與適用條件。只找到測試時，標記為待執行。審查或分析任務以查核證據交付。

## 按缺口選工具

| 缺口 | 查核方式 |
| --- | --- |
| 現行規則、接線、設定、動態或跨語言呼叫 | 用 `rg` 和工作樹確認宣告、實際組裝點與消費者。生成碼溯回生成來源，必要時對照生成結果。 |
| Go 定義、引用、介面實作、診斷 | 依下方 Go 符號查核流程使用原生 gopls MCP 或 CLI。 |
| 跨領域路徑未知，定點查找不足 | 用 Graphify 查少量候選邊。依 [圖譜工作流](../../../docs/workflows/development.md#重用查核結果) 核對來源與覆蓋。所有決策相關邊回原始碼或組裝點查證；查無邊無法判定無依賴。工具或新鮮度不足時沿 import、組裝與契約反查。 |
| 已知檔案分散，需要合併交接或比對 | 依[來源打包指引](../repomix-explorer/SKILL.md)提供已知檔案清單。局部讀取足夠時直接讀。 |
| 公開承諾或可觀察結果 | 用設計與契約確認預期，以受影響入口及實際執行的檢查確認行為。記錄版本、環境、範圍與未驗證情境。 |

工具輸出只支撐其來源和覆蓋範圍內的結論。依[查核結果重用規則](../../../docs/workflows/development.md#重用查核結果)確認產物與工作樹相符。使用者要求產出全量 Go 索引時才執行 `bash scripts/tooling/rebuild_go_index.sh all`，只需單項時明確指定 `graph`、`bundle` 或 `packages`。受影響的契約、文件及檢查同步核對。交付前確認每項驗收條件有對應證據，並標明受阻檢查及其影響。其餘查詢應能改變決策或補足驗收才繼續。

## Go 符號查核

1. 定位已知符號或調查陌生套件時，先用語意工具確認定義、型別與所在套件。MCP 可用時，以 `go_workspace` 確認 Go 模組包含 `backend/go.mod`，用 `go_search` 找候選符號，按需用 `go_file_context` 或 `go_package_api` 補同套件脈絡。目標已明確的小改動可直接讀相關原始碼。
2. 跨檔修改或重新命名前，先核對定義及引用。套件層級符號、欄位及方法可用 `go_symbol_references`，指定絕對檔案路徑和符號名稱（例如 `T.M`）。需要定位游標上的符號、查介面實作或追呼叫階層時，用下表的 CLI 指令。沿 bootstrap 組裝及呼叫端原始碼確認實際注入的實作，也查字串、設定、反射及跨語言契約。
3. 修改後對受影響的 Go 檔案查 `go_diagnostics` 或 `gopls check`，再依驗證流程執行相關套件的檢查。依查詢所載入的模組、套件、build tags、平台和測試條件解讀結果。若 MCP 缺少所需工具或未載入，使用 CLI。兩者皆不可用時，查原始碼並做適用的 Go 套件或編譯檢查，交付時標明型別引用的覆蓋缺口。

從儲存庫根目錄設定 CLI 環境，再進入 Go 模組執行。位置格式為 `檔案:行:欄`，行與欄從 1 開始。

```bash
repo_root=$(pwd)
gopls_bin="$repo_root/.cache/codex-mcp/gopls/bin"
export PATH="$gopls_bin:$PATH" GOTOOLCHAIN=local
export GOCACHE="$repo_root/.cache/go-build"
export GOMODCACHE="$repo_root/.cache/go-mod"
export GOPATH="$repo_root/.cache/gopath"
cd "$repo_root/backend"
```

| 查核項目 | CLI |
| --- | --- |
| 定義與來源位置 | `gopls definition 檔案:行:欄` |
| 引用與介面實作 | `gopls references 檔案:行:欄`、`gopls implementation 檔案:行:欄` |
| 呼叫階層 | `gopls call_hierarchy 檔案:行:欄` |
| 檔案符號與診斷 | `gopls symbols 檔案`、`gopls check 檔案` |

工作流程參考 [use-lsp-when-coding](https://github.com/bchh-s/codex-gopls-mcp/blob/HEAD/skills/use-lsp-when-coding/SKILL.md) 與 [gopls-mcp](https://github.com/xieyuschen/gopls-mcp/blob/HEAD/plugin/skills/gopls-mcp/SKILL.md)。
