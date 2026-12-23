#!/usr/bin/env python3
"""Sandbox only (clip-console.sh), never shipped: a phone's browser that films the Web Console picture by picture.

Each picture of the film is one screenshot. Between two of them the page is moved on by exactly one picture's time: a finger's scroll by its
place on the curve, the page's own transitions through their clock. So the film is even however slow the host draws, and shows what a phone
shows. What is tapped is tapped with a real touch.
"""
import argparse
import asyncio
import base64
import json
import os
import shutil
import subprocess
import tempfile

import websockets

WIDTH, HEIGHT, SCALE = 390, 844, 2

# Holds every transition at the film's time.
CLOCK = """window.__clip={t:0,seen:new Map(),tick(ms){this.t+=ms;for(const a of document.getAnimations()){if(!this.seen.has(a)){this.seen.set(a,this.t-ms);a.pause()}
const end=a.effect.getComputedTiming().endTime,at=this.t-this.seen.get(a);if(end===Infinity||at<end)a.currentTime=at;else{this.seen.delete(a);a.finish()}}}}"""


class Phone:
    def __init__(self, args):
        self.a, self.n, self.serial, self.waiting = args, 0, 0, {}
        self.dir = tempfile.mkdtemp(prefix="clip-")
        self.proc = subprocess.Popen(["chromium", "--headless=new", "--no-sandbox", "--disable-gpu", "--hide-scrollbars", "--remote-debugging-port=0", "--user-data-dir=" + self.dir,
                                      "--disable-background-networking", "--force-color-profile=srgb", "about:blank"], stdout=subprocess.DEVNULL, stderr=subprocess.PIPE, text=True)
        self.address = next(line.split()[-1] for line in self.proc.stderr if "DevTools listening on" in line)

    async def open(self):
        self.ws = await websockets.connect(self.address, max_size=None)
        self.reader = asyncio.create_task(self.read())
        self.session = None
        target = (await self.call("Target.createTarget", url="about:blank"))["targetId"]
        self.session = (await self.call("Target.attachToTarget", targetId=target, flatten=True))["sessionId"]
        await self.call("Page.enable")
        await self.call("Network.enable")
        await self.call("Emulation.setDeviceMetricsOverride", width=WIDTH, height=HEIGHT, deviceScaleFactor=SCALE, mobile=True)
        await self.call("Emulation.setTouchEmulationEnabled", enabled=True, maxTouchPoints=1)
        await self.call("Network.setCookie", name="stream_sync", value=self.a.token, url=self.a.url)
        await self.call("Page.navigate", url=self.a.url + "/")
        await asyncio.sleep(3)
        await self.js("document.documentElement.style.scrollBehavior='auto';" + CLOCK)

    async def read(self):
        async for raw in self.ws:
            m = json.loads(raw)
            f = self.waiting.pop(m.get("id"), None)
            if f:
                f.set_result(m)

    async def call(self, method, **params):
        self.serial += 1
        m = {"id": self.serial, "method": method, "params": params}
        if self.session:
            m["sessionId"] = self.session
        f = self.waiting[self.serial] = asyncio.get_running_loop().create_future()
        await self.ws.send(json.dumps(m))
        r = await asyncio.wait_for(f, 60)
        if "error" in r:
            raise RuntimeError("%s: %s" % (method, r["error"]))
        return r["result"]

    async def js(self, code):
        r = await self.call("Runtime.evaluate", expression=code, awaitPromise=True, returnByValue=True)
        if "exceptionDetails" in r:
            raise RuntimeError(code[:200] + "\n" + json.dumps(r["exceptionDetails"])[:900])
        return r["result"].get("value")

    async def shot(self, name=None):
        data = (await self.call("Page.captureScreenshot", format="png", optimizeForSpeed=True))["data"]
        if name is None:
            self.n += 1
            name = "f/%05d.png" % self.n
        with open(os.path.join(self.a.out, name), "wb") as f:
            f.write(base64.b64decode(data))

    async def frame(self, y=None):
        await self.js("%s__clip.tick(%f)" % ("" if y is None else "scrollTo(0,%f);" % y, 1000 / self.a.fps))
        await self.shot()

    async def hold(self, seconds):
        for _ in range(round(seconds * self.a.fps)):
            await self.frame()

    async def top(self, find, at):
        """Where to scroll so that the element stands `at` CSS pixels below the upper edge."""
        return await self.js("(()=>{const r=(%s).getBoundingClientRect();return Math.max(0,Math.min(document.documentElement.scrollHeight-innerHeight,scrollY+r.top-%f))})()" % (find, at))

    async def scroll(self, to, seconds):
        start, n = await self.js("scrollY"), max(1, round(seconds * self.a.fps))
        for i in range(1, n + 1):
            x = i / n
            await self.frame(start + (to - start) * (x * x * x * (x * (6 * x - 15) + 10)))

    async def tap(self, find):
        box = await self.js("(()=>{const r=(%s).getBoundingClientRect();return [r.left+r.width/2,r.top+r.height/2]})()" % find)
        await self.call("Input.dispatchTouchEvent", type="touchStart", touchPoints=[{"x": box[0], "y": box[1]}])
        await self.frame()
        await self.frame()
        await self.call("Input.dispatchTouchEvent", type="touchEnd", touchPoints=[])

    async def slide(self, find, start, end, seconds):
        """A slider pulled from one place to another (0 to 1 of its length). With the pointer: headless Chromium reports every second move of
        an emulated touch at half its place."""
        r = await self.js("(()=>{const r=(%s).getBoundingClientRect();return [r.left,r.width,r.top+r.height/2]})()" % find)
        x = lambda v: r[0] + 10 + (r[1] - 20) * v
        await self.call("Input.dispatchMouseEvent", type="mousePressed", x=x(start), y=r[2], button="left", buttons=1, clickCount=1)
        n = round(seconds * self.a.fps)
        for i in range(1, n + 1):
            k = i / n
            await self.call("Input.dispatchMouseEvent", type="mouseMoved", x=x(start + (end - start) * k * k * (3 - 2 * k)), y=r[2], button="left", buttons=1)
            await self.frame()
        await self.call("Input.dispatchMouseEvent", type="mouseReleased", x=x(end), y=r[2], button="left", buttons=0, clickCount=1)

    async def go(self, find, seconds):
        """A tap on a link of the page's own menu, which scrolls there smoothly."""
        start = await self.js("scrollY")
        await self.tap(find)
        await self.until("scrollY!=%f" % start)
        end = await self.js("(()=>{const y=scrollY;scrollTo(0,%f);return y})()" % start)
        await self.scroll(end, seconds)

    async def until(self, condition, most=8):
        """Waits, without a picture, for an answer of the service (on a phone in the same network it takes milliseconds)."""
        for _ in range(most * 20):
            if await self.js("!!(%s)" % condition):
                return
            await asyncio.sleep(.05)
        raise RuntimeError("never true: " + condition)

    def close(self):
        self.proc.kill()
        self.proc.wait()
        shutil.rmtree(self.dir, ignore_errors=True)


