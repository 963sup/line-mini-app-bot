# 平台帳號與外部身分

## 目的、主體與資源

Identity 讓同一使用者跨入口取得穩定的內部 UserID。UserID 由平台配置且不可重用。Actor 為已解析的使用者或具名服務主體，服務帳戶不自動建立 User。使用者擁有其帳號，Identity 是帳號與 ExternalIdentity 綁定的唯一寫入者。Membership 另管參與關係。

## 操作、授權與狀態

Adapter 驗證 LINE token 或 webhook，提供可信的發行者、provider 範圍與 subject；Identity 以該組合解析 UserID。LINE user ID 僅為外部 subject。首次登入可建立 active 帳號；綁定新身分須同時證明目前帳號及新身分控制權。禁止以名稱、電子郵件或相同字串跨 provider 自動合併。解除最後一個可登入身分須拒絕。停用後即使 Session 尚有效亦拒絕業務操作。平台負責 Session、驗簽及 CSRF。

## 契約、事件與一致性

入口以 ResolveActor 取得內部主體；只暴露 ID、類別及有效狀態。帳號建立與首次唯一綁定同交易，競爭建立只產生一個帳號。綁定、解除與停用提交後留下具時間及操作者的紀錄，不含 token。Identity 不寫會員、角色或 Session。

## 驗收

同一已驗身分從 HTTP 與 LINE 得到相同 ID；兩個不同 provider 的相同 subject 保持區隔；搶綁同一外部身分只成功一次；停用者使用舊 Session 不能寫入。以新建帳號、會員與資源驗證 Actor、Creator 與 Owner 的識別一致。[現行入口](../architecture/identity.md)

## 實作進度與切換條件

認證層已使用 Principal 表達驗證結果。Identity 的 Firestore adapter 可依 issuer、provider、subject 在同一交易建立平台 UUID 帳號與唯一外部綁定，或解析既有 active 帳號。Mini App、瀏覽器 Session 與已驗簽的 LINE 事件使用同一解析器。建立與續期 Session 回傳平台 UUID，每次以 Cookie 存取時重查 active 帳號。[設定範圍](../operations/configuration.md#identity-雙入口驗證)

登入 channel audience 用於驗 token；LINE provider 是不同欄位，需由可信的部署配置對應。相同 provider 下的 Mini App 與 Messaging API 可解析同一人。[LINE user ID 語意](https://developers.line.biz/en/docs/messaging-api/getting-user-ids/)

Emulator 案例已涵蓋同一外部身分並行首次登入、同 subject 不同 provider，以及解析已停用帳號時拒絕。跨入口案例以測試 token 驗證回應與已簽章的 webhook 核對同一帳號；停用後兩端拒絕，恢復後接受邀請才建立成員資格。[跨入口驗收](../../backend/internal/bootstrap/identity_test.go) · [帳號解析測試](../../backend/internal/business/identity/adapter/firestore/accounts_test.go)

開發期以新建資料驗收平台 UserID。業務端以平台 UUID 識別本人、會員、Owner 與 Creator；LINE 群員查詢與推播使用對應 provider 的 LINE user ID。舊開發資料的搬遷、回填及還原均不在交付範圍。

## 可探索個人檔案（提案）

參考 GitHub 的帳號名稱與個人檔案，已登入者可用唯一的站內 `@handle` 或顯示名稱找到使用者。平台 UserID 維持身分與關聯的穩定鍵，handle 用於辨認與導覽。handle 更名、舊連結和保留字規則待定。LINE 識別與電子郵件不納入公開檔案。

本人從個人設定開放或撤回檔案。Identity 保存可見性、版本與變更紀錄，並分別提供給 Search 的摘要和個人檔案頁的唯讀查詢。首版預設私人，開放範圍為已登入者。個人檔案若列出擁有的儲存庫，每一筆仍依 Repository 可見性判定。驗收涵蓋同名、handle 衝突、非本人寫入遭拒及撤回後舊結果與舊連結重新驗權。 [Search](search.md)

探索相關的狀態轉換與事件見 [Explore 可見性提案](explore.md#探索可見性提案)及[主題與可見性異動提案](explore.md#探索可見性與主題異動提案)。
