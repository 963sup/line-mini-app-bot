# 儲存庫標籤

Label 模組保存 Repository 範圍內的標籤定義，Issue 與 Discussion 各自保存標籤引用。標籤交易沿用原 LabelID、名稱鍵及建立收據；以下色碼、描述與退役規則屬後續設計。[現行標籤交易](../../backend/internal/business/label/adapter/firestore/labels.go)

Label 擁有分類字典，Repository 是資源歸屬。渠道、RepositoryID 與穩定 LabelID 識別定義。名稱去除首尾空白後依現有小寫鍵在同庫唯一。目標支援可選六位十六進位 RGB 色碼與純文字描述；舊資料缺值採預設顯示。這兩欄與刪除屬後續契約擴充。

庫協作者可讀取、新增、改名、變更顯示資訊及分類。Issue 與 Discussion 各自擁有其 Label Assignment，於資源交易核驗同庫有效 LabelID、分類權與資源版本。改名只更新定義及唯一名稱鍵，既有引用繼續解析。建立收據支援重送。定義變更與分類變更是不同業務事實，各在自己的提交成功後成立。

刪除限定庫管理者；目標採退役狀態，禁止新增引用，舊引用可解析為已退役並可解除。保留名稱鍵及 ID，避免舊連結重指。驗收包含同庫大小寫衝突、跨庫同名成功、改名後兩種資源仍可顯示，以及退役與指派競爭時依交易順序生效。[現行契約](../../api/contract/repository/labels.yaml)
