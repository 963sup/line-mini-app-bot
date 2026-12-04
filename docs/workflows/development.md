# 開發流程

以下按任務需要取用；低風險變更可直接實作並驗證。

## 從既有工作樹開工

1. 從使用者指定的工作區執行下列唯讀命令。以完整 HEAD 核對交接的提交，以工作樹與索引的差異核對未提交變更；另查未追蹤檔的內容。若交接指定祖先提交，用 `git merge-base --is-ancestor <基準提交> HEAD` 確認延續關係。
2. 讀取變更路徑適用的 `AGENTS.md`、正式設計與最新 Checkpoint。產品交付批次從[模型交付計畫](../design/model/delivery_plan.md)取得決策編號、前置條件與最近驗收。核對該次驗收涵蓋的來源、使用者入口與實際結果。
3. 從具備前置條件的工作選取下一個完整單元，記下規則擁有者、受影響呼叫端及驗收入口。多人共用工作樹時，指定共用契約、生成產物與同一檔案的修改者。若接手時已有他人變更，先比對其內容及證據再修改。

```bash
git rev-parse --show-toplevel HEAD
git status --short --branch --untracked-files=all
git diff --stat
git diff --cached --stat
```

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

在既有交付計畫或已獲授權更新的 Issue 保存進度。跨階段的 Checkpoint 應讓接手者能找回同一份來源、重跑相同的驗收，並辨識可立即執行的工作。使用原有決策編號與驗收連結；多個決策共用同一批次時，只需記錄一次共用證據。

| 記錄項目       | 接手時可核對的內容                                                                                                                    |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| 目標與範圍     | 決策編號、正式設計、完成條件、依賴及負責範圍。                                                                                        |
| 來源與恢復方式 | 工作區、分支、完整 HEAD、已暫存及未暫存的差異、影響驗收的未追蹤檔。標明可恢復的 checkout 或本地快照位置，以及只在原工作區存在的內容。 |
| 實作與驗收狀態 | 各子能力的入口、權威實作、已通過與待驗收的情境。保留首次失敗、根因、修正及相同路徑的重驗紀錄。                                        |
| 執行證據       | 命令、工作目錄、環境、實際案例與結果、跳過項目、日誌位置。區分本機、Emulator、瀏覽器、真實裝置與正式環境的結果。                      |
| 阻塞及下一步   | 被阻塞的能力、所需外部事實或批准、解除條件與重驗方法；另列不受影響且能直接執行的下一個工作單元。                                      |

需要將特定命令的結果綁定到本機來源時，沿用[驗證流程](verification.md)的 `record_check.sh`。交接前打開該次紀錄的 `command`、`result` 與 `output.log`，核對退出碼、來源比對及指定案例是否實際執行。若驗證期間輸入有變，從前後來源清單定位差異，對受影響入口重新驗證。`.artifacts/` 內的證據須連同可讀取的位置交接。要求持續執行的任務在保存 Checkpoint 後接續尚可執行的單元。

### 重用查核結果

Graphify 在儲存庫根目錄以 `scripts/tooling/run graphify update .` 建立或更新本機程式圖。它使用 `.graphifyignore` 和原生 AST 快取，將圖、報告與快取保存在 `graphify-out/`。讀取本次輸出的跳過檔案與抽取警告；遇到大量刪除觸發縮圖保護時，核對差異後才加 `--force`。文件、圖片的語意抽取與匯出選項見 [Graphify Skill](../../.agents/skills/graphify/SKILL.md)。使用上游 Skill 的 shell 範例前，從儲存庫根目錄執行 `export GRAPHIFY_NO_BACKUP=1 PATH="$PWD/.cache/codex-mcp/graphify/bin:$PATH"`。

專案以 `GRAPHIFY_NO_BACKUP=1` 關閉日期備份，只保留目前的圖與增量快取。更新會沿用先前建圖的範圍。若舊圖來自自訂抽取器或曾用 `extract --code-only`，清除該 checkout 的舊 `graphify-out/` 後，再從根目錄執行 `scripts/tooling/run graphify update .`。全新輸出目錄也會收錄可解析的 Markdown 標題與連結。若使用託管 Graphify 連接器，先核對查詢結果的 `commitSha`；本機未提交內容以 checkout 的 MCP 服務查核。

更新目前工作樹的查詢索引可執行 `pnpm verify:index`。先解析 `.cache/context/current`，再從同一代的 `manifest.json`、`graph.json`、`snapshot.json` 與 `context.sqlite` 查詢。未提交內容以工作樹 tree 識別；正式提交後以新的 HEAD 核對。

