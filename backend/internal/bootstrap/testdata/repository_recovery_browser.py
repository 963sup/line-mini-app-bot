"""Confirm deletion, find the deleted repository, and restore its original stable ID."""
import shutil
import sys

from playwright.sync_api import expect, sync_playwright

base, repository, owner = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff={init:async()=>{},isLoggedIn:()=>true,isInClient:()=>false,
      getIDToken:()=>"fixture",getProfile:async()=>({displayName:"Owner"})};""")
    page.route("**/*",lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
    assert page.goto(f"{base}/miniapp/repositories?id={repository}").ok
    page.get_by_label(f"輸入 {owner}/site 確認刪除").fill(f"{owner}/site")
    page.get_by_role("button",name="刪除儲存庫",exact=True).click()
    page.get_by_text("還原已刪除的儲存庫",exact=True).click()
    page.get_by_role("button",name="查詢可還原的儲存庫").click()
    page.get_by_label("還原後的網址名稱").fill("restored-site")
    page.get_by_role("button",name="還原儲存庫",exact=True).click()
    expect(page.get_by_label(f"輸入 {owner}/restored-site 確認刪除")).to_be_visible()
    assert repository in page.url
    browser.close()
