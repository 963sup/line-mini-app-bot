# 專案 Skills 的模型對照實驗

本輪涵蓋全庫 14 個 Skills，包含 context7-mcp，以 cases.tsv 的 skills 欄聯集為名冊。設計題與保留題分開，盲評者保管本目錄。要比較語意追查、文件治理與來源打包的工具提示效果，見[三項 Skill 專項實驗](../agent_skills_eval.md)。

## 建立獨立試驗

1. 在私有隔離環境凍結同一工作樹（含變更及未追蹤的產品來源），保存檔案雜湊清單與 Git HEAD。將 Eval 目錄、既有 Eval 答案、個人憑證及正式資料移出受測映像。於 AGENTS.md 指定位置準備 checkout。凍結工具版本、依賴、瀏覽器、emulator、模型版本、推理設定、CLI 設定及同一非正式帳戶權限。工具缺失須在所有組一致。禁用其他來源 Skills，先核對每組實際可見目錄。
2. 每次從同一映像建立全新 worker，使用相同路徑、資源配額與快取初態。none 組移出整個專案 Skill 目錄，auto 與 specified 組僅放回名冊中 14 個完整目錄。比較檔案清單確認其餘輸入一致。先在試驗外做一次模型與 usage 冒煙測試。
3. 控制器逐題輪換 none/auto/specified 順序，至少三輪，逐次銷毀 worker。控制器負責建立隔離邊界，讓受測 Codex 只能看到當次 checkout 與題目。控制器另行保存工作樹 diff、產物與雜湊。

從控制器的 Eval 目錄（含 `run.py` 與 `cases.tsv`）執行下例。腳本在本機檢查 `--repo` 的 Skill 名冊，並從 PATH 呼叫 `codex`。執行前確認該命令在隔離環境中運行，無法讀取控制器的答案與輸出。如果由控制器轉送至 worker，兩端的 checkout 路徑與內容須一致。每次選用一個尚未建立的輸出目錄。

```sh
python3 run.py --case B --arm auto --repo /workspace/line-mini-app-bot \
  --output /results/B-auto-1 --model "$EVAL_MODEL" --effort medium
```

每次執行產生 `events.jsonl`、`stderr` 與 `trial.json`。先核對退出狀態、耗時與 usage，再用事件紀錄和產物評分。

## 盲評與迭代

- 先鎖定各題 required 欄，以相同快照的來源、獨立執行或重播驗收。每項給 0（錯誤或缺漏）、1（可定位但待驗）、2（可重現並支持結論）。全部達 2 且無錯誤結論才算任務成功。環境故障另列數量及原因，同時回報含全部嘗試的成功比例。錯誤率以錯誤可驗主張數除以全部可驗主張數。證據品質以得分除以滿分。
- 解盲後以事件中的實際載入或讀取核對 Skill 集合，逐題算 exact match，逐 Skill 列 TP、FP、FN。無可觀測載入標未知。負向題預期空集合。指定組另報遵從率。
- 按事件 ID 去重計算工具調用（含失敗），逐項標記同資料同目的重查、無助驗收的調用及其原因。核對多 Skill 是否重做驗證，將重複指令逐段對照 AGENTS.md、Standards、Workflows。逐次保留 usage 原始欄位，分列 input、cached input、output 與牆鐘秒數，不重複加總 cached input。
- 公開每題每組分母、原始值、中位數及配對差，獨立列出證據和錯誤，不用加權總分掩蓋退化。只有反覆發生且有軌跡可定位的損失才調整。每次只改一個觸發敘述、重複段落或責任分工，記錄受影響段落與維護時間。保留產品快照只替換 Skill 版本重跑。
- 鎖定候選後才開 holdout；比較基線、原版與候選。保留題用過即退役，再次調整須另備新題。若改善未跨越重跑波動、成功率或證據退化，回復候選。僅對已測工作負載作結論。沒有獨立模型輸出時各成效欄記為未測。
