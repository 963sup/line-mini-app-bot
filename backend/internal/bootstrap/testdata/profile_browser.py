"""Publish and withdraw a profile, persist preferences, and verify stale-tab conflict behavior."""
import shutil
import sys

from playwright.sync_api import expect, sync_playwright


base, handle = sys.argv[1:]
with sync_playwright() as p:
    browser = p.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    context = browser.new_context(ignore_https_errors=True)
    context.add_init_script("""window.liff={init:async()=>{},isLoggedIn:()=>true,
        isInClient:()=>false,getIDToken:()=>"fixture",getProfile:async()=>({displayName:"Fixture"})};""")
    context.route("**/*",lambda route: route.continue_() if route.request.url.startswith(base+"/") else route.abort())
    owner, old = context.new_page(), context.new_page()
    for page in (owner,old):
        page.set_default_timeout(12000)
        assert page.goto(base+"/miniapp?section=account").ok
        expect(page.get_by_label("帳號名稱",exact=True)).to_have_value(handle)
    owner.get_by_label("公開顯示名稱").fill("Site author")
    owner.get_by_role("checkbox",name="向已登入者顯示個人檔案與協作署名").check()
    owner.get_by_role("button",name="儲存個人檔案").click()
    expect(owner.get_by_role("status").filter(has_text="已儲存個人檔案")).to_be_visible()
    old.get_by_label("公開顯示名稱").fill("Unsaved")
    old.get_by_role("button",name="儲存個人檔案").click()
    expect(old.get_by_role("status").filter(has_text="設定版本已變更")).to_be_visible()
    expect(old.get_by_label("公開顯示名稱")).to_have_value("Unsaved")
    owner.get_by_label("顯示時區").fill("Asia/Tokyo")
    owner.get_by_role("button",name="儲存顯示偏好").click()
    expect(owner.get_by_role("status").filter(has_text="已儲存顯示偏好")).to_be_visible()
    owner.reload()
    expect(owner.get_by_label("顯示時區")).to_have_value("Asia/Tokyo")
    owner.get_by_role("link",name="開啟公開檔案").click()
    expect(owner.get_by_role("heading",name="Site author")).to_be_visible()
    old.goto(base+"/miniapp?section=account")
    old.get_by_role("checkbox",name="向已登入者顯示個人檔案與協作署名").uncheck()
    old.get_by_role("button",name="儲存個人檔案").click()
    expect(old.get_by_role("status").filter(has_text="已儲存個人檔案")).to_be_visible()
    owner.reload()
    expect(owner.get_by_text("找不到個人檔案。",exact=True)).to_be_visible()
    browser.close()
