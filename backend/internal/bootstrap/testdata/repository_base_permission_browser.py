"""Change an organization's base repository permission and reload it."""
from datetime import datetime, timedelta
import json
import shutil
import sys

from playwright.sync_api import expect, sync_playwright


base, organization = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    page = browser.new_page(ignore_https_errors=True)
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,
        isInClient:()=>false,getIDToken:()=>"fixture",
        getProfile:async()=>({displayName:"Fixture"})};""")
    page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
    assert page.goto(f"{base}/miniapp?organization={organization}").ok
    page.get_by_role("tab", name="管理", exact=True).click()
    page.get_by_role("combobox", name="基礎角色").select_option("admin")
    page.get_by_role("button", name="儲存基礎權限").click()
    dialog = page.get_by_role("alertdialog")
    expect(dialog.get_by_text("所有現在及未來", exact=False)).to_be_visible()
    dialog.get_by_role("button", name="確認變更").click()
    expect(page.get_by_text("現行設定為「管理」", exact=False)).to_be_visible()
    assert page.reload().ok
    page.get_by_role("tab", name="管理", exact=True).click()
    expect(page.get_by_role("combobox", name="基礎角色")).to_have_value("admin")
    page.get_by_role("tab", name="稽核", exact=True).click()
    page.get_by_role("textbox", name="操作", exact=True).fill("base_permission_changed")
    page.get_by_role("button", name="查詢", exact=True).click()
    expect(page.get_by_text("治理版次 5", exact=True)).to_be_visible()
    now = datetime.now()
    page.get_by_label("起始時間").fill((now - timedelta(hours=1)).strftime("%Y-%m-%dT%H:%M"))
    end = datetime.now().isoformat(timespec="milliseconds").rstrip("0").rstrip(".")
    if end.endswith(":00"):
        end = end[:-3]
    page.get_by_label("結束時間（不含）").fill(end)
    with page.expect_download() as download:
        page.get_by_role("button", name="匯出 JSON").click()
    with open(download.value.path(), encoding="utf-8") as saved:
        facts = json.load(saved)["events"]
    assert any(event["action"] == "base_permission_changed" and event["revision"] == 5 for event in facts)
    page.get_by_role("textbox", name="操作", exact=True).fill("missing-action")
    page.get_by_role("button", name="查詢", exact=True).click()
    expect(page.get_by_text("查詢期間內沒有符合條件的紀錄。")).to_be_visible()
    browser.close()
