<script lang="ts">
  import { onMount } from 'svelte';
  import { Service } from '../bindings/github.com/patyhank/linzone-hub/internal/app/index.js';
  import { NotificationService } from '../bindings/github.com/wailsapp/wails/v3/pkg/services/notifications/index.js';
  import { translate, type Language } from './i18n';

  type DeviceSummary = { index: number; path: string; model: string; product: string; manufacturer: string; serial: string; vendorId: number; productId: number; usagePage: number; usage: number; interface: number; kind: 'headset' | 'buds' | 'mouse' | 'keyboard' | string; isBuds: boolean };
  type BatteryCell = { percent: number; status: number };
  type VolumeState = { mute: number; raw: number; percent: number };
  type AmbientState = { mode: number; ambientRaw: number; ambientPercent: number; voiceFocus: boolean };
  type MouseButtonState = { buttonIndex: number; typeDef: number; keyType: number; keyCode1: number; keyCode2: number };
  type MouseState = { currentProfile: number; dpi: number; reportRateHz: number; lodLevel: number; sensorSnap: boolean; motionSync: boolean; ledBrightness: number; ledRed: number; ledGreen: number; ledBlue: number; rfStatus: number; buttons: MouseButtonState[] };
  type SimpleState = { eventId: number; value?: number | null; raw: number[] };
  type DeviceState = {
    device: DeviceSummary;
    battery: { headset?: BatteryCell | null; left?: BatteryCell | null; right?: BatteryCell | null; case?: BatteryCell | null };
    headphoneVolume?: VolumeState | null; micVolume?: VolumeState | null; ambient?: AmbientState | null; mouse?: MouseState | null; gameChatMix?: SimpleState | null; sidetone?: VolumeState | null;
    surround?: SimpleState | null; btStatus?: SimpleState | null; btSoundQuality?: SimpleState | null; btStartupMode?: SimpleState | null; autoPowerOff?: SimpleState | null; ncStartupMode?: SimpleState | null; connectionMode?: SimpleState | null; assignable?: SimpleState | null;
    warnings: string[];
  };
  type Profile = { id: number; name: string; preset: string; axis: string; eq: number[]; controls: Record<string, number | boolean> };
  type ModelIconMap = { products?: Record<string, { marketing_name: string; icon_file: string }>; pid_map?: Record<string, string> };

  let language = $state<Language>('zh-TW');
  function t(text: string): string { return translate(language, text); }

  const eqBands = ['31.5', '63', '125', '250', '500', '1k', '2k', '4k', '8k', '16k'];
  const defaultBatteryPollIntervalSeconds = 300;
  const minBatteryPollIntervalSeconds = 30;
  const maxBatteryPollIntervalSeconds = 3600;
  const batteryAlertThresholds = [50, 25, 10] as const;
  const eqPresets = ['FLAT', 'BASS BOOST', 'MUSIC / VIDEO', 'FPS', 'CUSTOM'];
  const eqAxes = ['STANDARD', 'IMMERSION', 'VICTORY'];
  const tabs = ['Live', 'Profiles', 'Bluetooth', 'Buttons', 'Spatial', 'Settings'] as const;
  const touchActions = [
    ['Mic mute', 1], ['Volume up', 2], ['Volume down', 3], ['NC / Ambient / Off', 4], ['Game up', 5], ['Chat up', 6], ['Play / Pause', 7], ['Previous', 8], ['Next', 9], ['Quick attention', 10], ['No function', 255],
  ] as const;
  const autoPower = [0, 5, 15, 30, 60, 180];
  const reportRates = [500, 1000, 2000, 4000, 8000];
  const mouseButtons = [[1, 'Left'], [2, 'Right'], [3, 'Middle'], [4, 'Side 1'], [5, 'Side 2']] as const;
  const mouseTypeDefs = [[255, 'Default'], [0, 'Off'], [64, 'Remap']] as const;
  const mouseKeyTypes = [[255, 'Empty'], [0, 'Mouse'], [1, 'Keyboard'], [2, 'Media']] as const;
  const mousePresets = [
    { label: 'Default', typeDef: 255, keyType: 255, keyCode1: 0, keyCode2: 0 },
    { label: 'Off', typeDef: 0, keyType: 255, keyCode1: 0, keyCode2: 0 },
    { label: 'Mouse Left', typeDef: 64, keyType: 0, keyCode1: 1, keyCode2: 0 },
    { label: 'Mouse Right', typeDef: 64, keyType: 0, keyCode1: 2, keyCode2: 0 },
    { label: 'Mouse Middle', typeDef: 64, keyType: 0, keyCode1: 3, keyCode2: 0 },
    { label: 'Mouse Button 4', typeDef: 64, keyType: 0, keyCode1: 4, keyCode2: 0 },
    { label: 'Mouse Button 5', typeDef: 64, keyType: 0, keyCode1: 5, keyCode2: 0 },
    { label: 'Play / Pause', typeDef: 64, keyType: 2, keyCode1: 0xCD, keyCode2: 0 },
    { label: 'Previous Track', typeDef: 64, keyType: 2, keyCode1: 0xB6, keyCode2: 0 },
    { label: 'Next Track', typeDef: 64, keyType: 2, keyCode1: 0xB5, keyCode2: 0 },
    { label: 'Mute', typeDef: 64, keyType: 2, keyCode1: 0xE2, keyCode2: 0 },
    { label: 'Volume Down', typeDef: 64, keyType: 2, keyCode1: 0xEA, keyCode2: 0 },
    { label: 'Volume Up', typeDef: 64, keyType: 2, keyCode1: 0xE9, keyCode2: 0 },
  ];

  let devices: DeviceSummary[] = $state([]);
  let selectedIndex = $state(0);
  let deviceState: DeviceState | null = $state(null);
  let modelMap: ModelIconMap = $state({});
  let activeTab: (typeof tabs)[number] = $state('Live');
  let loading = $state(false);
  let message = $state<{ key: string; values: Record<string, string>; translatedValues: string[] }>({ key: 'Ready', values: {}, translatedValues: [] });
  let error = $state('');

  function setMessage(key: string, values: Record<string, string> = {}, translatedValues: string[] = []) {
    message = { key, values, translatedValues };
  }
  function changeLanguage() {
    localStorage.setItem('linzone.language', language);
    document.documentElement.lang = language;
  }
  function messageText(): string {
    return t(message.key).replace(/\{(\w+)\}/g, (match, key: string) => {
      const value = message.values[key];
      return value === undefined ? match : message.translatedValues.includes(key) ? t(value) : value;
    });
  }

  let headphoneVolume = $state(50), micVolume = $state(50), sidetone = $state(20), gameChatMix = $state(50);
  let ambientMode = $state(2), ambientLevel = $state(50), voiceFocus = $state(false);
  let surroundEnabled = $state(false), ncStartupMode = $state(0), btQuality = $state(0), btStartup = $state(0), autoPowerOff = $state(30), connectionMode = $state(0), incomingPermission = $state(true);
  let assignSlot = $state(0), assignAction = $state(1);
  let mouseProfile = $state(1), mouseDpi = $state(800), mouseReportRate = $state(1000), mouseLod = $state(1), mouseBrightness = $state(128), mouseRed = $state(255), mouseGreen = $state(255), mouseBlue = $state(255), mouseMotionSync = $state(false), mouseSensorSnap = $state(false);
  let mouseButtonIndex = $state(4), mouseButtonTypeDef = $state(255), mouseButtonKeyType = $state(255), mouseButtonKeyCode1 = $state(0), mouseButtonKeyCode2 = $state(0), mouseButtonPreset = $state('Default');
  let profileName = $state(t('Default headset profile')), selectedPreset = $state('FLAT'), selectedAxis = $state('STANDARD'), eqValues = $state(eqBands.map(() => 0));
  let profiles: Profile[] = $state([{ id: 1, name: t('Default headset profile'), preset: 'FLAT', axis: 'STANDARD', eq: eqBands.map(() => 0), controls: {} }]);
  let batteryNotificationsEnabled = $state(localStorage.getItem('linzone.battery-notifications') !== 'false');
  let batteryPollIntervalSeconds = $state(loadBatteryPollIntervalSeconds());
  let sendingTestNotification = $state(false);
  let batteryObservations: Record<string, number> = loadBatteryObservations();
  let batteryPollInProgress = false;
  let batteryPollTimer: number | undefined;
  let liveTimers: Record<string, number> = {};
  let stateRequestId = 0;

  function hex(value: number): string { return `0x${value.toString(16).toUpperCase().padStart(4, '0')}`; }
  function batteryText(cell?: BatteryCell | null): string {
    if (!cell) return t('N/A');
    return cell.status === 1 ? `${cell.percent}%⚡` : `${cell.percent}%`;
  }
  function percentText(value?: number | null): string { return value === undefined || value === null ? t('N/A') : `${value}%`; }
  function stateText(state?: SimpleState | null): string { return state?.value === undefined || state?.value === null ? t('N/A') : String(state.value); }
  function activeDevice(): DeviceSummary | null { return devices.find((d) => d.index === selectedIndex) ?? null; }
  function isMouseDevice(device?: DeviceSummary | null): boolean { return device?.kind === 'mouse'; }
  function mouseButtonName(index: number): string {
    const name = mouseButtons.find(([value]) => value === index)?.[1];
    return name ? t(name) : `${t('Button')} ${index}`;
  }
  function mouseTypeDefText(value: number): string { return t(mouseTypeDefs.find(([id]) => id === value)?.[1] as string ?? `0x${value.toString(16).toUpperCase().padStart(2, '0')}`); }
  function mouseKeyTypeText(value: number): string { return t(mouseKeyTypes.find(([id]) => id === value)?.[1] as string ?? `0x${value.toString(16).toUpperCase().padStart(2, '0')}`); }
  function mouseKeyText(button: MouseButtonState): string { return `${mouseKeyTypeText(button.keyType)} ${button.keyCode1}/${button.keyCode2}`; }
  function hasPermissionWarning(state?: DeviceState | null): boolean {
    return Boolean(state?.warnings?.some((warning) => /permission|denied|拒絕|權限|hidraw/i.test(warning)));
  }
  function batterySummary(state?: DeviceState | null): string {
    if (!state) return t('Battery N/A');
    if (state.device.isBuds) return `${t('L')} ${batteryText(state.battery.left)} · ${t('R')} ${batteryText(state.battery.right)} · ${t('Case')} ${batteryText(state.battery.case)}`;
    return `${t('Battery')} ${batteryText(state.battery.headset)}`;
  }

  function loadBatteryObservations(): Record<string, number> {
    try {
      const saved = JSON.parse(localStorage.getItem('linzone.battery-observations.v1') ?? '{}') as Record<string, unknown>;
      return Object.fromEntries(Object.entries(saved).filter(([, value]) => typeof value === 'number' && Number.isInteger(value) && value >= 0 && value <= 100)) as Record<string, number>;
    } catch {
      return {};
    }
  }

  function loadBatteryPollIntervalSeconds(): number {
    const saved = Number(localStorage.getItem('linzone.battery-poll-interval-seconds'));
    return Number.isInteger(saved) && saved >= minBatteryPollIntervalSeconds && saved <= maxBatteryPollIntervalSeconds
      ? saved
      : defaultBatteryPollIntervalSeconds;
  }

  function batteryThreshold(percent: number): number | null {
    if (percent <= 10) return 10;
    if (percent <= 25) return 25;
    if (percent <= 50) return 50;
    return null;
  }

  async function checkBatteryNotifications() {
    if (batteryPollInProgress || !batteryNotificationsEnabled) return;
    batteryPollInProgress = true;
    try {
      const connectedDevices = await Service.ListDevices();
      for (const device of connectedDevices) {
        if (!device.isBuds && device.kind !== 'headset') continue;
        try {
          const snap = await Service.GetBatterySnapshot(device.index);
          if (!snap?.Connected) continue;

          const cells = device.isBuds
            ? [['left', 'Left earbud', snap.Battery.left], ['right', 'Right earbud', snap.Battery.right]] as const
            : [['headset', 'Headset', snap.Battery.headset]] as const;
          for (const [side, label, cell] of cells) {
            if (!cell || cell.percent < 0 || cell.percent > 100) continue;
            const observationKey = `${device.serial || device.path}:${side}`;
            const previousPercent = batteryObservations[observationKey];
            const crossedThresholds = previousPercent === undefined
              ? [batteryThreshold(cell.percent)].filter((threshold): threshold is number => threshold !== null)
              : batteryAlertThresholds.filter((threshold) => previousPercent > threshold && cell.percent <= threshold);
            for (const threshold of crossedThresholds) {
              await NotificationService.SendNotification({
                id: `battery-${observationKey}-${threshold}`,
                title: `${t('Low headset battery')}: ${device.model}`,
                subtitle: '',
                body: `${t(label)}: ${cell.percent}% ${t('battery remaining')}`,
                categoryId: '',
                data: {},
              });
            }
            batteryObservations[observationKey] = cell.percent;
          }
        } catch (err) {
          error = `${t('Battery notification check failed for')} ${device.model}: ${String(err)}`;
        }
      }
      localStorage.setItem('linzone.battery-observations.v1', JSON.stringify(batteryObservations));
    } catch (err) {
      error = `${t('Battery notification check failed')}: ${String(err)}`;
    } finally {
      batteryPollInProgress = false;
    }
  }

  function restartBatteryPolling() {
    if (batteryPollTimer === undefined) return;
    window.clearInterval(batteryPollTimer);
    batteryPollTimer = window.setInterval(() => void checkBatteryNotifications(), batteryPollIntervalSeconds * 1000);
  }

  function saveBatteryPollInterval() {
    const value = Number(batteryPollIntervalSeconds);
    batteryPollIntervalSeconds = Number.isFinite(value)
      ? Math.min(maxBatteryPollIntervalSeconds, Math.max(minBatteryPollIntervalSeconds, Math.round(value)))
      : defaultBatteryPollIntervalSeconds;
    localStorage.setItem('linzone.battery-poll-interval-seconds', String(batteryPollIntervalSeconds));
    restartBatteryPolling();
  }

  async function sendTestNotification() {
    sendingTestNotification = true;
    error = '';
    try {
      await NotificationService.SendNotification({
        id: `notification-test-${Date.now()}`,
        title: t('Test notification'),
        subtitle: '',
        body: t('This is a test notification from LINZONE Hub.'),
        categoryId: '',
        data: {},
      });
      setMessage('Test notification sent');
    } catch (err) {
      error = `${t('Test notification failed')}: ${String(err)}`;
    } finally {
      sendingTestNotification = false;
    }
  }

  function clampPercent(value: number): number { return Math.max(0, Math.min(100, Number(value) || 0)); }
  function headphoneVolumeMax(): number { return activeDevice()?.isBuds ? 30 : 100; }
  function headphoneVolumeUnit(): string { return activeDevice()?.isBuds ? ' / 30' : '%'; }
  function clampHeadphoneVolume(value: number): number { return Math.max(0, Math.min(headphoneVolumeMax(), Number(value) || 0)); }

  function deviceIcon(device: DeviceSummary): string {
    const pidKey = `0x${device.productId.toString(16).toUpperCase().padStart(4, '0')}`;
    const modelKey = modelMap.pid_map?.[pidKey] ?? modelMap.pid_map?.[pidKey.toLowerCase()];
    const iconFile = modelKey ? modelMap.products?.[modelKey]?.icon_file : undefined;
    const fallback = device.kind === 'mouse' ? 'raw/resources/menu_mouse.png' : device.kind === 'keyboard' ? 'raw/resources/menu_keybord.png' : device.isBuds ? 'raw/resources/menu_buds.png' : 'raw/resources/menu_headset.png';
    return `/inzone-assets/${iconFile ?? fallback}`;
  }

  function syncControls(next: DeviceState | null) {
    if (!next) return;
    if (next.headphoneVolume) headphoneVolume = clampHeadphoneVolume(next.headphoneVolume.percent);
    if (next.micVolume) micVolume = clampPercent(next.micVolume.percent);
    if (next.sidetone) sidetone = clampPercent(next.sidetone.percent);
    if (next.gameChatMix?.value !== undefined && next.gameChatMix?.value !== null) gameChatMix = next.gameChatMix.value;
    if (next.ambient) { ambientMode = next.ambient.mode; ambientLevel = clampPercent(next.ambient.ambientPercent); voiceFocus = next.ambient.voiceFocus; }
    if (next.surround?.value !== undefined && next.surround?.value !== null) surroundEnabled = next.surround.value !== 0;
    if (next.ncStartupMode?.value !== undefined && next.ncStartupMode?.value !== null) ncStartupMode = next.ncStartupMode.value;
    if (next.btSoundQuality?.value !== undefined && next.btSoundQuality?.value !== null) btQuality = next.btSoundQuality.value;
    if (next.btStartupMode?.value !== undefined && next.btStartupMode?.value !== null) btStartup = next.btStartupMode.value;
    if (next.autoPowerOff?.value !== undefined && next.autoPowerOff?.value !== null) autoPowerOff = next.autoPowerOff.value;
    if (next.connectionMode?.value !== undefined && next.connectionMode?.value !== null) connectionMode = next.connectionMode.value;
    if (next.mouse) {
      if (next.mouse.currentProfile) mouseProfile = next.mouse.currentProfile;
      if (next.mouse.dpi) mouseDpi = next.mouse.dpi;
      if (next.mouse.reportRateHz) mouseReportRate = next.mouse.reportRateHz;
      mouseLod = next.mouse.lodLevel;
      mouseBrightness = next.mouse.ledBrightness;
      mouseRed = next.mouse.ledRed;
      mouseGreen = next.mouse.ledGreen;
      mouseBlue = next.mouse.ledBlue;
      mouseMotionSync = next.mouse.motionSync;
      mouseSensorSnap = next.mouse.sensorSnap;
      syncMouseButtonEditor(next.mouse.buttons?.[0]);
    }
  }

  function syncMouseButtonEditor(button?: MouseButtonState) {
    if (!button) return;
    mouseButtonIndex = button.buttonIndex;
    mouseButtonTypeDef = button.typeDef;
    mouseButtonKeyType = button.keyType;
    mouseButtonKeyCode1 = button.keyCode1;
    mouseButtonKeyCode2 = button.keyCode2;
    mouseButtonPreset = 'Custom';
  }

  function resetLiveControls() {
    for (const key of Object.keys(liveTimers)) window.clearTimeout(liveTimers[key]);
    liveTimers = {};
    deviceState = null;
    headphoneVolume = 0; micVolume = 0; sidetone = 0; gameChatMix = 50;
    ambientMode = 0; ambientLevel = 0; voiceFocus = false;
    surroundEnabled = false; ncStartupMode = 0; btQuality = 0; btStartup = 0; autoPowerOff = 30; connectionMode = 0;
    mouseProfile = 1; mouseDpi = 800; mouseReportRate = 1000; mouseLod = 1; mouseBrightness = 128; mouseRed = 255; mouseGreen = 255; mouseBlue = 255; mouseMotionSync = false; mouseSensorSnap = false;
    mouseButtonIndex = 4; mouseButtonTypeDef = 255; mouseButtonKeyType = 255; mouseButtonKeyCode1 = 0; mouseButtonKeyCode2 = 0; mouseButtonPreset = 'Default';
  }

  async function selectDevice(index: number) {
    if (selectedIndex === index && deviceState) return;
    selectedIndex = index;
    resetLiveControls();
    setMessage('讀取裝置狀態...');
    await refreshState();
  }

  async function refreshDevices() {
    loading = true; error = '';
    try {
      devices = await Service.ListDevices();
      if (!devices.length) { deviceState = null; setMessage('未偵測到支援的 INZONE 裝置。請確認 USB/HID 權限與 udev rule。'); return; }
      if (!devices.some((d) => d.index === selectedIndex)) selectedIndex = devices[0].index;
      await refreshState();
    } catch (err) { error = String(err); } finally { loading = false; }
  }

  async function refreshState(silent = false) {
    if (!devices.length) return;
    const requestId = ++stateRequestId;
    if (!silent) {
      loading = true;
      error = '';
    }
    try {
      const nextState = await Service.GetDeviceState(selectedIndex);
      if (requestId !== stateRequestId) return;
      deviceState = nextState;
      if (!silent) {
        syncControls(nextState);
        setMessage('已讀取 {model}', { model: nextState?.device.model ?? 'device' });
      }
    } catch (err) {
      if (!silent) error = String(err);
    } finally {
      if (!silent) loading = false;
    }
  }

  async function applyControl(label: string, action: () => Promise<void>, refresh = true) {
    loading = true; error = '';
    try { await action(); setMessage('{label} 已送出', { label }, ['label']); if (refresh) await refreshState(); } catch (err) { error = String(err); } finally { loading = false; }
  }

  async function repairUdevPermissions() {
    loading = true; error = ''; setMessage('等待系統授權以修復 udev 權限...');
    try {
      await Service.RepairUdevPermissions();
      setMessage('udev 權限已修復，請重新插拔裝置或重新掃描。');
      await refreshDevices();
    } catch (err) {
      error = String(err);
    } finally {
      loading = false;
    }
  }

  function liveApply(key: string, label: string, action: () => Promise<void>) {
    window.clearTimeout(liveTimers[key]);
    liveTimers[key] = window.setTimeout(() => {
      void applyControl(label, action, false);
    }, 180);
  }

  function inputNumber(event: Event): number {
    return Number((event.currentTarget as HTMLInputElement).value);
  }

  function applyAmbientLive() {
    liveApply('ambient', 'Ambient/NC', () => Service.SetAmbient(selectedIndex, Number(ambientMode), Number(ambientLevel), voiceFocus));
  }

  function applySpatial() {
    void applyControl('Surround', () => Service.SetSurround(selectedIndex, surroundEnabled));
  }

  function applyMouseLEDLive() {
    liveApply('mouseLED', 'Mouse LED', () => Service.SetMouseLED(selectedIndex, Number(mouseBrightness), Number(mouseRed), Number(mouseGreen), Number(mouseBlue)));
  }

  function applyMousePreset(label: string) {
    mouseButtonPreset = label;
    const preset = mousePresets.find((item) => item.label === label);
    if (!preset) return;
    mouseButtonTypeDef = preset.typeDef;
    mouseButtonKeyType = preset.keyType;
    mouseButtonKeyCode1 = preset.keyCode1;
    mouseButtonKeyCode2 = preset.keyCode2;
  }

  function applyMouseButton() {
    void applyControl('Mouse button', () => Service.SetMouseButton(selectedIndex, Number(mouseButtonIndex), Number(mouseButtonTypeDef), Number(mouseButtonKeyType), Number(mouseButtonKeyCode1), Number(mouseButtonKeyCode2)));
  }

  function saveProfile() {
    const controls = { headphoneVolume, micVolume, sidetone, gameChatMix, ambientMode, ambientLevel, voiceFocus, surroundEnabled, ncStartupMode, btQuality, btStartup, autoPowerOff, connectionMode, mouseProfile, mouseDpi, mouseReportRate, mouseLod, mouseBrightness, mouseRed, mouseGreen, mouseBlue, mouseMotionSync, mouseSensorSnap };
    const next = { id: Date.now(), name: profileName, preset: selectedPreset, axis: selectedAxis, eq: [...eqValues], controls };
    profiles = [next, ...profiles.filter((p) => p.name !== profileName)];
    localStorage.setItem('linzone.profiles', JSON.stringify(profiles));
    setMessage('已儲存 profile：{name}', { name: profileName });
  }

  function loadProfile(profile: Profile) {
    profileName = profile.name; selectedPreset = profile.preset; selectedAxis = profile.axis; eqValues = [...profile.eq];
    headphoneVolume = Number(profile.controls.headphoneVolume ?? headphoneVolume);
    micVolume = Number(profile.controls.micVolume ?? micVolume);
    sidetone = Number(profile.controls.sidetone ?? sidetone);
    gameChatMix = Number(profile.controls.gameChatMix ?? gameChatMix);
    ambientMode = Number(profile.controls.ambientMode ?? ambientMode);
    ambientLevel = Number(profile.controls.ambientLevel ?? ambientLevel);
    voiceFocus = Boolean(profile.controls.voiceFocus ?? voiceFocus);
    surroundEnabled = Boolean(profile.controls.surroundEnabled ?? surroundEnabled);
    mouseProfile = Number(profile.controls.mouseProfile ?? mouseProfile);
    mouseDpi = Number(profile.controls.mouseDpi ?? mouseDpi);
    mouseReportRate = Number(profile.controls.mouseReportRate ?? mouseReportRate);
    mouseLod = Number(profile.controls.mouseLod ?? mouseLod);
    mouseBrightness = Number(profile.controls.mouseBrightness ?? mouseBrightness);
    mouseRed = Number(profile.controls.mouseRed ?? mouseRed);
    mouseGreen = Number(profile.controls.mouseGreen ?? mouseGreen);
    mouseBlue = Number(profile.controls.mouseBlue ?? mouseBlue);
    mouseMotionSync = Boolean(profile.controls.mouseMotionSync ?? mouseMotionSync);
    mouseSensorSnap = Boolean(profile.controls.mouseSensorSnap ?? mouseSensorSnap);
    setMessage('已載入 profile：{name}', { name: profile.name });
  }

  function exportProfiles() { setMessage('{json}', { json: JSON.stringify(profiles) }); }

  onMount(() => {
    fetch('/inzone-assets/model_icon_map.json').then((r) => r.json()).then((value) => (modelMap = value)).catch(() => undefined);
    const savedLanguage = localStorage.getItem('linzone.language');
    if (savedLanguage === 'zh-TW' || savedLanguage === 'en' || savedLanguage === 'pl') language = savedLanguage;
    document.documentElement.lang = language;
    const saved = localStorage.getItem('linzone.profiles');
    if (saved) {
      profiles = JSON.parse(saved);
    } else {
      profileName = t('Default headset profile');
      profiles = [{ id: 1, name: profileName, preset: 'FLAT', axis: 'STANDARD', eq: eqBands.map(() => 0), controls: {} }];
    }
    void refreshDevices();

    const timer = window.setInterval(() => {
      if (devices.length > 0 && !loading && !document.hidden) {
        void refreshState(true);
      }
    }, 25000);
    batteryPollTimer = window.setInterval(() => void checkBatteryNotifications(), batteryPollIntervalSeconds * 1000);
    void checkBatteryNotifications();
    return () => {
      window.clearInterval(timer);
      if (batteryPollTimer !== undefined) {
        window.clearInterval(batteryPollTimer);
        batteryPollTimer = undefined;
      }
    };
  });
