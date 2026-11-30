# 平台帳號與外部身分

## 目的、主體與資源

Identity 讓同一使用者跨入口取得穩定的內部 UserID。UserID 由平台配置且不可重用。Actor 為已解析的使用者或具名服務主體，服務帳戶不自動建立 User。使用者擁有其帳號，Identity 是帳號與 ExternalIdentity 綁定的唯一寫入者。Membership 另管參與關係。

## 操作、授權與狀態

Adapter 驗證 LINE token 或 webhook，提供可信的發行者、provider 範圍與 subject；Identity 以該組合解析 UserID。LINE user ID 僅為外部 subject。首次登入可建立 active 帳號；綁定新身分須同時證明目前帳號及新身分控制權。禁止以名稱、電子郵件或相同字串跨 provider 自動合併。解除最後一個可登入身分須拒絕。停用後即使 Session 尚有效亦拒絕業務操作；恢復需受權帳號管理程序。平台負責 Session、驗簽及 CSRF。

## 契約、事件與一致性

入口以 ResolveActor 取得內部主體；只暴露 ID、類別及有效狀態。帳號建立與首次唯一綁定同交易，競爭建立只產生一個帳號。綁定、解除與停用提交後留下具時間及操作者的紀錄，不含 token。Identity 不寫會員、角色或 Session。

## 驗收

同一已驗身分從 HTTP 與 LINE 得到相同 ID；兩個不同 provider 的相同 subject 保持區隔；搶綁同一外部身分只成功一次；停用者使用舊 Session 不能寫入。遷移前先對帳既有 channel/user、Creator 與 Owner 引用。[現行入口](../architecture/identity.md)
