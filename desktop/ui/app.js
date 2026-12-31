'use strict';

/**
 * @typedef {{serial: string, model: string, state: string}} Device
 * @typedef {{
 *   Devices(): Promise<Device[]>, Start(serial: string, settings: ReturnType<typeof options>): Promise<void>,
 *   Stop(): Promise<void>, Running(): Promise<boolean>, Log(): Promise<string>,
 *   Embed(area: {x:number, y:number, width:number, height:number, hidden:boolean}): Promise<boolean>,
 *   Detach(drop: boolean): Promise<void>,
 *   Connect(endpoint: string): Promise<void>, Pair(endpoint: string, code: string): Promise<void>
 * }} Controller
 * @typedef {Record<'scan' | 'wireless' | 'theme' | 'reset' | 'launch' | 'inside' | 'outside' | 'gripHandle' | 'toggleWindow', HTMLButtonElement> & {
 *   settings: HTMLFormElement, networkForm: HTMLFormElement, devices: HTMLSelectElement,
 *   closeButton: HTMLTemplateElement, guide: HTMLDialogElement, logsDialog: HTMLDialogElement,
 *   network: HTMLDialogElement
 * }} Elements
 */
const api = /** @type {Window & {go?: {main: {Controller: Controller}}}} */ (window).go?.main?.Controller;
/** @template {string} K @param {K} id */
const $ = id => /** @type {K extends keyof Elements ? Elements[K] : HTMLElement} */ (document.getElementById(id));
const settings = $('settings');
const fields = /** @type {HTMLFormControlsCollection & Record<'size'|'fps'|'bitrate'|'codec', HTMLSelectElement> & Record<'audio'|'control'|'top'|'screenOff', HTMLInputElement>} */ (settings.elements);
const controls = /** @type {NodeListOf<HTMLInputElement|HTMLSelectElement>} */ (settings.querySelectorAll('input, select'));
const launch = $('launch');
const picker = $('devices');
const network = $('network');
const networkForm = $('networkForm');
const { address, code } = /** @type {HTMLFormControlsCollection & Record<'address'|'code', HTMLInputElement>} */ (networkForm.elements);
const submit = networkForm.querySelector('button');
const desktopOnly = '请从应用菜单启动 Bscrcpy 桌面程序以连接设备';
let devices = [];
let scanError = '';
let pendingScan;
let running = false;
let busy = false;
let separating = false;
let toastTimer;
let standalone = false;
let dock = null;
const grip = $('gripHandle');
const toggleWindow = $('toggleWindow');

function notice(message) {
    clearTimeout(toastTimer);
    $('toast').textContent = message;
    $('toast').hidden = false;
    toastTimer = setTimeout(() => { $('toast').hidden = true; }, 4200);
}

function options() {
    return {
        size: Number(fields.size.value), fps: Number(fields.fps.value),
        bitrate: Number(fields.bitrate.value), codec: fields.codec.value,
        audio: fields.audio.checked, control: fields.control.checked,
        top: fields.top.checked, screenOff: fields.screenOff.checked,
    };
}

function applyTheme(dark) {
    document.documentElement.classList.toggle('dark', dark);
    $('theme').querySelector('use').setAttribute('href', dark ? '#sun' : '#moon');
    $('theme').title = dark ? '切换浅色模式' : '切换深色模式';
    $('theme').setAttribute('aria-label', $('theme').title);
}

function updateControls() {
    const lock = running || busy;
    for (const input of controls) input.disabled = lock;
    if (!fields.control.checked) {
        fields.screenOff.checked = false;
        fields.screenOff.disabled = true;
    }
    $('needsControl').hidden = fields.control.checked;
    $('reset').disabled = picker.disabled = $('scan').disabled = $('wireless').disabled = lock;
    $('inside').disabled = $('outside').disabled = lock;
    $('inside').setAttribute('aria-pressed', String(!standalone));
    $('outside').setAttribute('aria-pressed', String(standalone));
    $('reset').hidden = running;
    toggleWindow.hidden = !running;
    grip.disabled = toggleWindow.disabled = busy || separating || (!!dock && !dock.ready);
    grip.hidden = $('screen').hidden = !dock;
    $('dashboard').hidden = !!dock;
    document.body.classList.toggle('embedded', !!dock);
    $('loading').hidden = !!dock?.ready;
    toggleWindow.querySelector('span').textContent = dock ? '独立窗口' : '收回主窗口';
    toggleWindow.querySelector('use').setAttribute('href', dock ? '#popout' : '#dock');
    launch.disabled = busy || separating;
    launch.classList.toggle('running', running);
    launch.querySelector('use').setAttribute('href', running ? '#stop' : '#play');
    launch.querySelector('span').textContent = running ? (busy ? '正在停止…' : '停止投屏') : (busy ? '正在启动…' : '开始投屏');
    showDevice();
}

