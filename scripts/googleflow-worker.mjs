// Run under ego-browser nodejs. Use only the visible, signed-in Google Flow
// editor and the administrator's own site. Never read or forward login material.
import { randomUUID } from "node:crypto";
import { readFile, writeFile, unlink } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

const models = {
    "nano-banana-2-lite": "Nano Banana 2 Lite",
    "nano-banana-2": "Nano Banana 2.1",
    "nano-banana-3": "Nano Banana 3",
    "veo-3.1-lite": "Veo 3.1 - Lite",
    "omni-flash-1.2": "Omni 1.2 Flash",
};
const base = "/api/admin/account-pool/googleflow";
const settings = 'button[aria-label="Settings trigger"]';
const modelButton = 'button[aria-label="Select model family"]';
const editor = '[role="textbox"][contenteditable="true"]';

async function checkAccount(flow, email) {
    const correct = await flow.evaluate((expected) => {
        if (location.origin !== "https://flow.google.com") return false;
        const label = document.querySelector('a[aria-label*="@"]')?.getAttribute("aria-label");
        return label?.toLowerCase().includes("(" + expected + ")") && !document.querySelector('[role="dialog"],iframe[title*="CAPTCHA"]');
    }, email);
    if (!correct) throw Error("请核对 Flow 登入邮箱并完成页面提示");
}

async function balance(flow) {
    if (!await flow.evaluate(() => !!document.querySelector('[aria-label="Credits display"]'))) {
        await flow.click('[aria-label="Account details"]', { label: "查看账号积分" });
    }
    await flow.waitForSelector('[aria-label="Credits display"]');
    const credits = await flow.evaluate(() => {
        const text = document.querySelector('[aria-label="Credits display"]').innerText;
        const value = text.match(/([\d,]+) Google Flow credits?/i);
        return value ? Number(value[1].replaceAll(",", "")) : null;
    });
    const center = await flow.evaluate(() => [Math.round(innerWidth / 2), Math.round(innerHeight / 2)]);
    await flow.mouse.click(...center, { label: "收起积分面板" });
    await flow.waitForFunction(() => !document.querySelector('[aria-label="Credits display"]'));
    return credits;
}

async function newProject(flow, email) {
    await checkAccount(flow, email);
    if (await flow.evaluate(() => location.pathname.includes("/project/"))) {
        await flow.click('button[aria-label="Home"]', { label: "返回 Flow 首页" });
    }
    const create = 'css=button:has-text("New project")';
    await flow.waitForSelector(create);
    await checkAccount(flow, email);
    await flow.click(create, { label: "创建独立任务项目" });
    await flow.waitForSelector('button[aria-label="Start generation"]', { timeout: 20000 });
    await checkAccount(flow, email);
    if (!await flow.evaluate(() => !!document.querySelector('button[aria-label="Settings trigger"]'))) {
        if (await flow.evaluate(() => !!document.querySelector('[aria-label="Agent settings"]') && !!document.querySelector('button[aria-label="Close"]'))) {
            await flow.click('button[aria-label="Close"]', { label: "收起助手面板" });
        }
        await flow.click('button[aria-label="Flow Agent"]', { label: "切换到标准生成" });
    }
    await flow.waitForSelector(settings);
}