def row(toggle):
    return "document.querySelector('[data-toggle=%s]').closest('.setting')" % toggle


async def look(p):
    """--look: the page as one long picture, and its text: for whoever writes the scene."""
    h = await p.js("document.documentElement.scrollHeight")
    data = (await p.call("Page.captureScreenshot", format="png", captureBeyondViewport=True, clip={"x": 0, "y": 0, "width": WIDTH, "height": min(h, 8000), "scale": .5}))["data"]
    open(p.a.out + "/look.png", "wb").write(base64.b64decode(data))
    print(h, await p.js(p.a.look) if p.a.look != "-" else "")


async def main():
    q = argparse.ArgumentParser()
    q.add_argument("--url", required=True)
    q.add_argument("--token", required=True)
    q.add_argument("--out", required=True)
    q.add_argument("--fps", type=int, default=30)
    q.add_argument("--look")
    q.add_argument("--scene", default="console")
    a = q.parse_args()
    shutil.rmtree(a.out + "/f", ignore_errors=True)
    os.makedirs(a.out + "/f")
    p = Phone(a)
    try:
        await p.open()
        await (look(p) if a.look else globals()["scene_" + a.scene](p))
        print(p.n, "pictures")
    finally:
        p.close()


async def scene_console(p):
    """The page of a PRIME 4: a playlist of the signed-in service, two sound settings, the language."""
    button = "[...document.querySelectorAll('#rows button')][%d]"
    await p.hold(.9)
    await p.scroll(await p.top("document.getElementById('browse')", 560), 1.5)
    await p.hold(.25)
    await p.tap("document.getElementById('browse')")
    await p.until("document.querySelectorAll('#rows button').length>3")
    await p.hold(.2)
    await p.scroll(await p.top(button % 1 + ".parentElement", 62), 1.6)
    await p.hold(.7)
    await p.tap(button % 1)
    await p.until("document.getElementById('heading').textContent.includes('Friday')")
    await p.hold(.15)
    await p.scroll(await p.top("document.getElementById('heading')", 70), .5)
    await p.hold(1.1)
    await p.go("document.querySelector('.nav a[href=\"#s-deck\"]')", .9)
    await p.hold(.35)
    await p.scroll(await p.top(row("masterLimiter"), 300), 1.3)
    await p.hold(.3)
    await p.tap(row("masterLimiter") + ".querySelector('input')")
    await p.hold(.7)
    await p.tap(row("outputEq") + ".querySelector('input')")
    await p.until("document.querySelector('[data-num=outputEqLow]').getBoundingClientRect().height>0")
    await p.hold(.7)
    await p.slide("document.querySelector('[data-num=outputEqLow]')", .5, .68, .8)
    await p.hold(.7)
    await p.go("document.querySelector('.nav a[href=\"#s-music\"]')", .9)
    await p.scroll(0, .5)
    await p.hold(.2)
    await p.tap("document.querySelectorAll('.langs button')[2]")
    await p.hold(1.5)
    await p.tap("document.querySelectorAll('.langs button')[0]")
    await p.hold(1.0)


if __name__ == "__main__":
    asyncio.run(main())