function save() {
    updateControls();
    try {
        localStorage.setItem('bscrcpy', JSON.stringify({ ...options(), standalone, dark: document.documentElement.classList.contains('dark') }));
    } catch {
        notice('当前环境无法保存偏好设置');
    }
}

function restore() {
    try {
        const values = JSON.parse(localStorage.getItem('bscrcpy') || '{}');
        standalone = values.standalone === true;
        applyTheme(values.dark === true);
        for (const input of controls) {
            const value = values[input.name];
            if (input instanceof HTMLInputElement && typeof value === 'boolean') input.checked = value;
            if (input instanceof HTMLSelectElement && Array.from(input.options).some(o => o.value === String(value))) input.value = value;
        }
    } catch {
        settings.reset();
    }
    updateControls();
}

$('theme').onclick = () => {
    applyTheme(!document.documentElement.classList.contains('dark'));
    save();
};
$('inside').onclick = () => { standalone = false; save(); };
$('outside').onclick = () => { standalone = true; save(); };
$('reset').onclick = () => {
    standalone = false;
    settings.reset();
    save();
    notice('已恢复默认投屏设置');
};
settings.onchange = save;

function selected() {
    return devices.find(d => d.serial === picker.value);
}

function showDevice() {
    const device = selected();
    $('picker').hidden = !device;
    $('heading').hidden = !!device;
    $('heading').textContent = scanError ? '无法检测设备' : '等待设备连接';
    let status = '未连接';
    let message = '请开启手机的 USB 调试，并使用数据线连接电脑';
    if (scanError) {
        status = 'ADB 异常';
        message = scanError;
    } else if (device?.state === 'device') {
        const serial = device.serial;
        const type = serial.startsWith('emulator-') ? '模拟器' : /:|adb-tls-connect/.test(serial) ? '无线' : 'USB';
        status = running ? '投屏中' : '已连接';
        message = `${type} · ${serial}`;
    } else if (device?.state === 'no permissions') {
        status = '无权限';
        message = '请检查当前用户的 USB 访问权限和 udev 规则';
    } else if (['unauthorized', 'authorizing'].includes(device?.state)) {
        status = '待授权';
        message = '请解锁手机，并在弹窗中允许这台电脑进行调试';
    } else if (device) {
        status = '设备不可用';
        message = '设备处于离线或非正常启动状态，请重新连接';
    }
    $('subtitle').textContent = message;
    if (dock) status += ` · ${device?.model || device?.serial || ''}`;
    const text = document.createElement('span');
    text.textContent = status;
    $('status').replaceChildren(text);
    $('status').dataset.state = device?.state === 'device' ? 'ok' : (device || scanError ? 'warn' : '');
}

async function scan(preferred) {
    if (!api || running) return;
    if (pendingScan) return pendingScan;
    pendingScan = api.Devices().then(list => {
        scanError = '';
        if (!preferred && JSON.stringify(list) === JSON.stringify(devices)) return;
        const serial = preferred || picker.value;
        devices = list;
        picker.replaceChildren(...devices.map(d => {
            const sameModel = devices.some(other => other.model === d.model && other.serial !== d.serial);
            const title = d.model && sameModel ? `${d.model} · ${d.serial}` : d.model || d.serial;
            return new Option(title, d.serial);
        }));
        const target = devices.find(d => d.serial === serial) || devices.find(d => d.state === 'device') || devices[0];
        if (target) picker.value = target.serial;
    }).catch(error => {
        scanError = String(error);
        devices = [];
        picker.replaceChildren();
    }).finally(() => {
        pendingScan = null;
        showDevice();
    });
    return pendingScan;
}