專案的 Graphify CLI 查詢（`query`、`path`、`explain`）及 MCP 啟動預設使用共同索引。入口會核對工作樹與圖譜雜湊。索引缺失、過期或毀損時，執行 `pnpm verify:index`。已啟動的 MCP 工作階段固定使用啟動時選定的世代，索引更新後需重新連線。若要查獨立圖譜，CLI 可明示 `--graph graphify-out/graph.json`。

以 `query_graph` 或 `scripts/tooling/run graphify query SyncLINENavigation` 找到候選定義與呼叫。用 gopls 核對 Go 型別、引用與實作，再用 Repomix 讀取同一路徑的呼叫端或契約。記下工作樹版本、路徑與符號。來源變動後重新查詢或打包。Graphify 目前會略過含 `extends: ["//"]` 的 Turbo 子專案設定，任務依賴可從根目錄以 `scripts/tooling/run pnpm exec turbo run build --dry=json` 查核。

從 `backend/` 執行 `../scripts/tooling/run gopls stats` 可載入工作區並填入 gopls 檔案快取。CLI 與專案 MCP 共用 `.cache/gopls` 及 Go 工具快取。MCP 先以 `go_workspace` 確認模組，再依問題使用 `go_search`、`go_file_context`、`go_symbol_references`、`go_diagnostics`。版本對應的完整操作指南由 `../scripts/tooling/run gopls mcp -instructions` 提供。[gopls 官方文件](https://go.dev/gopls/features/mcp)

### Repomix 來源範圍

在根目錄執行 `scripts/tooling/run repomix --style xml --parsable-style`，完整輸出預設寫入已忽略的 `repomix-output.xml`。用 `--include` 限定路徑，`--token-count-tree` 查看成本，結構概覽可用 `--compress`。預設沿用 Git、Repomix 與 `.repomixignore` 排除規則和秘密掃描；測試、部分生成碼及 Skills 在目前封裝範圍外。結論涉及這些來源時回到工作樹查證。CLI 和 MCP 共用 Repomix 原生 token 計數快取 `.cache/repomix/token-counts.json`。

在專案 MCP 呼叫 `pack_codebase` 時以 `.` 表示儲存庫根目錄，用 `includePatterns` 選檔。沿用同一工作階段的 `outputId` 呼叫 `grep_repomix_output` 或 `read_repomix_output`，並核對來源路徑。Sandbox 使用受限的本機工具集合並停用專案 Repomix config 載入。Explorer Skill 中的 `npx repomix@latest` 範例，在本專案使用鎖定版本的 `scripts/tooling/run repomix`。[Repomix MCP 文件](https://repomix.com/guide/mcp-server)

### 跨語言分析與驗收

從 Git HEAD、工作樹差異及受影響的工作區出發。架構問題沿用 Graphify 與 Repomix 的來源路徑；Go 用 gopls，TypeScript 用該工作區的語言服務。獨立查詢可以並行，答案匯合在同一個檔案、符號、操作契約或測試入口。以下命令由儲存庫根目錄執行，Go 範例另標工作目錄。

| 要確認的問題                          | 原生入口與判讀                                                                                                                                                                                                                                                                                                                                                        |
| ------------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| TS、React 或 Next.js 的引用與重新命名 | MINI App 與 API client 使用 TypeScript 7。LSP 客戶端以該工作區作為 workspace folder，啟動 `scripts/tooling/run pnpm --filter @repo/miniapp exec tsc --lsp --stdio` 或將 filter 換成 `@repo/api-client`。查詢 definition、references、rename 和 diagnostics。根層生成腳本使用 TypeScript 5.9 的 `scripts/tooling/run pnpm exec tsserver` 與 `pnpm scripts:typecheck`。 |
| 跨檔語法或結構性改寫                  | `scripts/tooling/run pnpm exec ast-grep run -l typescript -p 'createClient<$T>($A)' api/client/src/client.ts`。TSX 用 `-l tsx`；先用 `-r` 預覽，再核對語言服務引用與 diff。                                                                                                                                                                                           |
| 前端冗餘檔案、匯出或依賴              | `scripts/tooling/run pnpm exec knip --workspace frontend/miniapp --cache`。Knip 載入 pnpm workspaces、Next.js 外掛及根層 `knip.json`；報告中「未使用的匯出」仍可能在檔案內使用。核對框架路由、動態載入、測試與下游消費者。                                                                                                                                            |
| Go 可達性與實作                       | 在 `backend/` 執行 `../scripts/tooling/run deadcode -test . ./cmd/...`，同時納入伺服器與管理命令。查詢單一入口時記下範圍、標籤與平台。gopls 用於定位引用與介面實作。                                                                                                                                                                                                  |
| Go 控制流、值的來源與呼叫邊           | 在 `backend/` 用 `../scripts/tooling/run ssadump -build=F ./internal/business/milestone/internal/domain` 查看基本區塊及 SSA 運算元。對完整程式入口用 `../scripts/tooling/run callgraph -algo=rta ./cmd/group-binding-admin`，以 `rg` 篩出相關 caller。反射、外部事件與跨語言呼叫需另查註冊點。                                                                        |
| 品質與已知漏洞                        | `scripts/tooling/run pnpm --filter @repo/backend lint` 使用既有 golangci-lint。於 `backend/` 使用 `../scripts/tooling/run govulncheck ./cmd/group-binding-admin` 查指定入口實際引用的已知弱點；部署程式則以 `.` 為入口。記錄資料庫日期及分析範圍。                                                                                                                    |
| 契約、部署入口與狀態行為              | 按[契約差異與行為](verification.md#契約差異與行為)比較規範、生成碼及實際 HTTP 回應。涉及資料或併發時再加入架構測試、Go test、race、Firestore Emulator 或 Playwright。已有合適 fuzz target 的套件可用 `go test -fuzz '^FuzzName$' -fuzztime=10s`。                                                                                                                     |

由規則擁有者、來源、契約及驗收案例決定修改範圍。改後重查受影響的引用、型別與行為，檢視 Git diff；只有來源或問題變動才更新索引或重新封裝。SSA、呼叫圖、deadcode 與 Knip 都按需執行。以測試或反例確認誤判後，再決定是否調整設定。

Knip 的工作區設定保留透過 MCP、Python、外部程序或人工查詢使用的 CLI，以及 Turbo 用來先建置 MINI App 的後端工作區依賴。系統提供的 Go、gofumpt 與 flock 不屬於 npm 依賴。OpenAPI 生成碼的匯出由生成器管理，使用端仍納入分析。

[TypeScript 官方實作](https://github.com/microsoft/typescript-go) · [ast-grep](https://ast-grep.github.io/guide/quick-start.html) · [Knip 工作區](https://knip.dev/features/monorepos-and-workspaces) · [Go 分析工具](https://pkg.go.dev/golang.org/x/tools/cmd) · [Go 漏洞檢查](https://go.dev/doc/security/vuln/)

### Codex Cloud 安裝與離線使用

Setup 與 Maintenance 均從儲存庫根目錄執行 `bash scripts/setup/bootstrap.sh`。首次安裝需聯網；後續沿用 pnpm lockfile、Go module 與 build cache、uv 快取、瀏覽器及 Emulator。此入口也會預載 gopls、更新同一份 Graphify 圖、準備版本鎖定的 linter、驗證本機 MCP。Go 工具版本在安裝指令與 runtime 設定；QA Python 套件鎖在 `scripts/setup/qa-requirements.txt`。升級 QA 依賴時修改同目錄的 `.in`，再執行 `scripts/tooling/run uv pip compile scripts/setup/qa-requirements.in --no-annotate --no-header -o scripts/setup/qa-requirements.txt`。

Agent 開始工作時在根目錄設定 `export GOPROXY="file://$PWD/.cache/go-mod/cache/download" UV_OFFLINE=1`，使用已安裝的二進位與 workspace 依賴。這讓版本限定的 `go run` 仍能從本機模組代理取得版本資訊。Setup／Maintenance 在允許下載的環境中執行；pnpm 的套件內容與登錄中繼資料分別保存在 `.cache/pnpm-store` 和 `.cache/pnpm`，離線重裝仍會驗證 lockfile 的供應鏈政策。檢查 Node 快取可用 `scripts/tooling/run pnpm install --offline --frozen-lockfile`。govulncheck 預設讀本機 Go 漏洞庫，發布時間在 `.cache/go-vulndb/current/index/db.json`；需要更新情報時重跑 Maintenance。Playwright 使用現有 Chromium，缺少時由 Setup 安裝到本庫快取。Linux 主機需具備 Chromium 系統函式庫。CLI/LSP 與現有三個分析 MCP 可獨立使用。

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
- Registered／Enabled：三個分析服務由受信任 checkout 的 `.codex/config.toml` 提供。其他服務的註冊腳本以 `codex mcp add` 管理使用者 config.toml 的 `[mcp_servers.<id>]`。stdio 使用 `command` 與必要的 `args`，HTTP 使用 `url`。另查有效設定的 `enabled`（預設 true）；專案層設定只在受信任專案載入。
- Available：確認本工作階段提供所需操作。權限另查 `enabled_tools`、優先套用拒絕的 `disabled_tools`、approval 設定、服務端身分與授權。工具清單僅能證明操作可見。
- Invoked／Verified：分別記錄實際呼叫結果，以及對照原始碼、設定、契約或測試的證據。

`required = true` 控制已啟用 server 的啟動就緒要求；任務選用依上表判斷。MCP server 在初始化時傳回的 `instructions` 提供該服務跨工具流程、限制及速率指引，使用時仍遵循專案與使用者授權。

### 專案 Skills

先用相關原始碼、契約或測試回答當前問題。需要專門方法時，按下表的任務條件進入對應 Skill。跨領域任務沿用同一份證據，例如用同一組身分與資料檢查撤權判定及併發寫入。

| 任務                                                       | Skill                                                                            |
| ---------------------------------------------------------- | -------------------------------------------------------------------------------- |
| 追查現行業務規則由誰實作、哪些呼叫端受影響。               | [semantic-development](../../.agents/skills/semantic-development/SKILL.md)       |
| 來源搜尋仍看不清跨檔依賴，或任務要求產出依賴圖。           | [graphify](../../.agents/skills/graphify/SKILL.md)                               |
| 探索儲存庫結構、跨檔模式，或交付指定來源包。               | [repomix-explorer](../../.agents/skills/repomix-explorer/SKILL.md)               |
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

從受信任的儲存庫根目錄開啟 Codex。三個分析服務的命令保存在[專案 MCP 設定](../../.codex/config.toml)。各服務直接以 stdio 啟動，Repomix sandbox 限於該 checkout，gopls 從 `backend/` 啟動。用以下指令安裝並驗證；首次安裝需要網路。

```bash
bash scripts/setup/install_runtimes.sh
scripts/tooling/node.sh pnpm install --frozen-lockfile
bash scripts/setup/install_graphify.sh
bash scripts/setup/install_gopls.sh
scripts/tooling/run graphify update .
scripts/tooling/run uv run --script scripts/test/check_local_mcp.py --analysis-only
codex mcp list
```

Node 版本取自 `.nvmrc`，Repomix 由根目錄 pnpm lockfile 管理。uv 依 `scripts/tooling/runtime-versions.sh` 安裝 Graphify 與官方 MCP extra，Go SDK 與 gopls 分別由 `backend/go.mod` 和 `scripts/tooling/runtime-versions.sh` 指定。Graphify Skill 與 references 取自同版 Python 套件的 `graphify/skill-codex.md` 與 `graphify/skills/codex/references/`；升級時同步這兩處。Repomix Explorer 來源由 `skills-lock.json` 記錄，gopls 的指引由已安裝的二進位檔輸出。[Graphify 官方文件](https://docs.graphify.com)

整套開發工具可用 `bash scripts/setup/bootstrap.sh` 安裝並驗證五個本機服務。若需其他 MCP，另執行 `bash scripts/setup/register_mcp.sh`；這會更新使用者層設定，GitHub 使用環境中的 `GITHUB_MCP_TOKEN`。重新開啟受信任專案後，用 `codex mcp get <名稱> --json` 核對有效命令，再用實際工具查詢確認服務可用。其他 checkout 或尚未載入專案設定的工作階段可能仍顯示舊的使用者層註冊。

## 擴充 LINE 指令

新增業務指令時，在領域 Adapter 轉譯輸入並呼叫用例，由 Bootstrap 注入依賴並註冊 Handler。宣告 Owner、固定指令、別名與 postback action 供啟動時檢查衝突；帶參數的實際匹配仍由 Handler 負責。以簽章請求驗證路由、回覆與未知輸入。[擴充測試](../../backend/internal/bootstrap/line_extension_test.go)

架構測試約束 SDK、訊息發送與 postback 解析的位置，並檢查 Platform、Transport 和跨領域 Adapter 的 import 方向。交易、瀏覽器與真實渠道分層驗收，實機確認 LIFF 登入、Rich Menu 與訊息交付。[架構測試](../../backend/tests/architecture/line_interaction_test.go) · [驗證流程](verification.md)

### 更新 Rich Menu 圖片

從根目錄執行 `scripts/tooling/node.sh pnpm rich-menu:generate /path/to/font.otf`，傳入實際繁中字型的 OTF 或 TTF 路徑。產圖腳本使用選單定義與 MINI App 主題 token，覆寫 `backend/assets/line_rich_menu/` 的四張 PNG。Go 讀取同一份 JSON 組裝點擊區域。核對[操作與點擊位置](../design/model/line_interaction_model.md#聊天室選單)及[素材驗收條件](../standards/line_interactions.md#選單素材)。
