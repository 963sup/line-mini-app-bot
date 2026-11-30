# Cloud Build 操作流程

Cloud Build 負責從核准的 Git SHA 建立不可變映像並執行發布 trigger。共通 CLI、身分與授權規則依 [gcloud 流程](gcloud.md)，正式放行條件依[發布流程](release.md)。

## 權威來源

- 建置步驟以儲存庫根目錄的 [cloudbuild.yaml](../../cloudbuild.yaml) 為準。
- Trigger 的 source、region、service account、substitutions 與啟用狀態以 Google Cloud 讀回值為準。
- GitHub push CI 證明工程檢查；Cloud Build 結果、映像 digest 與 Cloud Run revision 才能證明候選產物。

## 執行既有 trigger

開始前固定完整 `main` SHA，確認同一 SHA 的 push CI 成功、仍符合發布範圍，並核對 project、trigger region、trigger、build service account 與回退前提。`gcloud builds triggers run` 沒有 dry-run 或 validate-only；執行本身會建立 build，因此必須已有涵蓋該候選及其外部副作用的發布授權。

```bash
gcloud builds triggers run "$trigger" \
  --sha="$sha" \
  --region="$trigger_region" \
  --project="$project" \
  --quiet
```

只有 trigger 已定義的 substitution 可在執行時覆寫。LINE 選單重置另依[正式 trigger 操作](../operations/cloud_run.md#正式-trigger-一次性切換)取得授權後，才加入 `_ALLOW_RICH_MENU_RESET=true`。

## 驗收證據

等待 build 到終態，記錄 build ID、project、region、trigger、完整來源 SHA、builder identity、實際 substitutions、映像完整 digest 與日誌連結。核對 build 使用的 `cloudbuild.yaml` 來自相同 SHA，產出 digest 與候選 revision 使用的 digest 一致。失敗、取消、來源不符或 main 已前進時停止發布決策，不以重新執行掩蓋原因。

建立、修改、啟停 trigger 或 IAM 不屬於日常執行。需要變更時先用對應 leaf help 驗證命令，讀回現況並依治理取得授權。
