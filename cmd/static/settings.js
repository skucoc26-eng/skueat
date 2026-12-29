import { setMarkersVisible, setNavigationApp } from './map.js';

function readPreference(key) {
    try {
        return localStorage.getItem(key);
    } catch {
        return null;
    }
}

function savePreference(key, value) {
    try {
        localStorage.setItem(key, value);
        return true;
    } catch {
        return false;
    }
}

// 🌓 다크 모드 초기화 및 제어 기능
export function initTheme() {
    const themeBtn = document.getElementById('btn-theme');
    if (!themeBtn) return;

    const savedTheme = readPreference('theme');
    const systemPrefersDark = window.matchMedia('(prefers-color-scheme: dark)').matches;

    function applyTheme(isDark) {
        document.body.classList.toggle('dark-mode', isDark);
        themeBtn.textContent = isDark ? '☀️' : '🌙';
    }

    applyTheme(savedTheme === 'dark' || (!savedTheme && systemPrefersDark));
    themeBtn.addEventListener('click', () => {
        const isDark = !document.body.classList.contains('dark-mode');
        applyTheme(isDark);
        savePreference('theme', isDark ? 'dark' : 'light');
    });
}

// ⚙️ 서비스 설정(길찾기 앱 선택, 마커 토글) 초기화 기능
export function initSettings() {
    const modal = document.getElementById('settings-modal');
    const btnSettings = document.getElementById('btn-settings');
    const btnClose = document.getElementById('btn-close-settings');
    const btnSave = document.getElementById('btn-save-settings');
    const chkMarkers = document.getElementById('chk-markers');

    if (!modal || !btnSettings || !btnClose || !btnSave || !chkMarkers) return;

    // 1. 저장된 값 불러와 UI 매핑
    const savedNaviPref = readPreference('navi-pref');
    const radios = [...document.querySelectorAll('input[name="navi-pref"]')];
    const selected = radios.find(radio => radio.value === savedNaviPref) ?? radios.find(radio => radio.checked);
    if (selected) {
        selected.checked = true;
        setNavigationApp(selected.value);
    }

    const savedShowMarkers = readPreference('show-markers') !== 'false';
    setMarkersVisible(savedShowMarkers);
    chkMarkers.checked = savedShowMarkers;

    // 2. 이벤트 리스너 설정
    btnSettings.addEventListener('click', () => {
        modal.classList.add('open');
    });

    btnClose.addEventListener('click', () => {
        modal.classList.remove('open');
    });

    modal.addEventListener('click', (e) => {
        if (e.target === modal) modal.classList.remove('open');
    });

    btnSave.addEventListener('click', () => {
        const app = radios.find(radio => radio.checked)?.value ?? 'kakaomap';
        setNavigationApp(app);
        setMarkersVisible(chkMarkers.checked);
        const savedApp = savePreference('navi-pref', app);
        const savedMarkers = savePreference('show-markers', String(chkMarkers.checked));
        modal.classList.remove('open');
        alert(savedApp && savedMarkers
            ? '설정이 성공적으로 저장되었습니다! ⚙️'
            : '브라우저에 저장할 수 없어 현재 페이지에만 설정을 적용했습니다.');
    });
}
