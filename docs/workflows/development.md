# 開發流程

以下按任務需要取用；低風險變更可直接實作並驗證。

## 定位

先核對工作區既有變更，從能觀察目標行為的最近入口開始。沿實際呼叫或資料依賴追到決定該行為的位置及其驗證方式。修復時依[工程規範](../standards/engineering.md#第一性原理與根因修復)整理預期行為、實際證據、失效的規則或邊界，以及從原因到症狀的路徑。需要改變責任或資料結構時，採用[重構流程](refactoring.md)。

## 定義結果

先寫出使用者可觀察的結果，再依變更補上驗收條件。涉及權限時，確認誰能對哪些資源執行操作，以及拒絕後的狀態。寫入資料時，確認前置狀態與提交結果；操作可能重送、併發或觸發外部副作用時，驗證相應行為。前端變更驗證受影響的畫面狀態，包括適用的載入、空資料、錯誤與身分切換情境。

## 實作與契約

從規則擁有者修正問題，依實際依賴安排更新。公開 HTTP 契約依[API 規範](../standards/api.md)更新並產生受影響的產物。跨模組、高風險或不確定的變更依[工程規範](../standards/engineering.md#依風險選擇思考方法)先驗證關鍵假設。

## 驗證

依[驗證流程](verification.md)選擇檢查。修 bug 時必須重跑原始案例；無法重現或缺少環境時，分開記錄觀察、推論與尚待確認的行為。

## 交付

重現或驗收揭露可再發生的缺口時，在規則擁有者消除成因，沿呼叫與資料流更新受影響的消費者，再用原始案例驗證修復效果。只有仍需獨立驗收的工作留在 Issue，重大取捨依 ADR 記錄。

審閱 diff，確認沒有無關格式化、秘密、失效連結或手改產生檔。回報變更位置、實際檢查、結果及限制；提交與推送依[發布流程](release.md)。

## 交接範本

一次可完成的工作沿用提交與測試紀錄。跨工作階段時，以本次目標核對交接中的完成條件、來源版本與工作樹。需要恢復 Issue 追蹤的工作時，優先讀取交接連結；搜尋所得的候選須核對範圍。重用仍適用的證據，按當次授權決定下一個動作。

在原 Issue 更新進度時沿用既有證據連結。多人協作時註明負責範圍；只有本地存在的變更須寫明工作區、檔案與可恢復範圍。

```text
目標與完成條件｜
目前狀態｜分支、提交、相關工作樹變更與必要限制
驗收證據｜可讀取的產物、已執行的命令與結果
下一步｜尚待驗證的行為、可直接執行的動作或解除阻礙所需的決定
```

### 重用查核結果

需要分析產物時，確認其來源版本、範圍及相關未提交或未追蹤檔案仍與工作樹相符。HEAD 相同不足以證明內容一致。產物過期或無法確認時，若仍需要圖譜，執行 `bash scripts/tooling/rebuild_repository_graph.sh`；若仍需要來源包，重新打包必要路徑。能直接從原始碼或測試取得證據時，直接查閱。需要從頭重建時，執行 `bash scripts/tooling/rebuild_repository_graph.sh --force`。Context7 結果需符合本次問題與依賴版本。

圖譜重建會重新盤點來源，預設重用 AST 快取，並以 Turbo、Go 與 TypeScript 的來源結構補充 Graphify 抽取。逐檔狀態在 `graphify-out/coverage.json`，抽取時的程式來源 SHA-256 在 `graphify-out/source_hashes.json`。重用前在圖譜目錄執行 `sha256sum -c graph.sha256` 核對圖譜與來源清單屬於同一批，再比對相關檔案；新檔案及設定變更仍須另查其影響。若有解析失敗、非空的程式輸入缺少結構節點，或來源在抽取期間變動，重建會報錯並保留上一版圖譜。分群在本機執行。索引工具回歸測試可用 Graphify 安裝環境的 Python 執行 `scripts/test/check_repository_graph.py`。

### Repomix 來源範圍

用 `--include` 選取本輪要讀的來源。遇到包外的呼叫者、資料或部署依賴時，回到工作樹查證並擴大範圍。先查已有參考包的版本、工作樹變更與檔案清單；完整來源包的 `.sources.json` 記錄 XML 與所收錄來源的 SHA-256，可核對未提交的變更。涵蓋本次問題即可重用，關鍵片段須與目前來源比對。

## 任務工具

先讀相關原始碼、契約與測試。需要額外證據時依下表選工具。日常開發可直接進行；圖譜、打包與 MCP 按問題選用。

| 任務條件                                                                        | 優先入口                                |
| ------------------------------------------------------------------------------- | --------------------------------------- |
| GitHub 遠端庫、檔案、分支、commit、tree、issue、PR、Actions、CI、日誌與發布結果 | GitHub MCP                              |
| UI 元件選擇、新增、替換、Registry、依賴或官方實作                               | [shadcn MCP](shadcn_mcp.md)             |
| 框架行為、路由、建置、靜態匯出、開發伺服器或執行期診斷                          | [Next.js MCP](nextjs_mcp.md)            |
| 外部套件、框架、API 版本文件                                                    | Context7 MCP                            |
| OpenAI API、SDK 或官方文件                                                      | OpenAI Docs MCP                         |
| Google Cloud CLI 安裝、登入與共通操作                                           | [gcloud CLI](gcloud.md)                 |
| Cloud Build trigger、build、來源 SHA 與映像證據                                 | [Cloud Build](cloud_build.md)           |
| Cloud Run revision、設定、流量與回退                                            | [Cloud Run](../operations/cloud_run.md) |

符合 MCP 條件時優先調用本工作階段提供的原生工具。原生操作缺失或失效時，可用同一授權下能提供等效證據的 CLI 或直接查閱來源。只有缺失能力影響驗收時才排查設定或恢復工具；記錄尚未驗證的部分。遇到權限拒絕須遵循原限制。在本次交付回報影響驗收的阻礙、可用替代方式與恢復條件。已獲授權更新原 Issue 時，再將阻礙記入該 Issue。憑證與私人帳號資訊留在受控環境。

- Installed：本地執行檔已安裝；遠端 HTTP server 可直接使用 URL。
- Registered／Enabled：既有註冊腳本以 `codex mcp add` 管理使用者 config.toml 的 `[mcp_servers.<id>]`。stdio 使用 `command` 與必要的 `args`，HTTP 使用 `url`。另查有效設定的 `enabled`（預設 true）；專案層設定只在受信任專案載入。
- Available：確認本工作階段提供所需操作。權限另查 `enabled_tools`、優先套用拒絕的 `disabled_tools`、approval 設定、服務端身分與授權。工具清單僅能證明操作可見。
- Invoked／Verified：分別記錄實際呼叫結果，以及對照原始碼、設定、契約或測試的證據。

`required = true` 控制已啟用 server 的啟動就緒要求；任務選用依上表判斷。MCP server 在初始化時傳回的 `instructions` 提供該服務跨工具流程、限制及速率指引，使用時仍遵循專案與使用者授權。

### 專案 Skills

先用相關原始碼、契約或測試回答當前問題。需要專門方法時，按下表的任務條件進入對應 Skill。跨領域任務沿用同一份證據，例如用同一組身分與資料檢查撤權判定及併發寫入。

| 任務                                                       | Skill                                                                            |
| ---------------------------------------------------------- | -------------------------------------------------------------------------------- |
| 追查現行業務規則由誰實作、哪些呼叫端受影響。               | [semantic-development](../../.agents/skills/semantic-development/SKILL.md)       |
| 來源搜尋仍看不清跨檔依賴，或任務要求產出依賴圖。           | [graphify](../../.agents/skills/graphify/SKILL.md)                               |
| 需交付限定檔案範圍的來源包，供交接或比對。                 | [repomix-explorer](../../.agents/skills/repomix-explorer/SKILL.md)               |
| 核對文件與實作的落差、修復導覽或整併重複規範。             | [docs-governance](../../.agents/skills/docs-governance/SKILL.md)                 |
| 從使用情境設計流程、互動狀態、無障礙與完成條件。           | [product-design](../../.agents/skills/product-design/SKILL.md)                   |
| 依專案設定選用、加入或調整 shadcn 元件。                   | [shadcn](../../.agents/skills/shadcn/SKILL.md)                                   |
| 需查外部套件特定版本的用法，取得對應官方文件。             | [context7-mcp](../../.agents/skills/context7-mcp/SKILL.md)                       |
| 在 Next.js 開發環境重現頁面問題，驗證路由與互動。          | [next-dev-loop](../../.agents/skills/next-dev-loop/SKILL.md)                     |
| 把業務規則、狀態轉換或 API 契約轉成可執行的驗收案例。      | [behavior-verification](../../.agents/skills/behavior-verification/SKILL.md)     |
| 核對哪個身分可操作哪個資源，以允許與拒絕案例驗證權限邊界。 | [security-review](../../.agents/skills/security-review/SKILL.md)                 |
| 驗證併發更新、重送或部分失敗後，持久化資料仍符合業務規則。 | [data-consistency](../../.agents/skills/data-consistency/SKILL.md)               |
| 依正式環境遙測或部署證據定位交付故障，確認恢復情況。       | [runtime-reliability](../../.agents/skills/runtime-reliability/SKILL.md)         |
| 量測並減少 Next.js 路由初載的瀏覽器程式碼。                | [next-bundle-optimizer](../../.agents/skills/next-bundle-optimizer/SKILL.md)     |
| 以可重跑的負載比較延遲、吞吐、資源使用或 Firestore 成本。  | [performance-engineering](../../.agents/skills/performance-engineering/SKILL.md) |

### Codex Cloud MCP 設定

先安裝本機 MCP 執行檔，再統一註冊。腳本把 Go SDK、gopls、Node MCP 工具與快取放在儲存庫內已忽略的 `.cache`，並把每個 server 的工作目錄固定在儲存庫或 Mini App；不依賴家目錄可寫，也不依賴啟動 Codex 時的目前目錄。

```bash
bash scripts/setup/install_runtimes.sh
bash scripts/setup/install_gopls.sh
bash scripts/setup/install_graphify.sh
bash scripts/setup/install_repomix.sh
bash scripts/setup/install_shadcn.sh --install-only
bash scripts/setup/install_next_devtools.sh --install-only
```

首次安裝或空快取重建需要網路。Node、uv 與 Graphify Python 的版本由 `scripts/tooling/runtime-versions.sh` 記錄。npm 和 npx 隨 Node 安裝，pnpm 讀取根目錄 `package.json` 的 `packageManager`，Go 讀取 `backend/go.mod`。CLI 與本地 MCP 啟動使用 `.cache/codex-mcp` 內的工具，無須即時下載套件。Graphify 保留 stdio 相容層，Repomix 的 sandbox 範圍為本儲存庫。

可在獨立專案副本執行上述安裝指令，建立副本的工具快取。執行 `python3 scripts/test/check_local_mcp.py` 核對五個本地服務的初始化、工作目錄及流程需要的工具名稱。需要讓後續 Codex 工作階段使用這份 checkout 時，再執行 `bash scripts/setup/register_mcp.sh`；註冊會將使用者設定指向此次 checkout，即使從獨立副本執行亦然。

GitHub 需要環境中已有 `GITHUB_MCP_TOKEN`。註冊腳本只記錄變數名稱。更新註冊後，重新開啟 Codex 工作階段以載入 MCP 工具。

`codex mcp add` 會更新使用者層的 `$HOME/.codex/config.toml`。在 Codex Cloud 的預設 workspace sandbox 中，執行 `register_mcp.sh` 時須只核准該設定目錄的寫入權；工具本體、npm／uv／Go 快取及產物仍只寫入儲存庫的 `.cache` 或其他已忽略目錄，不應提升整個工作階段的權限。

## 擴充 LINE 指令

新增業務指令時，在領域 Adapter 轉譯輸入並呼叫用例，由 Bootstrap 注入依賴並註冊 Handler。宣告 Owner、固定指令、別名與 postback action 供啟動時檢查衝突；帶參數的實際匹配仍由 Handler 負責。以簽章請求驗證路由、回覆與未知輸入。[擴充測試](../../backend/internal/bootstrap/line_extension_test.go)

架構測試約束 SDK、訊息發送與 postback 解析的位置，並檢查 Platform、Transport 和跨領域 Adapter 的 import 方向。交易、瀏覽器與真實渠道分層驗收，實機確認 LIFF 登入、Rich Menu 與訊息交付。[架構測試](../../backend/tests/architecture/line_interaction_test.go) · [驗證流程](verification.md)

### 更新 Rich Menu 圖片

從根目錄執行 `scripts/tooling/node.sh pnpm rich-menu:generate /path/to/font.otf`，傳入實際繁中字型的 OTF 或 TTF 路徑。產圖腳本使用選單定義與 MINI App 主題 token，覆寫 `backend/assets/line_rich_menu/` 的四張 PNG。Go 讀取同一份 JSON 組裝點擊區域。核對[操作與點擊位置](../design/model/line_interaction_model.md#聊天室選單)及[素材驗收條件](../standards/line_interactions.md#選單素材)。
