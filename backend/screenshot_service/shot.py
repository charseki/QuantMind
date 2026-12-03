"""QuantMind 看板截图服务

GET /health
GET /shot?section=overview|amount|heat&token=JWT&user=<urlencoded JSON>
    → image/png（对应看板模块的元素截图）

鉴权：由后端传入已签发的 JWT 与用户信息，本服务只负责注入 localStorage 并截图。
"""
import json
import os
import threading
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

from selenium import webdriver
from selenium.webdriver.chrome.options import Options
from selenium.webdriver.chrome.service import Service
from selenium.webdriver.common.by import By
from selenium.webdriver.support.ui import WebDriverWait

DASHBOARD_URL = os.environ.get("DASHBOARD_URL", "http://frontend/")
CHROME_BIN = os.environ.get("CHROME_BIN", "/usr/bin/chromium")
CHROMEDRIVER = os.environ.get("CHROMEDRIVER", "/usr/bin/chromedriver")
PORT = int(os.environ.get("PORT", "9090"))
VIEWPORT_W = int(os.environ.get("VIEWPORT_W", "1400"))

SECTIONS = {
    "overview": {"id": "dash-overview"},
    "amount": {"id": "dash-amount"},
    "heat": {"id": "dash-heat"},
}

WAIT_SECONDS = int(os.environ.get("DATA_READY_TIMEOUT", "90"))

_shot_lock = threading.Lock()


def _make_driver():
    opts = Options()
    opts.binary_location = CHROME_BIN
    opts.add_argument("--headless=new")
    opts.add_argument("--no-sandbox")
    opts.add_argument("--disable-dev-shm-usage")
    opts.add_argument("--disable-gpu")
    opts.add_argument("--hide-scrollbars")
    opts.add_argument("--lang=zh-CN")
    opts.add_argument(f"--window-size={VIEWPORT_W},1300")
    opts.add_argument("--force-device-scale-factor=1")
    opts.add_experimental_option("excludeSwitches", ["enable-logging"])
    return webdriver.Chrome(service=Service(CHROMEDRIVER), options=opts)


def capture(section: str, token: str, user_json: str) -> bytes:
    meta = SECTIONS[section]
    driver = _make_driver()
    try:
        driver.execute_cdp_cmd("Emulation.setDeviceMetricsOverride", {
            "width": VIEWPORT_W, "height": 1300, "deviceScaleFactor": 2, "mobile": False,
        })
        driver.get(DASHBOARD_URL)
        driver.execute_script(
            "localStorage.setItem('token', arguments[0]);"
            "localStorage.setItem('user', arguments[1]);",
            token, user_json,
        )
        driver.get(DASHBOARD_URL)

        wait = WebDriverWait(driver, WAIT_SECONDS, poll_frequency=0.5)
        # 1) 模块容器出现
        el = wait.until(lambda d: d.find_element(By.ID, meta["id"]))
        # 2) 数据就绪标记：前端只在「数据已加载 + 行情日期=当天」时置 data-ready=1，
        #    避免把空数据/昨天数据截进收盘邮件
        wait.until(lambda d: d.find_element(By.ID, meta["id"]).get_attribute("data-ready") == "1")
        # 3) 等字体与图表完成最后一帧
        try:
            WebDriverWait(driver, 10).until(lambda d: d.execute_script("return document.fonts.status") == "loaded")
        except Exception:
            pass
        import time as _t
        _t.sleep(2.0)
        driver.execute_script("arguments[0].scrollIntoView({block:'center'});", el)
        _t.sleep(0.4)
        el = driver.find_element(By.ID, meta["id"])
        png = el.screenshot_as_png
        if not png or len(png) < 3000:
            raise RuntimeError("screenshot too small: %d bytes" % len(png))
        return png
    finally:
        try:
            driver.quit()
        except Exception:
            pass


class Handler(BaseHTTPRequestHandler):
    def log_message(self, fmt, *args):
        print("[shot] " + fmt % args, flush=True)

    def _send(self, code, body, ctype="application/json; charset=utf-8"):
        self.send_response(code)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        parsed = urllib.parse.urlparse(self.path)
        qs = urllib.parse.parse_qs(parsed.query)
        if parsed.path == "/health":
            return self._send(200, json.dumps({"ok": True}).encode())
        if parsed.path != "/shot":
            return self._send(404, json.dumps({"ok": False, "error": "not found"}).encode())

        section = (qs.get("section") or [""])[0]
        token = (qs.get("token") or [""])[0]
        user_json = (qs.get("user") or ["{}"])[0]
        if section not in SECTIONS:
            return self._send(400, json.dumps({"ok": False, "error": "unknown section"}).encode())
        if not token:
            return self._send(401, json.dumps({"ok": False, "error": "missing token"}).encode())

        with _shot_lock:
            try:
                png = capture(section, token, user_json)
            except Exception as exc:  # noqa: BLE001
                print("[shot] capture failed: %r" % (exc,), flush=True)
                return self._send(500, json.dumps({"ok": False, "error": str(exc)}).encode())
        self._send(200, png, "image/png")


if __name__ == "__main__":
    print(f"[shot] listening on :{PORT}, dashboard={DASHBOARD_URL}", flush=True)
    ThreadingHTTPServer(("0.0.0.0", PORT), Handler).serve_forever()
