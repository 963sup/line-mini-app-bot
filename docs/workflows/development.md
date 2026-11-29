# 開發流程

以下按任務需要取用；低風險變更可直接實作並驗證。

## 定位

從使用者入口追到 OpenAPI、用例、Domain、Adapter、資料與測試，確認目前行為、契約擁有者及工作區既有變更。修復時依[工程規範](../standards/engineering.md#第一性原理與根因修復)整理預期行為、實際證據、失效的規則或邊界，以及從原因到症狀的路徑。需要改變責任或資料結構時，採用[重構流程](refactoring.md)。

## 定義結果

對每個操作寫清楚 Actor、Resource、Action、授權、前置狀態、成功結果、拒絕、重送、併發與外部副作用。前端功能同時列出載入、空資料、錯誤與身分切換結果。

## 實作與契約

從規則擁有者修正問題，依實際依賴安排更新。公開 HTTP 契約依[API 規範](../standards/api.md)更新並產生受影響的產物。跨模組、高風險或不確定的變更依[工程規範](../standards/engineering.md#依風險選擇思考方法)先驗證關鍵假設。

## 驗證

依[驗證流程](verification.md)選擇檢查。修 bug 時必須重跑原始案例；無法重現或缺少環境時，分開記錄觀察、推論與尚待確認的行為。

## 交付

審閱 diff，確認沒有無關格式化、秘密、失效連結或手改產生檔。回報變更位置、實際檢查、結果及限制；提交與推送依[發布流程](release.md)。

## 交接範本

在目前聊天輸出以下格式，接手者須能判斷版本、範圍與下一個動作。

```text
Goal｜目標與完成條件
Ownership｜儲存庫、分支、提交、相關未提交檔案與負責範圍
Inputs｜必讀檔案、符號、設計或操作限制
Evidence｜已確認的事實、來源、可讀的產物位置與適用範圍
Checks｜已執行的命令、實際結果、未驗證項目
Open issues｜阻礙、待決事項、下一個動作
```

### 重用查核結果

沿用版本、工作樹、範圍及工具設定仍適用的證據；分析報告另核對來源與產物雜湊。只更新失效或缺少的證據；工具失敗時記錄環境與失敗階段，條件未變時不反覆重試。

- HEAD 相同不足以證明證據有效；須核對相關 dirty paths、query／bundle 範圍與來源版本。Context7 只重用相同問題與版本涵蓋的結果；Repomix 另核對包含／排除路徑。

### Repomix 來源範圍

跨檔探索或審查時，用 `--include` 限定來源。先查已有參考包的版本、工作樹變更與檔案清單；涵蓋本次問題即可重用，關鍵片段須與目前來源比對。

## 任務工具

符合下表條件時主動呼叫工具。已有涵蓋當前工作樹與問題的分析產物時依上節重用；單檔簡單修改只查相關來源。

| 任務條件                                                                        | 優先入口                                               |
| ------------------------------------------------------------------------------- | ------------------------------------------------------ |
| GitHub 遠端庫、檔案、分支、commit、tree、issue、PR、Actions、CI、日誌與發布結果 | GitHub MCP                                             |
| 全庫架構、依賴、跨領域、結構審查或大型重構                                      | `scripts/tooling/graphify_ready.sh` 或已驗證的有效產物 |
| 大範圍探索、跨檔比對或整合審查                                                  | repomix-explorer Skill，限定 include/exclude           |
| Go 符號、定義、引用、型別、介面、呼叫、重新命名或診斷                           | gopls MCP                                              |
| UI 元件選擇、新增、替換、Registry、依賴或官方實作                               | [shadcn MCP](shadcn_mcp.md)                            |
| 框架行為、路由、建置、靜態匯出、開發伺服器或執行期診斷                          | [Next.js MCP](nextjs_mcp.md)                           |
| 外部套件、框架、API 版本文件                                                    | Context7 MCP                                           |
| OpenAI API、SDK 或官方文件                                                      | OpenAI Docs MCP                                        |
| Google Cloud 資源、設定、部署或運行狀態                                         | [gcloud CLI](gcloud.md)                                |

符合 MCP 條件時優先調用本工作階段提供的原生工具。原生操作缺失或失效時，先查設定、工作階段載入狀態及既有 setup 流程；在授權內恢復後重試。仍不可用時記錄原因、替代方式及驗證限制。遇到權限拒絕須遵循原限制。

- Installed：本地執行檔已安裝；遠端 HTTP server 可直接使用 URL。
- Registered／Enabled：既有註冊腳本以 `codex mcp add` 管理使用者 config.toml 的 `[mcp_servers.<id>]`。stdio 使用 `command` 與必要的 `args`，HTTP 使用 `url`。另查有效設定的 `enabled`（預設 true）；專案層設定只在受信任專案載入。
- Available：確認本工作階段提供所需操作。權限另查 `enabled_tools`、優先套用拒絕的 `disabled_tools`、approval 設定、服務端身分與授權。工具清單僅能證明操作可見。
- Invoked／Verified：分別記錄實際呼叫結果，以及對照原始碼、設定、契約或測試的證據。

`required = true` 控制已啟用 server 的啟動就緒要求；任務選用依上表判斷。MCP server 在初始化時傳回的 `instructions` 提供該服務跨工具流程、限制及速率指引，使用時仍遵循專案與使用者授權。