export async function configure(flow, job) {
    const r = job.request;
    const name = models[r.model];
    const video = job.kind === "video";
    if (!name || !["16:9", "9:16", "1:1", "3:4", "4:3"].includes(r.aspectRatio)) throw Error("不支持的生成参数");
    const radio = (value) => flow.click(`css=[role=radio]:has-text("${value}")`, { label: "设置生成参数" });
    await flow.click(settings, { label: "打开 Flow 设置" });
    await radio(video ? "Video" : "Image");
    await flow.waitForSelector(modelButton);
    if (!await flow.evaluate(({ selector, name }) => document.querySelector(selector).innerText.includes(name), { selector: modelButton, name })) {
        await flow.click(modelButton, { label: "查看可用模型" });
        await flow.click(`css=[role=menuitem]:has-text("${name}")`, { label: "选择指定模型" });
    }
    if (video) {
        await radio(r.references?.length ? "Ingredients" : "Frames");
        await radio(r.aspectRatio);
        if (r.model === "omni-flash-1.2") {
            await radio("720p");
            const slider = 'input[aria-label="Length"]';
            await flow.press(slider, "Home");
            for (let n = 3; n < r.duration; n++) await flow.press(slider, "ArrowRight");
        }
    } else {
        const ratio = 'button[aria-label^="Aspect ratio:"]';
        await flow.click(ratio, { label: "查看画幅" });
        await flow.click(`loc=role:menuitemradio[name*="${r.aspectRatio}"]`, { label: "选择指定画幅" });
        if (await flow.evaluate(() => [...document.querySelectorAll('[role=radio]')].some(n => n.innerText === "1K"))) await radio(r.resolution);
    }
    await radio("x1");
    const check = await flow.evaluate(({ name, ratio, video, size, duration }) => {
        const selected = [...document.querySelectorAll('[role=radio][aria-checked=true]')].flatMap(n => n.innerText.split("\n"));
        const label = document.querySelector('button[aria-label="Select model family"]')?.innerText;
        const quoted = document.body.innerText.match(/Generating will use\s*(\d+) credits?/i);
        if (!label?.includes(name) || !selected.includes("x1") || !quoted) return false;
        if (!video) return selected.includes("Image") && document.querySelector('button[aria-label^="Aspect ratio:"]')?.ariaLabel.endsWith(ratio)
            && Number(quoted[1]) === 0 && (size === "1K" || selected.includes(size));
        if (!selected.includes("Video") || !selected.includes(ratio)) return false;
        return name === "Veo 3.1 - Lite" ? duration === 8 : selected.includes("720p") && document.body.innerText.includes(duration + " Sec");
    }, { name, ratio: r.aspectRatio, video, size: r.resolution, duration: r.duration });
    if (!check) throw Error("模型、数量、规格或积分与预期不符");
    await flow.keyboard.press("Escape");
    await flow.waitForFunction(() => !document.querySelector('button[aria-label="Select model family"]'));
}

async function addReference(flow, encoded) {
    const data = Buffer.from(encoded, "base64");
    const ext = data[0] === 0xff ? "jpg" : data[0] === 0x89 ? "png" : "webp";
    const path = join(tmpdir(), "flow-ref-" + randomUUID() + "." + ext);
    try {
        await writeFile(path, data, { flag: "wx", mode: 0o600 });
        await flow.click('button[aria-label="Add ingredients to the prompt box"]', { label: "添加参考图" });
        const upload = 'css=button:has-text("Upload media")';
        await flow.waitForSelector(upload);
        const chooser = flow.waitForFileChooser({ timeout: 10000 });
        await flow.click(upload, { label: "上传本次参考图" });
        await (await chooser).setFiles(path);
        await flow.waitForFunction(() => !!document.querySelector('[role=dialog]') || !document.querySelector('input[placeholder="Search assets"]'), undefined, { timeout: 45000 });
        if (await flow.evaluate(() => !!document.querySelector('[role=dialog]'))) throw Error("请先在 Flow 官网完成参考图上传确认");
    } finally {
        await unlink(path).catch(() => {});
    }
}

async function generate(flow, email, job) {
    const r = job.request;
    await configure(flow, job);
    for (const ref of r.references || []) await addReference(flow, ref);
    await checkAccount(flow, email);
    const tiles = "flow-grid-tile-container";
    const before = await flow.evaluate((selector) => document.querySelectorAll(selector).length, tiles);
    await flow.click(editor, { label: "输入本次任务提示词" });
    await flow.keyboard.insertText(r.prompt);
    const ready = await flow.evaluate(({ prompt, editor }) => {
        const box = document.querySelector(editor);
        return box && box.innerText.trim().replace(/\s+/g, " ") === prompt.trim().replace(/\s+/g, " ");
    }, { prompt: r.prompt, editor });
    if (!ready) throw Error("提示词与任务不符");
    await checkAccount(flow, email);
    await flow.click('button[aria-label="Start generation"]', { label: "提交一次 Flow 生成" });
    const video = job.kind === "video";
    const media = video ? "flow-video-tile" : "flow-image-tile img[data-media-id]";
    await flow.waitForFunction(({ tiles, before, media }) => {
        const items = document.querySelectorAll(tiles);
        return !!document.querySelector('[role=dialog]') || (items.length > before &&
            (items[0].querySelector(media) || /failed|try again|couldn.t generate/i.test(items[0].innerText)));
    }, { tiles, before, media }, { timeout: video ? 1200000 : 270000 });
    await checkAccount(flow, email);
    const tile = "css=" + tiles + " >> nth=0";
    if (!await flow.evaluate(({ tiles, media }) => !!document.querySelector(tiles)?.querySelector(media), { tiles, media })) throw Error("生成未完成");
    await flow.hover(tile, { label: "检查本次生成结果" });
    await flow.click("css=" + tiles + " button[aria-label='More options'] >> nth=0", { label: "打开成品菜单" });
    await flow.hover('css=[role=menuitem]:has-text("Download")', { label: "查看下载规格" });
    const downloadOption = video ? 'css=[role=menuitem]:has-text("720p")' : 'css=[role=menuitem]:has-text("Original size")';
    await flow.waitForSelector(downloadOption, { timeout: 8000 });
    const download = flow.waitForEvent("download", { timeout: 90000 });
    await flow.click(downloadOption, { label: "下载原始生成结果" });
    return readFile(await (await download).path());
}

