# Explore 資源探索

已登入者可從 MINI App 側欄的「探索儲存庫」進入搜尋，按名稱查詢啟用且開放探索的 Repository 摘要。服務只接受 repository 類型，正規化關鍵字後在每頁候選中比對名稱，回傳 ID 與顯示名稱。進入資源詳情另行驗權。[公開查詢契約](../../api/contract/explore/draft.yaml) · [用例與測試](../../backend/internal/business/explore/application/query/)

## 來源與續頁

Repository 擁有曝光欄位與候選查詢；缺少曝光設定的資料不列出。Explore Adapter 將來源項目轉為搜尋投影，游標綁定本人、類型與查詢。使用者可在沒有符合項目但仍有游標時繼續載入；來源失敗顯示錯誤。新搜尋以最新請求為準，續頁以 ID 去重。[來源](../../backend/internal/business/explore/adapter/repository/source.go) · [查詢](../../backend/internal/business/repository/adapter/firestore/discovery.go) · [畫面](../../frontend/miniapp/src/business/explore/View.tsx)

## 提案範圍

曝光設定的使用者操作及新增搜尋組織、企業或個人檔案仍待產品決定。擴充前須先定義誰能同意曝光、摘要可見欄位及撤回後的效果。