picker.onchange = showDevice;
$('scan').onclick = async () => {
    if (!api) return notice(desktopOnly);
    $('scan').disabled = true;
    await scan();
    updateControls();
    notice(scanError || (devices.length ? `已检测到 ${devices.length} 台设备` : '未检测到设备，请检查 USB 调试和数据线'));
};

launch.onclick = async () => {
    if (!api) return notice(desktopOnly);
    const target = picker.value;
    busy = true;
    updateControls();
    try {
        if (running) {
            await api.Stop();
            dock = null;
            running = false;
            await scan();
        } else {
            if (pendingScan) await pendingScan;
            if (target && target !== picker.value) return notice('设备已变化，请重新选择设备');
            if (!target) {
                await scan();
                if (scanError) return notice(scanError);
                if (!selected()) return $('guide').showModal();
                if (devices.length > 1) return notice('检测到多台设备，请先选择要投屏的设备');
            }
            if (selected().state !== 'device') return notice($('subtitle').textContent);
            await api.Start(selected().serial, options());
            running = true;
            if (!standalone) beginDock();
        }
    } catch (error) {
        notice(String(error));
        await scan();
    } finally {
        busy = false;
        updateControls();
    }
};

function beginDock() {
    dock = { deadline: Date.now() + 15000, ready: false, syncing: null, pending: false, retry: 0 };
    updateControls();
    requestAnimationFrame(syncViewport);
}

// Coalesce layout changes while the previous native call is in flight. A
// stopped session's delayed callbacks must not change the next session.
async function syncViewport() {
    const current = dock;
    if (!current || busy || separating) return;
    clearTimeout(current.retry);
    if (current.syncing) {
        current.pending = true;
        return;
    }
    const rect = $('screen').getBoundingClientRect();
    if (!rect.width || !rect.height) return;
    const pixels = value => Math.round(value * window.devicePixelRatio);
    try {
        current.syncing = api.Embed({
            x: pixels(rect.left), y: pixels(rect.top), width: pixels(rect.right) - pixels(rect.left),
            height: pixels(rect.bottom) - pixels(rect.top), hidden: !!document.querySelector('dialog[open]'),
        });
        const ready = await current.syncing;
        if (dock !== current || busy) return;
        if (!ready && Date.now() > current.deadline) throw '未找到可内嵌的投屏画面，请查看独立窗口或运行日志';
        if (ready && !current.ready) {
            current.ready = true;
            updateControls();
        }
    } catch (error) {
        if (dock !== current || busy) return;
        dock = null;
        updateControls();
        notice(String(error));
    } finally {
        current.syncing = null;
        if (dock === current && !busy && !separating) {
            if (current.pending) {
                current.pending = false;
                requestAnimationFrame(syncViewport);
            } else if (!current.ready) {
                current.retry = setTimeout(() => { if (dock === current && !current.ready) syncViewport(); }, 100);
            }
        }
    }
}

async function separate(drop) {
    if (!dock?.ready || busy || separating) return;
    separating = true;
    updateControls();
    try {
        // Finish any pending resize first, so it cannot reattach after a drop.
        if (dock.syncing) await dock.syncing;
        if (dock) await api.Detach(drop);
        dock = null;
    } catch (error) {
        if (dock) notice(String(error));
    } finally {
        separating = false;
        updateControls();
    }
}

toggleWindow.onclick = () => dock ? separate(false) : beginDock();
new ResizeObserver(syncViewport).observe($('screen'));
window.addEventListener('resize', syncViewport);

// Capture only the handle: drags on the actual screen belong to the phone.
let dragStart;
function cancelDrag() {
    dragStart = null;
    grip.classList.remove('dragging');
    grip.querySelector('span').textContent = '拖出为独立窗口';
}
grip.onpointerdown = e => {
    if (e.button !== 0 || !e.isPrimary) return;
    grip.setPointerCapture(e.pointerId);
    dragStart = { x: e.clientX, y: e.clientY };
};
grip.onpointermove = e => {
    if (dragStart && Math.hypot(e.clientX - dragStart.x, e.clientY - dragStart.y) >= 6) {
        grip.classList.add('dragging');
        grip.querySelector('span').textContent = '松开以分离窗口';
    }
};
grip.onpointerup = () => {
    if (grip.classList.contains('dragging')) separate(true);
    cancelDrag();
};
grip.onlostpointercapture = grip.onpointercancel = cancelDrag;
grip.onclick = () => separate(false);

