let map;
let navigationApp = 'kakaomap';
let mapMarkers = [];
let userCoords = null;
let userLocOverlay = null;
let userCircle = null;
let activeTooltipOverlay = null; // 현재 지도 위에 표시 중인 식당 이름 말풍선 오버레이
let showMarkers = true; // 지도 위의 음식점 마커들의 전체 표시 여부

const SUNGKYUL_LAT = 37.382;
const SUNGKYUL_LNG = 126.931;
const MAX_BOUNDS_DISTANCE = 1800; // 성결대 중심 기준 반경 1.8km 이내로 이동 제한

export function initMap() {
    const container = document.getElementById('map');
    if (!container || !window.kakao?.maps) {
        console.warn("카카오 지도 SDK가 로드되지 않아 지도 초기화를 건너뜁니다.");
        if (container) container.textContent = '지도를 불러올 수 없습니다. 음식점 목록과 검색은 계속 사용할 수 있습니다.';
        return;
    }

    const sungkyulCenter = new kakao.maps.LatLng(SUNGKYUL_LAT, SUNGKYUL_LNG);
    const options = { center: sungkyulCenter, level: 3 };
    map = new kakao.maps.Map(container, options);

    // 💡 지도 축소/확대 레벨 제한 (캠퍼스 생활권 내로 고정)
    map.setMinLevel(1);
    map.setMaxLevel(5);

    // 💡 지도 이동 범위 제한 (캠퍼스 반경을 지나치게 벗어나면 중심으로 자동 복귀)
    kakao.maps.event.addListener(map, 'dragend', function() {
        const center = map.getCenter();
        const dist = getDistance(SUNGKYUL_LAT, SUNGKYUL_LNG, center.getLat(), center.getLng());
        if (dist > MAX_BOUNDS_DISTANCE) {
            map.panTo(sungkyulCenter);
        }
    });
}

function clearActiveTooltip() {
    activeTooltipOverlay?.setMap(null);
    activeTooltipOverlay = null;
}

export function setMarkersVisible(visible) {
    showMarkers = visible;
    mapMarkers.forEach(marker => marker.setMap(showMarkers ? map : null));
    if (!showMarkers) clearActiveTooltip();
}

// 두 좌표 사이의 도보/직선 거리 계산 (Haversine 공식)
function getDistance(lat1, lon1, lat2, lon2) {
    const R = 6371000; // 지구 반지름 (m)
    const dLat = (lat2 - lat1) * Math.PI / 180;
    const dLon = (lon2 - lon1) * Math.PI / 180;
    const a =
        Math.sin(dLat/2) * Math.sin(dLat/2) +
        Math.cos(lat1 * Math.PI / 180) * Math.cos(lat2 * Math.PI / 180) *
        Math.sin(dLon/2) * Math.sin(dLon/2);
    const c = 2 * Math.atan2(Math.sqrt(a), Math.sqrt(1-a));
    return R * c; // 미터 단위 거리
}

// GPS 위치 요청 함수
export function requestUserLocation(onLocated) {
    if (userCoords && map && window.kakao?.maps) {
        map.panTo(new kakao.maps.LatLng(userCoords.lat, userCoords.lng));
        return;
    }
    if (!navigator.geolocation) {
        alert("이 브라우저에서는 위치 서비스를 지원하지 않습니다.");
        return;
    }

    const gpsBtn = document.getElementById('btn-gps');
    if (gpsBtn) gpsBtn.textContent = "🌀";

    navigator.geolocation.getCurrentPosition(
        (position) => {
            const lat = position.coords.latitude;
            const lng = position.coords.longitude;
            userCoords = { lat, lng };

            if (gpsBtn) {
                gpsBtn.classList.add('active');
                gpsBtn.textContent = "📍";
            }

            if (!map || !window.kakao?.maps) {
                onLocated();
                return;
            }

            const locPosition = new kakao.maps.LatLng(lat, lng);

            // 내 위치 마커 그리기
            if (userLocOverlay) userLocOverlay.setMap(null);

            const pulseEl = document.createElement('div');
            pulseEl.style.width = '16px';
            pulseEl.style.height = '16px';
            pulseEl.style.borderRadius = '50%';
            pulseEl.style.backgroundColor = '#007aff';
            pulseEl.style.border = '3px solid #fff';
            pulseEl.style.boxShadow = '0 0 10px rgba(0,122,255,0.6)';

            userLocOverlay = new kakao.maps.CustomOverlay({
                position: locPosition,
                content: pulseEl,
                xAnchor: 0.5,
                yAnchor: 0.5
            });
            userLocOverlay.setMap(map);

            // 정확도 원 그리기
            if (userCircle) userCircle.setMap(null);
            userCircle = new kakao.maps.Circle({
                center: locPosition,
                radius: 80,
                strokeWeight: 0,
                fillColor: '#007aff',
                fillOpacity: 0.12
            });
            userCircle.setMap(map);

            map.panTo(locPosition);

            // 거리 순 정렬을 위해 리스트 새로고침
            onLocated();
        },
        (error) => {
            console.error("위치 획득 실패", error);
            alert("위치 정보를 가져올 수 없습니다. GPS 권한을 확인해 주세요.");
            if (gpsBtn) {
                gpsBtn.classList.remove('active');
                gpsBtn.textContent = "📍";
            }
        },
        { enableHighAccuracy: true, timeout: 5000, maximumAge: 0 }
    );
}

