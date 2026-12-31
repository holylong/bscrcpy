'use strict';

/**
 * @typedef {{serial: string, model: string, state: string}} Device
 * @typedef {{
 *   Devices(): Promise<Device[]>, Start(serial: string, settings: ReturnType<typeof options>): Promise<void>,
 *   Stop(): Promise<void>, Running(): Promise<boolean>, Log(): Promise<string>,
 *   Connect(endpoint: string): Promise<void>, Pair(endpoint: string, code: string): Promise<void>
 * }} Controller
 * @typedef {Record<'scan' | 'wireless' | 'theme' | 'reset' | 'launch', HTMLButtonElement> & {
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
let toastTimer;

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
    launch.disabled = busy;
    launch.classList.toggle('running', running);
    launch.querySelector('use').setAttribute('href', running ? '#stop' : '#play');
    launch.querySelector('span').textContent = running ? (busy ? '正在停止…' : '停止投屏') : (busy ? '正在启动…' : '开始投屏');
    showDevice();
}

function save() {
    updateControls();
    try {
        localStorage.setItem('bscrcpy', JSON.stringify({ ...options(), dark: document.documentElement.classList.contains('dark') }));
    } catch {
        notice('当前环境无法保存偏好设置');
    }
}

function restore() {
    try {
        const values = JSON.parse(localStorage.getItem('bscrcpy') || '{}');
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
$('reset').onclick = () => {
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
    $('status').textContent = status;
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
        }
    } catch (error) {
        notice(String(error));
        await scan();
    } finally {
        busy = false;
        updateControls();
    }
};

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
            updateControls();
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
    dialog.append(close);
}
for (const button of document.querySelectorAll('[data-dialog]')) {
    if (!(button instanceof HTMLButtonElement)) continue;
    button.onclick = () => {
        const dialog = /** @type {HTMLDialogElement} */ ($(button.dataset.dialog));
        dialog.showModal();
        if (dialog === network) networkMode(false);
        if (dialog === $('logsDialog')) showLogs();
    };
}

restore();
if (api) poll();