// Poll only the active child during a session; do not keep spawning adb then.
async function poll() {
    if (!busy && running) {
        let active = false;
        try {
            active = await api.Running();
        } catch (error) {
            notice(String(error));
        }
        if (!busy && !active) {
            running = false;
            dock = null;
            updateControls();
        } else if (active && dock?.ready) {
            // SDL may resize its own window when the phone rotates.
            syncViewport();
        }
    }
    if (!busy && !running && !network.open) await scan();
    setTimeout(poll, running ? 750 : 3000);
}

function networkMode(pairing) {
    $('pairTab').setAttribute('aria-pressed', String(pairing));
    $('connectTab').setAttribute('aria-pressed', String(!pairing));
    $('codeRow').hidden = code.disabled = !pairing;
    code.value = '';
    address.value = '';
    address.placeholder = pairing ? '192.168.1.100:37123' : '192.168.1.100:5555';
    $('networkTip').textContent = '';
    $('networkTip').classList.remove('error');
    $('instructions').textContent = pairing
        ? '在 Android 11 及以上手机中打开「无线调试 → 使用配对码配对设备」，保持弹窗打开并填写以下信息。'
        : '请连接同一 Wi-Fi，输入手机「无线调试」主页显示的 IP 地址和端口。首次使用请先配对。';
    submit.textContent = pairing ? '配对' : '连接';
    address.focus();
}

$('pairTab').onclick = () => networkMode(true);
$('connectTab').onclick = () => networkMode(false);
network.onclose = () => { code.value = ''; };
networkForm.onsubmit = async event => {
    event.preventDefault();
    const endpoint = address.value.trim();
    const pairing = !code.disabled;
    const tip = $('networkTip');
    const buttons = network.querySelectorAll('button');
    for (const button of buttons) button.disabled = true;
    network.oncancel = event => event.preventDefault();
    address.readOnly = code.readOnly = true;
    tip.classList.remove('error');
    tip.textContent = pairing ? '正在配对…' : '正在连接…';
    try {
        if (!api) throw desktopOnly;
        if (pairing) {
            await api.Pair(endpoint, code.value);
            networkMode(false);
            tip.textContent = '配对成功！请改用无线调试主页上的连接端口。';
        } else {
            await api.Connect(endpoint);
            if (pendingScan) await pendingScan;
            await scan(endpoint);
            network.close();
            notice(scanError || (selected()?.serial === endpoint ? '已添加无线设备' : '已发起连接，正在等待设备上线'));
        }
    } catch (error) {
        tip.textContent = String(error);
        tip.classList.add('error');
    } finally {
        code.value = '';
        network.oncancel = null;
        address.readOnly = code.readOnly = false;
        for (const button of buttons) button.disabled = false;
    }
};

async function showLogs() {
    const output = $('logText');
    try {
        const text = api ? await api.Log() : desktopOnly;
        output.textContent = text || '暂无运行日志';
        output.scrollTop = output.scrollHeight;
    } catch (error) {
        output.textContent = String(error);
    }
}

for (const dialog of document.querySelectorAll('dialog')) {
    const close = /** @type {HTMLButtonElement} */ ($('closeButton').content.firstElementChild.cloneNode(true));
    close.onclick = () => dialog.close();
    dialog.addEventListener('close', syncViewport);
    dialog.append(close);
}
for (const button of document.querySelectorAll('[data-dialog]')) {
    if (!(button instanceof HTMLButtonElement)) continue;
    button.onclick = () => {
        const dialog = /** @type {HTMLDialogElement} */ ($(button.dataset.dialog));
        dialog.showModal();
        syncViewport();
        if (dialog === network) networkMode(false);
        if (dialog === $('logsDialog')) showLogs();
    };
}

restore();
if (api) poll();
