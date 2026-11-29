# 文件規範

本規範適用於專案自有的 Markdown。文件的目標是讓讀者快速找到權威來源、理解限制，並能驗證操作結果。

## 權威來源

每項資訊只保留一個權威位置：

| 資訊                    | 權威來源                                |
| ----------------------- | --------------------------------------- |
| HTTP 路徑、欄位、狀態碼 | `api/contract/` 的 OpenAPI              |
| 執行行為                | 目前原始碼與測試                        |
| 工程約束                | `docs/standards/`                       |
| 現行系統結構            | `docs/architecture/`                    |
| 跨功能設計語意          | `docs/design/`                          |
| 不易逆轉的選擇          | `docs/decisions/`                       |
| 操作步驟                | `docs/workflows/` 或 `docs/operations/` |

`docs/standards/` 是工程規範的唯一權威來源。AGENTS.md 指向適用規範並說明 Agent 的執行方式；架構文件描述系統現況，流程文件說明操作與驗證步驟。這些入口不可複製、改寫或削弱權威規範。

README 只負責導覽，不複製專題規格。歷史文件位於 `docs-old/`，不得用來推翻新版文件、契約或實作。

## 結構與命名

- 完整文件必須只有一個 H1，標題逐級展開。
- 文件檔名與目錄使用英文小寫 `snake_case`，例如 `line_commands.md`。ADR 的四位數前綴以底線連接主題，例如 `0002_application_baseline.md`。
- 一頁聚焦一個可搜尋主題，先寫結論、限制與適用條件，再寫背景。
- 命令、路徑與識別字必須核對目前工作樹。
- 相同概念使用相同名稱；不要把技術元件名稱當作業務語言。

## 撰寫方式

- 工程規範使用[規範關鍵字](AGENTS.md#normative-language)表達約束強度。其他文件可使用對應的中文用語。
- 區分現行事實、提案、範例與待確認事項。
- 步驟使用清單，比較使用表格，可執行內容使用有語言標記的程式碼區塊。
- 圖只用於狀態、時序或依賴比文字更清楚的情況；圖前標示它描述現行實作或目標設計。
- 技術事實連到契約、程式或相符版本的官方來源；工具成功不等於功能或部署驗收。

## 生命週期

行為、設定、目錄或責任變更時，必須在同一變更中更新權威文件與入口索引。文件被取代時，先更新所有入站連結，再刪除舊頁；ADR 保留並標示取代關係。未完成的產品決策必須明列，不能自行補成既定規則。

## 驗證

文件變更至少應：

1. 搜尋舊路徑與舊術語。
2. 驗證相對連結與標題錨點。
3. 執行 `git diff --check`。
4. 若命令、設定或版本有變，從對應來源再次核對。

純文件變更不要求執行無關的應用測試。

## 第三方文件查證

先呼叫 `resolve-library-id`，再以精確 library ID 和聚焦的版本問題呼叫 `query-docs`。記錄來源 URL、文件版本與適用限制；找不到已安裝版本時明列落差，不把其他版本當成已驗證。文件結論還須回到目前來源及實際行為核對。

## 文件維護與證據

- MUST preserve valid requirements, constraints, semantics, and decision rationale during documentation changes.
- MUST update affected references when files or responsibilities change.
- MUST distinguish implemented behavior, approved specifications, proposals, and assumptions.

- MUST NOT silently change business semantics during documentation consolidation.
- MUST NOT discard valid constraints, requirements, exceptions, or decision rationale.
- MUST NOT present assumptions, drafts, or proposals as approved specifications.
- MUST NOT describe unimplemented functionality as implemented.
- MUST NOT overwrite historical architectural decisions to conceal subsequent changes.
- MUST NOT leave superseded specifications active as competing authority.

- SHOULD organize specifications by authority, responsibility, and subject.
- SHOULD prefer concise, declarative, and verifiable requirements.
- SHOULD use references instead of duplicating authoritative content.
- SHOULD use diagrams when they materially improve understanding.
- SHOULD consolidate related documentation without losing semantics.

- SHOULD NOT duplicate authoritative requirements in navigation or overview documents.
- SHOULD NOT create documents without distinct ownership, purpose, and audience.
- SHOULD NOT use diagrams when concise prose communicates the same relationship more clearly.
- SHOULD NOT retain superseded guidance after its references and consumers have migrated.
- SHOULD NOT mix approved requirements, proposals, examples, and historical notes without clear labels.

- SHOULD NOT introduce local exceptions that weaken repository-wide guidance without recording their scope, rationale, impact, owner, and approval.
- SHOULD NOT modify governing rules merely to legitimize a noncompliant implementation.
- SHOULD NOT introduce contradictory requirements without explicitly resolving their authority.
- SHOULD NOT treat examples, generated artifacts, or implementation details as overriding authoritative specifications.

- MAY use Mermaid diagrams when they clarify architecture, relationships, flows, or states.
- MAY create ADRs for material decisions requiring durable rationale.
- MAY use YAML front matter for documents requiring independent lifecycle tracking.
- MAY consolidate closely related documents when their authority and semantics remain intact.
- MAY create reference examples when they improve reproducibility.
