# 發布流程

提交、推送、CI 與正式部署是四個獨立階段，每一階段都需要對應授權與證據。

## 在 main 開發與推送

1. 固定在 `/workspace/line-mini-app-bot` 的 `main` 開發，共用同一個工作目錄。任務直接在 `main` 完成，不開任務分支、額外 worktree 或 PR。
2. 開始前以 GitHub MCP 查遠端 main，再用 Git CLI 抓取並比對 `origin/main`。有遠端更新時，先整合到本地 `main`；工作區有未提交變更時，先核對歸屬並保留內容。
3. 依[驗證流程](verification.md#選擇檢查)執行推送前檢查。純文件變更執行 `pnpm docs:check`。審閱暫存差異，僅提交本次授權的內容。本地工作樹、暫存、diff、squash 與 rebase 使用 Git CLI；同一項完整變更以一個 atomic commit 發布，禁止用逐檔 MCP 寫入拆成零碎提交。
4. 再核對遠端 `main`，取得授權後以一般快進推送。遠端已前進時，整合並重驗後再推。若 GitHub 拒絕直接推送，回報實際規則與錯誤，交由有權限者調整衝突的設定。
5. 以 GitHub MCP 核對 `main` 的提交與內容，再依[驗證流程](verification.md#用-github-檢查-main-的-ci)追蹤該提交的 push CI。回報 SHA、CI 結果及連結。正式部署另依部署授權處理。

## 候選部署

1. 取得目標 project、region、service 與目前 traffic。
2. 建立不可變映像與候選 revision。
3. 核對 runtime env、Secret references、service account 與資料相容。
4. 在不影響正式流量的條件下做健康、API 與核心流程 smoke。
5. 確認回退 revision。

## 切換與觀察

經發布授權後切換流量，觀察錯誤率、延遲、授權拒絕、工作佇列與 LINE 核心流程。達停止條件時立即回復既有流量配置。部署後才做的資料清理必須等回退窗口結束並另有授權。
