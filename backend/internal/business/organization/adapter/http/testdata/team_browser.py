"""Exercise the exported Team form and the external group ID submitted by Attendance."""
import shutil
import sys
from datetime import date, timedelta
from uuid import UUID

from playwright.sync_api import expect, sync_playwright

base, actor, org, group, repo_group = sys.argv[1:]
with sync_playwright() as playwright:
    browser = playwright.chromium.launch(executable_path=shutil.which("chromium"), args=["--no-sandbox"])
    page = browser.new_page()
    page.set_default_timeout(12000)
    page.add_init_script("""window.liff = {init:async()=>{},isLoggedIn:()=>true,isInClient:()=>false,
        getIDToken:()=>"fixture",getProfile:async()=>({displayName:"Tester"})};""")
    page.route("**/*", lambda route: route.continue_() if route.request.url.startswith(base + "/") else route.abort())
    page.route("**/api/v1/miniapp/config", lambda route: route.fulfill(json={"liffId":"fixture"}))
    page.route("**/api/v1/session", lambda route: route.fulfill(json={"user":{"userId":actor,"displayName":"Tester"},
        "csrfToken":"c"*43,"expiresAt":"2099-01-01T00:00:00Z"}))
    page.goto(base + "/miniapp?menu=account")
    expect(page.get_by_role("heading",name="個人設定")).to_be_visible()
    page.goto(base + "/miniapp?menu=teams")
    page.goto(base + "/miniapp?organization=" + org)
    page.get_by_role("tab", name="團隊", exact=True).click()
    page.locator("input[name=groupId]").fill(group)
    page.locator("input[name=maintainer]").fill(actor)
    with page.expect_response(lambda response: response.url.endswith("/management")) as write:
        page.get_by_role("button", name="設定團隊").click()
    assert write.value.status == 204, write.value.text()
    team_id = write.value.url.split("/")[-2]
    assert str(UUID(team_id)) == team_id and write.value.request.post_data_json["groupId"] == group
    expect(page.get_by_text("Browser room", exact=True)).to_be_visible()
    with page.expect_response(lambda response: response.url.endswith("/groups")) as catalog:
        page.goto(base + "/miniapp/missing-punch")
    assert any(item["groupId"] == group for item in catalog.value.json()["items"])
    page.locator("#correction-group").select_option(group)
    yesterday = (date.today() - timedelta(days=1)).isoformat()
    page.locator("#correction-start").fill(yesterday + "T09:00")
    page.locator("#correction-end").fill(yesterday + "T18:00")
    page.locator("#correction-reason").fill("Browser attendance regression")
    page.locator("#correction-confirm").click()
    with page.expect_response(lambda r: r.request.method == "POST" and r.url.endswith("/corrections")) as correction:
        page.locator("#submit-correction").click()
    assert correction.value.request.post_data_json["groupId"] == group
    assert correction.value.status == 202, correction.value.text()
    page.goto(base + "/miniapp?menu=group-setup&group=" + repo_group)
    page.get_by_text("建立新儲存庫", exact=True).click()
    page.get_by_label("儲存庫名稱").fill("Browser repository")
    with page.expect_response(lambda r: r.request.method == "PUT" and "/repositories/" in r.url) as created:
        page.get_by_role("button", name="建立儲存庫", exact=True).click()
    assert created.value.status == 204, created.value.text()
    expect(page.locator('input[name="groupId"]')).to_have_value(repo_group)
    def change_link():
        with page.expect_response(lambda r: r.request.method == "PUT" and r.url.endswith("/line-binding")) as change:
            page.get_by_role("button", name="更新儲存庫聊天室").click()
        assert change.value.status == 204, change.value.text()
    change_link()
    with page.expect_response(lambda r: r.request.method == "GET" and r.url.endswith("/line-binding")) as lookup:
        page.get_by_role("button", name="查詢儲存庫連結").click()
    assert lookup.value.json()["groupId"] == repo_group
    page.goto(base + "/miniapp?menu=group-setup&group=" + repo_group)
    page.get_by_role("link", name="開啟本群組儲存庫").click()
    page.locator('select[name="action"]').select_option("unlink")
    change_link()
    browser.close()
