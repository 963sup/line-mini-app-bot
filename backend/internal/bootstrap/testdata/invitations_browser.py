"""Issue a named invitation in the organization and accept from the recipient's home."""
import shutil
import sys

from playwright.sync_api import expect, sync_playwright

issuer, recipient, org, handle = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    def page_for(origin):
        page = browser.new_page(ignore_https_errors=True)
        page.set_default_timeout(12000)
        page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
            isInClient:()=>false,getIDToken:()=>"fixture",
            getProfile:async()=>({displayName:"Fixture"})};""")
        page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(origin + "/") else route.abort())
        return page
    owner = page_for(issuer)
    assert owner.goto(f"{issuer}/miniapp?organization={org}").ok
    owner.get_by_role("tab", name="邀請", exact=True).click()
    def issue():
        owner.get_by_label("受邀帳戶名稱").fill(handle)
        owner.get_by_role("button", name="建立邀請").click()
        code = owner.locator("code").inner_text()
        assert len(code) == 43
        return code

    target = page_for(recipient)
    assert target.goto(f"{recipient}/miniapp").ok
    target.get_by_role("link", name="回覆邀請").click()
    cancelled = issue()
    owner.get_by_role("button", name="取消邀請").click()
    expect(owner.get_by_text("目前沒有待處理邀請。")).to_be_visible()
    target.get_by_label("邀請碼").fill(cancelled)
    with target.expect_response(lambda r: r.url.endswith("/invitations/accept")) as response:
        target.get_by_role("button", name="接受邀請", exact=True).click()
    assert response.value.status == 404
    declined = issue()
    target.get_by_label("邀請碼").fill(declined)
    target.get_by_role("button", name="拒絕邀請", exact=True).click()
    expect(target.get_by_text("已拒絕邀請。", exact=True)).to_be_visible()
    owner.reload()
    owner.get_by_role("tab", name="邀請", exact=True).click()
    expect(owner.get_by_text("目前沒有待處理邀請。")).to_be_visible()
    secret = issue()
    target.get_by_label("邀請碼").fill(secret)
    target.get_by_role("button", name="接受邀請", exact=True).click()
    expect(target.get_by_text("已接受邀請。", exact=True)).to_be_visible()
    browser.close()
