"""Run from project root after building web and starting AgentBox."""
from pathlib import Path
import os
import secrets
from playwright.sync_api import sync_playwright, expect

base = "http://127.0.0.1:18080"
screens = Path("docs/screenshots")
screens.mkdir(parents=True, exist_ok=True)
key = os.getenv("ADMIN_KEY") or next(
    line.split("=", 1)[1] for line in Path(".env").read_text().splitlines()
    if line.startswith("ADMIN_KEY=")
)
with sync_playwright() as driver:
    browser = driver.chromium.launch(channel=os.getenv("BROWSER", "chrome"))
    page = browser.new_page(viewport={"width": 1400, "height": 920})
    errors = []
    page.on("pageerror", lambda e: errors.append(str(e)))
    page.set_default_timeout(25000)
    page.goto(base)
    page.get_by_placeholder("API Key").fill(key)

    def click(name):
        page.get_by_role("button", name=name, exact=True).click()

    def shot(name):
        page.wait_for_timeout(400)
        assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth")
        page.screenshot(path=screens / (name + ".png"), full_page=True)

    click("连接工作区")
    expect(page.locator(".cards").first).to_be_visible()
    if os.getenv("LAYOUT_ONLY"):
        shot("dashboard")
        for width in [1366, 390]:
            page.set_viewport_size({"width": width, "height": 844})
            for n, label in enumerate(["概览", "实验室", "会话", "预热池", "执行记录", "访问密钥", "系统"]):
                click(label)
                page.wait_for_timeout(400)
                assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth"), label
                page.screenshot(path=f"web/layout-{width}-{n}.png", full_page=True)
        assert not errors, errors
        browser.close()
        raise SystemExit
    with page.expect_response(lambda r: r.url.endswith("/sessions") and r.request.method == "POST") as res:
        click("新建会话")
    sid = res.value.json()["ID"]
    try:
        term = page.locator(".work pre")
        expect(page.locator(".monaco-editor").first).to_be_visible()
        click("运行")
        expect(term).to_contain_text("你好，AgentBox")
        page.get_by_label("示例", exact=True).select_option("1")
        click("运行")
        expect(term).to_contain_text("150")
        shot("playground")
        click("概览")
        shot("dashboard")
        page.get_by_title("切换主题").click()
        page.set_viewport_size({"width": 390, "height": 844})
        shot("mobile")
        page.get_by_title("切换主题").click()
        for name in ["会话", "预热池", "执行记录", "访问密钥", "系统", "实验室"]:
            click(name)
            page.wait_for_timeout(300)
            assert page.evaluate("document.documentElement.scrollWidth <= window.innerWidth"), name
        page.set_viewport_size({"width": 1280, "height": 800})
        page.get_by_label("示例", exact=True).select_option("2")
        click("运行")
        expect(term).to_contain_text("0\n1\n")
        click("停止")
        expect(term).to_contain_text("cancelled")
        page.reload()
        expect(page.locator(".cards").first).to_be_visible()
    finally:
        page.request.delete(base + "/api/v1/sessions/" + sid, headers={"Authorization": "Bearer " + key})
    with page.expect_response(lambda r: r.url.endswith("/sessions") and r.request.method == "POST") as res:
        click("新建会话")
    sid = res.value.json()["ID"]
    deleted_ok = False
    try:
        with page.expect_response(lambda r: r.url.endswith(sid) and r.request.method == "DELETE") as deleted:
            page.locator(".session").filter(has_text=sid[:12]).get_by_title("删除会话").click()
        deleted_ok = deleted.value.ok
        assert deleted_ok
    finally:
        if not deleted_ok:
            page.request.delete(base + "/api/v1/sessions/" + sid, headers={"Authorization": "Bearer " + key})
    click("执行记录")
    expect(page.locator("tbody tr").first).to_be_visible()
    page.get_by_placeholder("搜索 ID、用户或状态").fill("no-such-execution")
    expect(page.get_by_text("暂无匹配记录")).to_be_visible()
    page.get_by_placeholder("搜索 ID、用户或状态").fill("")
    click("反转排序")
    page.get_by_role("button",name="详情").first.click()
    expect(page.locator(".overlay")).to_contain_text("execution_id")
    page.locator(".overlay button").click()
    if page.get_by_role("button",name="下一页").count():
        click("下一页")
        click("上一页")
    if page.get_by_role("button",name="后一批").is_enabled():
        click("后一批")
        expect(page.get_by_text("第 2 批",exact=False)).to_be_visible()
        click("前一批")
    click("访问密钥")
    owner="ui"+secrets.token_hex(6)
    page.get_by_placeholder("用户 ID").fill(owner)
    page.locator("select[name=scope]").select_option("read")
    page.locator("input[name=hours]").fill("1")
    with page.expect_response(lambda r:r.url.endswith("/api-keys") and r.request.method=="POST") as creation:
        click("生成密钥")
    created=creation.value.json()
    try:
        token=created["key"]
        headers={"Authorization":"Bearer "+token}
        assert page.request.get(base+"/api/v1/sessions",headers=headers).ok
        assert page.request.post(base+"/api/v1/sessions",headers=headers).status==403
        click("隐藏")
        row=page.locator("tr").filter(has_text=owner)
        page.once("dialog",lambda d:d.accept())
        with page.expect_response(lambda r:r.url.endswith(created["id"]) and r.request.method=="DELETE"):
            row.get_by_role("button",name="撤销").click()
        expect(row).to_contain_text("已撤销")
        assert page.request.get(base+"/api/v1/sessions",headers=headers).status==401
    finally:
        page.request.delete(base+"/api/v1/api-keys/"+created["id"],headers={"Authorization":"Bearer "+key})
    assert not errors, errors
    browser.close()
    print("browser PASS")

