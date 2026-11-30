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

[建置設定](../../cloudbuild.yaml)在建立映像前核對完整 main SHA、trigger 的實際來源和該 SHA 的 push CI。候選部署使用不可變映像 digest、獨立 tag 與零正式流量。發布鎖以同一服務為範圍，涵蓋候選部署、LINE 選單與流量確認。[來源查驗](../../scripts/release/check_release.py)

候選驗證會讀取 LIFF 設定、物件辨識靜態頁面與匿名本人查詢的 401 回應。建置參數 `_PROMOTE` 預設為 `false`，候選維持零流量。啟用晉升時，Published 候選驗證通過後切流量，再核對指定 revision 承接全部正式流量及正式網址。LINE 導航依[獨立同步流程](../operations/troubleshooting.md#rich-menu-發布與重試)發布。[候選驗證](../../scripts/release/verify_candidate.py) · [晉升與補償](../../scripts/release/promote.py)

## Runtime 設定

非機密值透過環境變數、機密透過 Secret Manager reference 注入。部署沿用服務的最小實例與 CPU 配置。[設定管理](../operations/configuration.md) · [候選、流量與回退](../operations/cloud_run.md) · [發布流程](../workflows/release.md)
