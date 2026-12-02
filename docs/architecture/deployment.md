# 部署架構

正式形態是單一容器部署至 Cloud Run。映像包含 Go server、Next.js 靜態輸出、Rich Menu 圖片與必要的系統工具。

## 建置階段

```mermaid
flowchart LR
  Source --> Frontend["Node / pnpm build"]
  Source --> Backend["Go build"]
  Frontend --> Image
  Backend --> Image
  Assets["Static assets"] --> Image
  Image --> Registry["Artifact Registry"]
  Registry --> Revision["Cloud Run revision"]
```

`Dockerfile` 固定 Node、pnpm、Go 與基底映像；Go 以 `GOTOOLCHAIN=local`、唯讀模組模式及 `CGO_ENABLED=0` 建置。Runtime 以非 root 使用者執行。

## 部署路徑

[建置設定](../../cloudbuild.yaml)在建立映像前核對完整 main SHA、trigger 的實際來源和該 SHA 的 push CI。候選部署使用不可變映像 digest、獨立 tag 與零正式流量。候選建置持有該服務的發布鎖，直到候選驗證及流量確認完成。[來源查驗](../../scripts/release/check_release.py)

候選驗證會讀取 LIFF 設定、物件辨識靜態頁面與匿名本人查詢的 401 回應。候選建置要求 `_PROMOTE=false`，候選維持零流量。Published 候選由獨立核准的晉升建置以相同映像 digest 準備 serving revision，再由核准的啟用階段核對準備紀錄、切換並驗證正式流量。[晉升建置設定](../../cloudbuild-promote.yaml) · [Cloud Build 流程](../workflows/cloud_build.md)

LINE 導航依[獨立同步流程](../operations/troubleshooting.md#rich-menu-發布與重試)發布。[候選驗證](../../scripts/release/verify_candidate.py) · [晉升與補償](../../scripts/release/promote.py)

## Runtime 設定

非機密值透過環境變數、機密透過 Secret Manager reference 注入。部署沿用服務的最小實例與 CPU 配置。[設定管理](../operations/configuration.md) · [候選、流量與回退](../operations/cloud_run.md) · [發布流程](../workflows/release.md)