export function sortByDistance(items) {
    if (!userCoords) return;
    for (const item of items) {
        item.distance = getDistance(userCoords.lat, userCoords.lng, item.y, item.x);
    }
    items.sort((a, b) => a.distance - b.distance);
}

export function clearMarkers() {
    mapMarkers.forEach(marker => marker.setMap(null));
    mapMarkers = [];
    clearActiveTooltip();
}

export function addMarker(item, onSelect) {
    // 지도 SDK가 없어도 목록·검색은 계속 사용할 수 있습니다.
    if (!map || !window.kakao?.maps) return;

    // 지도 위의 커스텀 핀 오버레이 마커 만들기
    const pos = new kakao.maps.LatLng(item.y, item.x);
    const markerEl = document.createElement('div');

    let pinClass = 'custom-overlay-pin';
    let emoji = '🍽️';

    const f = item.food;
    if (f === '패스트푸드') {
        pinClass += ' fast-food'; emoji = '🍔';
    } else if (f === '해산물') {
        pinClass += ' seafood'; emoji = '🦀';
    } else if (f.includes('한식') || f.includes('백반') || f.includes('찌개') || f.includes('국밥')) {
        pinClass += ' korean'; emoji = '🍚';
    } else if (f.includes('중식') || f.includes('중화요리') || f.includes('짜장') || f.includes('짬뽕') || f.includes('마라')) {
        pinClass += ' chinese'; emoji = '🇨🇳';
    } else if (f.includes('일식') || f.includes('초밥') || f.includes('돈까스') || f.includes('카츠') || f.includes('라멘') || f.includes('스시')) {
        pinClass += ' japanese'; emoji = '🍣';
    } else if (f.includes('양식') || f.includes('파스타') || f.includes('피자') || f.includes('버거') || f.includes('스테이크')) {
        pinClass += ' western'; emoji = '🍝';
    } else if (f.includes('치킨') || f.includes('통닭')) {
        pinClass += ' chicken'; emoji = '🍗';
    } else if (f.includes('분식') || f.includes('떡볶이') || f.includes('김밥') || f.includes('순대')) {
        pinClass += ' snack'; emoji = '🍢';
    } else if (f.includes('고기') || f.includes('삼겹살') || f.includes('갈비') || f.includes('곱창') || f.includes('구이') || f.includes('육류')) {
        pinClass += ' meat'; emoji = '🥩';
    } else if (f === '면요리' || f.includes('국수') || f.includes('칼국수') || f.includes('냉면') || f.includes('우동') || f.includes('밀면')) {
        pinClass += ' noodle'; emoji = '🍜';
    } else if (f.includes('카페') || f.includes('커피') || f.includes('디저트') || f.includes('베이커리') || f.includes('빵')) {
        pinClass += ' cafe'; emoji = '☕';
    } else if (f.includes('술집') || f.includes('호프') || f.includes('주점') || f.includes('포차') || f.includes('맥주') || f.includes('와인') || f.includes('이자카야')) {
        pinClass += ' pub'; emoji = '🍺';
    } else if (f.includes('아시안') || f.includes('베트남') || f.includes('쌀국수') || f.includes('태국') || f.includes('인도')) {
        pinClass += ' asian'; emoji = '🥟';
    } else {
        pinClass += ' general'; emoji = '🍽️';
    }

    markerEl.className = pinClass;
    markerEl.textContent = emoji;

    const overlayMarker = new kakao.maps.CustomOverlay({
        position: pos,
        content: markerEl,
        yAnchor: 0.5, // 원형이므로 중앙 정렬
        xAnchor: 0.5
    });

    // 설정 상태에 맞추어 맵 마커 표시
    if (showMarkers) {
        overlayMarker.setMap(map);
    }
    mapMarkers.push(overlayMarker);

    // 데이터와 핀 매핑
    item.overlay = overlayMarker;

    // 지도 핀 클릭 이벤트
    markerEl.addEventListener('click', (e) => {
        e.stopPropagation();
        onSelect();
    });
}