</script>

<main class="shell">
  <section class="topbar">
    <div class="brand"><img src="/inzone-assets/resources/app_notify_icon.png" alt="" /><div><h1>LINZONE Hub</h1><p>{t('Unofficial Linux controller for INZONE headset features')}</p></div></div>
    <div class="actions">
      <label class="language-select"><span>{t('語言')}</span><select bind:value={language} onchange={changeLanguage} aria-label={t('語言')}><option value="zh-TW">繁體中文</option><option value="en">English</option><option value="pl">Polski</option></select></label>
      <button class="primary" onclick={refreshDevices} disabled={loading}>{t('重新掃描')}</button><button onclick={() => refreshState()} disabled={loading || devices.length === 0}>{t('刷新狀態')}</button>
    </div>
  </section>

  {#if error}<div class="banner error">{error}</div>{:else}<div class="banner">{messageText()}</div>{/if}
  {#if hasPermissionWarning(deviceState)}
    <div class="banner warning">
      <span>{t('偵測到 hidraw 權限不足，部分控制功能無法開啟裝置。')}</span>
      <button onclick={repairUdevPermissions} disabled={loading}>{t('修復 udev 權限')}</button>
    </div>
  {/if}

  <div class="layout">
    <aside class="sidebar">
      <div class="panel-title"><h2>{t('裝置')}</h2><span>{devices.length}</span></div>
      {#each devices as device}
        <button class:active={selectedIndex === device.index} class="device-card" onclick={() => selectDevice(device.index)}>
          <img src={deviceIcon(device)} alt="" /><span><strong>{device.model}</strong><small>{device.product || 'INZONE device'}</small></span>
        </button>
      {:else}<p class="muted">{t('沒有耳機/耳塞。')}</p>{/each}
      <div class="mini-status"><b>{activeDevice()?.model ?? t('No device')}</b><span>{batterySummary(deviceState)}</span></div>
    </aside>

    <section class="workspace">
      <nav class="tabs">{#each tabs as tab}<button class:active={activeTab === tab} onclick={() => (activeTab = tab)}>{t(tab)}</button>{/each}</nav>

      {#if activeTab === 'Live'}
        <article class="panel hero-device">
          <img src={activeDevice() ? deviceIcon(activeDevice()!) : '/inzone-assets/raw/resources/menu_headset.png'} alt="" />
          <div><h2>{activeDevice()?.model ?? 'INZONE device'}</h2><p>{deviceState?.device.product || t('已連線')}</p></div>
          <div class="state-pills">
            <span>{batterySummary(deviceState)}</span>
            {#if isMouseDevice(activeDevice())}
              <span>{t('Profile')} {deviceState?.mouse?.currentProfile || t('N/A')}</span><span>{t('DPI')} {deviceState?.mouse?.dpi || t('N/A')}</span><span>{deviceState?.mouse?.reportRateHz || t('N/A')} Hz</span>
            {:else}
              <span>{t('BT')} {stateText(deviceState?.btStatus)}</span><span>{t('Mix')} {stateText(deviceState?.gameChatMix)}</span><span>{t('Sidetone')} {percentText(deviceState?.sidetone?.percent)}</span>
            {/if}
          </div>
        </article>

        {#if isMouseDevice(activeDevice())}
          <article class="panel controls">
            <div class="panel-title"><h2>{t('Mouse-A 控制')}</h2><span>{t('Protocol A')}</span></div>
            <div class="control-grid live-only">
              <label>{t('Profile')} <b>{mouseProfile}</b><input type="range" min="1" max="4" step="1" bind:value={mouseProfile} oninput={(event) => { const value = inputNumber(event); mouseProfile = value; liveApply('mouseProfile', 'Mouse profile', () => Service.SetMouseProfile(selectedIndex, value)); }} /></label>
              <label>{t('DPI')} <b>{mouseDpi}</b><input type="range" min="50" max="30000" step="50" bind:value={mouseDpi} oninput={(event) => { const value = inputNumber(event); mouseDpi = value; liveApply('mouseDPI', 'Mouse DPI', () => Service.SetMouseDPI(selectedIndex, value)); }} /></label>
              <label>{t('Polling rate')} <select bind:value={mouseReportRate} onchange={() => applyControl('Mouse report rate', () => Service.SetMouseReportRate(selectedIndex, Number(mouseReportRate)))}>{#each reportRates as hz}<option value={hz}>{hz} Hz</option>{/each}</select></label>
              <label>{t('LOD')} <select bind:value={mouseLod} onchange={() => applyControl('Mouse LOD', () => Service.SetMouseLOD(selectedIndex, Number(mouseLod)))}><option value={0}>0.7 mm</option><option value={1}>1.0 mm</option><option value={2}>2.0 mm</option></select></label>
              <label>{t('LED brightness')} <b>{mouseBrightness}</b><input type="range" min="0" max="255" bind:value={mouseBrightness} oninput={(event) => { mouseBrightness = inputNumber(event); applyMouseLEDLive(); }} /></label>
              <label>{t('Red')} <b>{mouseRed}</b><input type="range" min="0" max="255" bind:value={mouseRed} oninput={(event) => { mouseRed = inputNumber(event); applyMouseLEDLive(); }} /></label>
              <label>{t('Green')} <b>{mouseGreen}</b><input type="range" min="0" max="255" bind:value={mouseGreen} oninput={(event) => { mouseGreen = inputNumber(event); applyMouseLEDLive(); }} /></label>
              <label>{t('Blue')} <b>{mouseBlue}</b><input type="range" min="0" max="255" bind:value={mouseBlue} oninput={(event) => { mouseBlue = inputNumber(event); applyMouseLEDLive(); }} /></label>
              <label class="check"><input type="checkbox" bind:checked={mouseMotionSync} onchange={() => applyControl('Mouse motion sync', () => Service.SetMouseMotionSync(selectedIndex, mouseMotionSync))} /> {t('Motion Sync')}</label>
              <label class="check"><input type="checkbox" bind:checked={mouseSensorSnap} onchange={() => applyControl('Mouse angle snapping', () => Service.SetMouseSensorSnap(selectedIndex, mouseSensorSnap))} /> {t('Angle snapping')}</label>
            </div>
            <div class="button-row"><button class="primary" onclick={() => applyControl('Save Mouse-A profile', () => Service.SaveMouseToProfile(selectedIndex))}>{t('寫入裝置 Profile')}</button><button onclick={() => applyControl('Reset Mouse-A defaults', () => Service.ResetMouseToDefault(selectedIndex))}>{t('恢復預設')}</button></div>
          </article>
        {:else}
          <article class="panel controls">
            <div class="panel-title"><h2>{t('音訊控制')}</h2><span>{t('即時套用')}</span></div>
            <div class="control-grid live-only">
              <label>{t('耳機音量')} <b>{headphoneVolume}{headphoneVolumeUnit()}</b><input type="range" min="0" max={headphoneVolumeMax()} bind:value={headphoneVolume} oninput={(event) => { const value = inputNumber(event); headphoneVolume = value; liveApply('headphoneVolume', '耳機音量', () => Service.SetHeadphoneVolume(selectedIndex, value)); }} /></label>
              <label>{t('麥克風音量')} <b>{micVolume}%</b><input type="range" min="0" max="100" bind:value={micVolume} oninput={(event) => { const value = inputNumber(event); micVolume = value; liveApply('micVolume', '麥克風音量', () => Service.SetMicVolume(selectedIndex, value)); }} /></label>
              <label>{t('Sidetone')} <b>{sidetone}%</b><input type="range" min="0" max="100" bind:value={sidetone} oninput={(event) => { const value = inputNumber(event); sidetone = value; liveApply('sidetone', 'Sidetone', () => Service.SetSidetone(selectedIndex, value)); }} /></label>
              <label>{t('Game / Chat mix')} <b>{gameChatMix}%</b><input type="range" min="0" max="100" bind:value={gameChatMix} oninput={(event) => { const value = inputNumber(event); gameChatMix = value; liveApply('gameChatMix', 'Game / Chat mix', () => Service.SetGameChatMix(selectedIndex, value)); }} /></label>
            </div>
          </article>

          <article class="panel">
            <div class="panel-title"><h2>{t('Noise Canceling / Ambient')}</h2><span>{t('環境音控制')}</span></div>
            <div class="row four">
              <label>{t('模式')}<select bind:value={ambientMode} onchange={applyAmbientLive}><option value={0}>{t('Off')}</option><option value={1}>{t('Noise canceling')}</option><option value={2}>{t('Ambient')}</option><option value={3}>{t('Custom')}</option></select></label>
              <label>{t('Ambient level')} <b>{ambientLevel}%</b><input type="range" min="0" max="100" bind:value={ambientLevel} oninput={(event) => { ambientLevel = inputNumber(event); applyAmbientLive(); }} /></label>
              <label class="check"><input type="checkbox" bind:checked={voiceFocus} onchange={applyAmbientLive} /> {t('Voice focus')}</label>
            </div>
          </article>
        {/if}
      {/if}

      {#if activeTab === 'Profiles'}
        {#if isMouseDevice(activeDevice())}
          <article class="panel">
            <div class="panel-title"><h2>{t('Mouse-A profile')}</h2><span>{t('裝置內設定')}</span></div>
            <div class="row three"><label>{t('Current profile')}<select bind:value={mouseProfile} onchange={() => applyControl('Mouse profile', () => Service.SetMouseProfile(selectedIndex, Number(mouseProfile)))}><option value={1}>{t('Profile')} 1</option><option value={2}>{t('Profile')} 2</option><option value={3}>{t('Profile')} 3</option><option value={4}>{t('Profile')} 4</option></select></label><button class="primary" onclick={() => applyControl('Save Mouse-A profile', () => Service.SaveMouseToProfile(selectedIndex))}>{t('寫入目前設定')}</button><button onclick={() => applyControl('Reset Mouse-A defaults', () => Service.ResetMouseToDefault(selectedIndex))}>{t('恢復預設')}</button></div>
            <p class="muted">{t('Save to profile 會把目前 DPI、Polling rate、LOD、LED、Motion Sync、Angle snapping 與按鍵配置寫進目前的滑鼠 profile。Profile 名稱封包文件不完整，未在 GUI 中猜測實作。')}</p>
          </article>
        {:else}
          <article class="panel">
            <div class="panel-title"><h2>{t('Profiles / 10-band EQ')}</h2><span>{t('設定檔')}</span></div>
            <div class="row four"><input bind:value={profileName} aria-label={t('profile name')} /><select bind:value={selectedPreset}>{#each eqPresets as preset}<option>{t(preset)}</option>{/each}</select><select bind:value={selectedAxis}>{#each eqAxes as axis}<option>{t(axis)}</option>{/each}</select><button class="primary" onclick={saveProfile}>{t('儲存')}</button></div>
            <div class="eq-grid">{#each eqBands as band, index}<label><span>{band}Hz</span><input type="range" min="-10" max="10" bind:value={eqValues[index]} /><b>{eqValues[index]} dB</b></label>{/each}</div>
            <div class="profile-list">{#each profiles as profile}<button onclick={() => loadProfile(profile)}><strong>{profile.name}</strong><span>{t(profile.preset)} · {t(profile.axis)}</span></button>{/each}<button onclick={exportProfiles}>{t('匯出 JSON')}</button></div>
          </article>
        {/if}
      {/if}

      {#if activeTab === 'Bluetooth'}
        {#if isMouseDevice(activeDevice())}
          <article class="panel"><div class="panel-title"><h2>{t('Bluetooth controls')}</h2><span>{t('不適用')}</span></div><p class="muted">{t('Mouse-A 目前沒有 Bluetooth/音訊連線控制，請使用 Live、Profiles、Buttons 分頁。')}</p></article>
        {:else}
          <article class="panel">
            <div class="panel-title"><h2>{t('Bluetooth controls')}</h2><span>{t('連線設定')}</span></div>
            <div class="row four">
              <label>{t('音質優先')}<select bind:value={btQuality}><option value={0}>{t('Standard')}</option><option value={1}>{t('Sound quality')}</option><option value={2}>{t('Stable connection')}</option></select></label>
              <label>{t('BT startup')}<select bind:value={btStartup}><option value={0}>{t('Off')}</option><option value={1}>{t('Last state')}</option><option value={2}>{t('On')}</option></select></label>
              <label>{t('Auto power off')}<select bind:value={autoPowerOff}>{#each autoPower as minutes}<option value={minutes}>{minutes === 0 ? t('Never') : `${minutes} ${t('min')}`}</option>{/each}</select></label>
              <label>{t('Connection mode')}<select bind:value={connectionMode}><option value={0}>{t('PC / USB')}</option><option value={1}>Bluetooth</option><option value={2}>{t('Auto')}</option><option value={3}>{t('Dual')}</option></select></label>
            </div>
            <div class="button-row"><button onclick={() => applyControl('BT sound quality', () => Service.SetBTSoundQuality(selectedIndex, btQuality))}>{t('套用音質')}</button><button onclick={() => applyControl('BT startup', () => Service.SetBTStartupMode(selectedIndex, btStartup))}>{t('套用啟動')}</button><button onclick={() => applyControl('Auto power off', () => Service.SetAutoPowerOff(selectedIndex, autoPowerOff))}>{t('套用自動關機')}</button><button onclick={() => applyControl('Connection mode', () => Service.SetConnectionDestinationMode(selectedIndex, connectionMode))}>{t('套用連線')}</button></div>
          </article>
        {/if}
      {/if}

      {#if activeTab === 'Buttons'}
        {#if isMouseDevice(activeDevice())}
          <article class="panel">
            <div class="panel-title"><h2>{t('Mouse-A buttons')}</h2><span>{t('5-button remap')}</span></div>
            <div class="profile-list">
              {#each deviceState?.mouse?.buttons ?? [] as button}
                <button onclick={() => syncMouseButtonEditor(button)}><strong>{mouseButtonName(button.buttonIndex)}</strong><span>{mouseTypeDefText(button.typeDef)} · {mouseKeyText(button)}</span></button>
              {:else}
                <p class="muted">{t('尚未讀到按鍵配置，請刷新狀態。')}</p>
              {/each}
            </div>
            <div class="row four">
              <label>{t('Button')}<select bind:value={mouseButtonIndex}>{#each mouseButtons as button}<option value={button[0]}>{t(button[1])}</option>{/each}</select></label>
              <label>{t('Preset')}<select bind:value={mouseButtonPreset} onchange={() => applyMousePreset(mouseButtonPreset)}>{#each mousePresets as preset}<option value={preset.label}>{t(preset.label)}</option>{/each}<option value="Custom">{t('Custom')}</option></select></label>
              <label>{t('Type')}<select bind:value={mouseButtonTypeDef}>{#each mouseTypeDefs as item}<option value={item[0]}>{t(item[1])}</option>{/each}</select></label>
              <label>{t('Key type')}<select bind:value={mouseButtonKeyType}>{#each mouseKeyTypes as item}<option value={item[0]}>{t(item[1])}</option>{/each}</select></label>
            </div>
            <div class="row three"><label>{t('Key code 1')}<input type="number" min="0" max="255" bind:value={mouseButtonKeyCode1} /></label><label>{t('Key code 2 / modifier')}<input type="number" min="0" max="255" bind:value={mouseButtonKeyCode2} /></label><button class="primary" onclick={applyMouseButton}>{t('套用按鍵')}</button></div>
            <p class="muted">{t('Keyboard remap 可用 Key type=Keyboard、Key code 1=HID keycode、Key code 2=modifier bitmask。Modifier: LCtrl=1, LShift=2, LAlt=4, LWin=8, RCtrl=16, RShift=32, RAlt=64, RWin=128。')}</p>
          </article>
        {:else}
          <article class="panel">
            <div class="panel-title"><h2>{t('Touch / button assignment')}</h2><span>{t('按鍵功能')}</span></div>
            <div class="row three"><label>{t('按鍵')}<input type="number" min="0" max="15" bind:value={assignSlot} /></label><label>{t('功能')}<select bind:value={assignAction}>{#each touchActions as action}<option value={action[1]}>{t(action[0])}</option>{/each}</select></label><button class="primary" onclick={() => applyControl('Assignable action', () => Service.SetAssignableAction(selectedIndex, assignSlot, assignAction))}>{t('指派')}</button></div>
          </article>
        {/if}
      {/if}

      {#if activeTab === 'Spatial'}
        {#if isMouseDevice(activeDevice())}
          <article class="panel"><div class="panel-title"><h2>{t('HRTF / 360 Spatial')}</h2><span>{t('不適用')}</span></div><p class="muted">{t('Mouse-A 不支援耳機空間音訊控制。')}</p></article>
        {:else}
          <article class="panel spatial">
            <img src="/inzone-assets/raw/resources/surround_010_on.png" alt="" />
            <div><h2>{t('HRTF / 360 Spatial')}</h2><p>{t('360 Spatial / Surround')}</p><label class="check"><input type="checkbox" bind:checked={surroundEnabled} /> {t('Surround enabled')}</label><button class="primary" onclick={applySpatial}>{t('套用 Surround')}</button></div>
          </article>
        {/if}
      {/if}

      {#if activeTab === 'Settings'}
        <article class="panel">
          <div class="panel-title"><h2>{t('Notifications')}</h2><span>{t('Desktop')}</span></div>
          <label class="check"><input type="checkbox" bind:checked={batteryNotificationsEnabled} onchange={() => localStorage.setItem('linzone.battery-notifications', String(batteryNotificationsEnabled))} /> {t('Low-battery notifications')}</label>
          <p class="muted">{t('Notify when a headset or either earbud reaches 50%, 25%, or 10% battery. Uses Freedesktop Notifications (KDE Plasma and other compatible Linux desktops); the charging case is excluded.')}</p>
          <label>{t('Battery polling interval (seconds)')}<input type="number" min={minBatteryPollIntervalSeconds} max={maxBatteryPollIntervalSeconds} step="1" bind:value={batteryPollIntervalSeconds} onchange={saveBatteryPollInterval} /></label>
          <p class="muted">{t('Battery polling interval help')}</p>
          <button class="primary" onclick={sendTestNotification} disabled={sendingTestNotification}>{t(sendingTestNotification ? 'Sending test notification' : 'Send test notification')}</button>
        </article>
      {/if}
    </section>
  </div>
</main>