export async function connect(admin, flow, { email, video = false, supports2K = false, references = false, site = "https://huantu.xyz" }) {
    email = email.toLowerCase().trim();
    if (new URL(site).protocol !== "https:" || new URL(site).origin !== site) throw Error("请使用 HTTPS 站点地址");
    const worker = { email, worker: randomUUID(), video, supports2K, references };
    const poll = async (fields) => {
        if (new URL(await admin.url()).origin !== site) throw Error("管理页已离开本站");
        const res = await admin.fetch(base + "/poll", {
            method: "POST", headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ ...worker, ...fields }), timeout: 25000,
        });
        if (!res.ok) throw Error("工作端连接失败 HTTP " + res.status);
        return JSON.parse(res.body).data;
    };
    const send = async (job, data) => {
        const ok = await admin.evaluate(async ({ site, endpoint, encoded, worker, account }) => {
            if (location.origin !== site) return false;
            const raw = atob(encoded);
            const bytes = new Uint8Array(raw.length);
            for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i);
            const res = await fetch(endpoint, { method: "POST", headers: { "Content-Type": "application/octet-stream", "X-Flow-Account": account, "X-Flow-Worker": worker }, body: bytes, redirect: "error" });
            return res.ok;
        }, { site, endpoint: base + "/jobs/" + encodeURIComponent(job.id) + (data ? "" : "?failed=1"), worker: worker.worker, account: job.accountId, encoded: data?.toString("base64") || "" });
        if (!ok) throw Error("回传结果失败");
    };
    await checkAccount(flow, email);
    if (!await flow.evaluate(() => location.pathname.includes("/project/") && !!document.querySelector("button[aria-label='Settings trigger']") && document.body.innerText.includes("Start creating or drop media"))) {
        await newProject(flow, email);
    }
    const project = await flow.url();
    const credits = await balance(flow);
    if (video && credits == null) throw Error("无法确认视频积分，请核对 Flow 账号状态");
    await poll({ heartbeat: true, credits });
    let used = false;
    let refreshed = Date.now();
    return {
        credits,
        disconnect: () => poll({ disconnect: true }),
        async next() {
            await checkAccount(flow, email);
            let latest;
            if (Date.now() - refreshed >= 10 * 60 * 1000) {
                latest = await balance(flow);
                refreshed = Date.now();
            }
            const job = await poll({ credits: latest });
            if (!job) return false;
            let data;
            const timer = setInterval(() => poll({ heartbeat: true }).catch(() => {}), 18000);
            try {
                if ((job.kind === "video" && !video) || (job.request.references?.length && !references)) throw Error("工作端未开启该能力");
                if (used || await flow.url() !== project || !await flow.evaluate(() => document.body.innerText.includes("Start creating or drop media"))) await newProject(flow, email);
                used = true;
                data = await generate(flow, email, job);
            } finally {
                clearInterval(timer);
                await send(job, data);
            }
            if (job.kind === "video") {
                await poll({ heartbeat: true, credits: await balance(flow) });
                refreshed = Date.now();
            }
            return true;
        },
    };
}

// Interactive entry point for an operator's own machine. The worker has no
// password store and stops when the operator takes over or sign-in is needed.
export async function run(options) {
    const { site, index, email } = options;
    const space = await taskSpace("Flow 工作端 " + index);
    const admin = space.page("p1");
    const flow = await space.newPage();
    let client;
    try {
        await admin.goto(site + "/admin/models?tab=pool&poolTab=accounts&provider=googleflow");
        await admin.waitForFunction(() => document.body.innerText.includes("导入账号"), undefined, { timeout: 15000 });
        await flow.goto("https://flow.google.com/u/" + index + "/");
        await flow.waitForSelector('a[aria-label*="@"]', { timeout: 15000 });
        await checkAccount(flow, email);
        client = await connect(admin, flow, options);
        console.log("已连接 Google Flow 号池。按 Ctrl+C 结束接单。");
        while (true) {
            if (await client.next()) console.log("已回传一份生成结果。");
        }
    } catch (err) {
        if (/EGO_(CONTROL|TASK_SPACE|SPACE|USER)/.test(err.code || "")) return;
        console.error("工作端已暂停，请检查管理员登录、Flow 账号和页面提示。");
        if (client) await client.disconnect().catch(() => {});
        await space.handOff();
    }
}