export function focusMarker(item) {
    if (map && window.kakao?.maps) {
        mapMarkers.forEach(marker => {
            const el = marker.getContent();
            if (el && el.classList) el.classList.remove('active');
            marker.setZIndex(1);
        });

        if (item.overlay) {
            item.overlay.setZIndex(999);
            const el = item.overlay.getContent();
            if (el && el.classList) el.classList.add('active');
        }

        const pos = new kakao.maps.LatLng(item.y, item.x);
        map.setLevel(2);
        map.panTo(pos);

        clearActiveTooltip();
        if (showMarkers) {
            const tooltipEl = document.createElement('div');
            tooltipEl.className = 'pin-name-tooltip';
            tooltipEl.textContent = item.title;

            activeTooltipOverlay = new kakao.maps.CustomOverlay({
                position: pos,
                content: tooltipEl,
                yAnchor: 2.1
            });
            activeTooltipOverlay.setMap(map);
        }
    }
}

export function setNavigationApp(app) {
    navigationApp = app;
}

// 특정 맛집의 설정된 전용 길찾기 링크 실행
export function goRoute(item) {
    window.skueatTrack?.('directions', { restaurant_id: item.ID });

    // 식당 이름에서 쉼표(,)를 제거하여 맵 API URL 파싱 에러 방지
    const cleanTitle = item.title.replace(/,/g, ' ');
    const encodedTitle = encodeURIComponent(cleanTitle);

    if (navigationApp === 'kakaomap') {
        // 카카오맵 외부 길찾기 웹용 링크 (위도, 경도 순)
        const url = `https://map.kakao.com/link/to/${encodedTitle},${item.y},${item.x}`;
        window.open(url, '_blank', 'noopener,noreferrer');
    } else if (navigationApp === 'kakaonavi') {
        // 카카오내비 앱 실행용 SDK 스키마 (경도, 위도 순)
        const appUrl = `kakaonavi-sdk://navigate?name=${encodedTitle}&coordType=WGS84&x=${item.x}&y=${item.y}`;
        window.location.href = appUrl;

        // 모바일 브라우저 락 방지용 딜레이 폴백 (카카오맵 웹 길찾기로 연동)
        setTimeout(() => {
            const fallbackUrl = `https://map.kakao.com/link/to/${encodedTitle},${item.y},${item.x}`;
            window.open(fallbackUrl, '_blank', 'noopener,noreferrer');
        }, 1200);
    } else if (navigationApp === 'navermap') {
        // 네이버 지도 앱/웹 크로스플랫폼 대응
        // 1. 네이버 지도 웹용 v5 경로 (도착 좌표값에 COORD_POI 명시하여 목적지 자동 입력 처리)
        const webUrl = `https://map.naver.com/v5/directions/-/-/${item.x},${item.y},${encodedTitle},,COORD_POI/-/transit`;

        // 2. 모바일 브라우저인 경우 네이버 지도 앱 호출 시도
        const isMobile = /Android|webOS|iPhone|iPad|iPod|BlackBerry|IEMobile|Opera Mini/i.test(navigator.userAgent);

        if (isMobile) {
            // 네이버 지도 앱 전용 스키마 실행 (도보 길찾기)
            // 하위 호환성(dlat/dlng/dname) 및 신버전 규격(elat/elng/ename) 파라미터를 동시에 넘겨서 모든 버전의 네이버 지도 앱에 대응합니다.
            const appUrl = `nmap://route/walk?dlat=${item.y}&dlng=${item.x}&dname=${encodedTitle}&elat=${item.y}&elng=${item.x}&ename=${encodedTitle}&appname=skueat`;
            window.location.href = appUrl;

            // 앱이 미설치되었거나 구동 실패 시 웹페이지로 대체 로딩
            setTimeout(() => {
                window.open(webUrl, '_blank', 'noopener,noreferrer');
            }, 1200);
        } else {
            // PC 환경은 바로 v5 웹 브라우저 화면 오픈
            window.open(webUrl, '_blank', 'noopener,noreferrer');
        }
    }
}
