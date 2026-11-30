# gcloud CLI 共通流程

本頁是專案內所有 `gcloud` 操作的共通入口。Cloud Build 使用[建置流程](cloud_build.md)，Cloud Run 使用[執行環境流程](../operations/cloud_run.md)；產品文件只保留領域與驗收語意，不重複 CLI 規則。

## 安裝

安裝前須取得使用者明確同意。從儲存庫根目錄執行腳本；它會重用 PATH 上的 `gcloud`，或下載固定版本、驗證 SHA-256，再執行不修改 shell 設定、不啟用補全或遙測的官方安裝器。

```bash
bash scripts/setup/install_gcloud.sh
```

預設位置是儲存庫內已忽略的 `.cache/codex-mcp/google-cloud-sdk`，因此可在 Codex Cloud 的 workspace sandbox 內安裝。可傳入第一個參數指定其他可寫入的安裝根目錄。新 shell 可使用腳本輸出的 PATH，或直接呼叫安裝目錄下的 `bin/gcloud`。其他平台依 [Google 官方安裝方式](https://docs.cloud.google.com/sdk/docs/install-sdk)。

## 憑證

先重用同一環境中的有效憑證，只在缺少所需身分時登入。家目錄不可寫時，先建立權限為 `700` 的持久私有目錄，並讓登入和後續命令使用相同 `CLOUDSDK_CONFIG`；該目錄包含憑證，不得提交或放入日誌。

```bash
install -d -m 700 .cache/gcloud-config
export CLOUDSDK_CONFIG="$PWD/.cache/gcloud-config"
gcloud auth list --filter=status:ACTIVE --format='value(account)' --quiet
gcloud auth login --no-launch-browser --quiet
```

授權網址由使用者在瀏覽器完成，一次性代碼直接輸入等待中的原終端。Go 或 Firestore 本機程式需要 ADC 時才另外登入；CLI 登入不會建立 ADC。

```bash
gcloud auth application-default login --no-launch-browser --quiet
```

## 每次操作

1. 讀取適用的 Google 產品 Skill，再套用 `gcloud` Skill 的共通限制。Agent 在終端執行時使用產品 Skill 的 attribution；不把 attribution 寫入專案腳本或使用者命令。
2. 先執行 `gcloud help <leaf command>`，以目前安裝版本核對位置參數、旗標、`--dry-run` 或 `--validate-only` 支援。父層 help 與網路搜尋不能取代 leaf help。
3. 每次只執行一條 `gcloud` 命令。資源操作明確提供 `--project` 與適用的 `--region`、`--location` 或 `--database`，並加上 `--quiet`。不要依賴 active project。
4. `list` 必須使用 `--limit`、`--filter` 或 `--format` 縮小輸出。欄位未知時先用 `--limit=1 --format=json` 確認結構。
5. help 若支援 dry-run 或 validate-only，先執行預覽。IAM、API 啟用、billing、刪除、更新、移除及正式部署依 Skill 與[治理授權](../standards/governance.md#授權與決策)取得明確授權。
6. 執行後讀回目標資源，記錄 project、location、不可變識別、時間與結果。命令成功不能單獨證明發布或整合驗收完成。

官方參考：[CLI 登入](https://docs.cloud.google.com/sdk/gcloud/reference/auth/login)、[ADC 登入](https://docs.cloud.google.com/sdk/gcloud/reference/auth/application-default/login)、[自動化指引](https://docs.cloud.google.com/sdk/docs/scripting-gcloud)。
