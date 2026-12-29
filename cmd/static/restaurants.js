import { escapeHtml, fetchList } from './common.js';
import { addMarker, clearMarkers, focusMarker, goRoute, sortByDistance } from './map.js';
import { mountReviews } from './reviews.js';
import { expandBottomSheet } from './sheet.js';

export let currentRestaurants = []; // 룰렛/랜덤 매칭에 사용될 현재 필터링된 맛집 목록 캐시
let latestRestaurantRequest = 0; // 이전 검색 응답이 새 검색 결과를 덮지 않도록 요청 순서 추적

function safeRestaurantUrl(raw) {
    try {
        const url = new URL(String(raw));
        return url.protocol === 'http:' || url.protocol === 'https:' ? url.href : '#';
    } catch {
        return '#';
    }
}

export async function fetchData(category = 'all', search = '') {
    const requestID = ++latestRestaurantRequest;
    const url = `/api/restaurants?${new URLSearchParams({ category, search })}`;
    try {
        const { items: data } = await fetchList(url);
        if (requestID !== latestRestaurantRequest) return;

        sortByDistance(data);
        currentRestaurants = data; // 룰렛용 현재 맛집 목록 캐싱
        renderList(data);
    } catch (error) {
        if (requestID !== latestRestaurantRequest) return;
        console.warn('식당 목록 로드 실패', error);
        document.getElementById('list-count').textContent = currentRestaurants.length
            ? '검색 실패 · 이전 목록을 표시합니다.'
            : '목록을 불러오지 못했습니다. 다시 검색해 주세요.';
    }
}

export function renderList(data) {
    const container = document.getElementById('res-list');
    document.getElementById('list-count').textContent = `주변 맛집 ${data.length}곳`;
    container.innerHTML = '';
    clearMarkers();

    data.forEach(item => {
        const card = document.createElement('div');
        card.className = 'res-card';
        card.dataset.id = item.ID;

        const avg = item.avg_rating || 0;
        const count = item.rating_count || 0;

        // 음식 카테고리 태그와 거리 텍스트 세팅
        let distanceHtml = '';
        if (item.distance !== undefined) {
            const distText = item.distance < 1000 ? `${Math.round(item.distance)}m` : `${(item.distance / 1000).toFixed(1)}km`;
            distanceHtml = `<span class="res-distance">🚶 ${distText}</span>`;
        }

        const tags = [item.food, ...(item.tags || [])];
        card.innerHTML = `
            <div class="res-card-header">
                <div class="res-food-tags">
                    ${tags.map(tag => `<span class="res-food-tag">#${escapeHtml(tag)}</span>`).join('')}
                </div>
                ${distanceHtml}
            </div>
            <a class="res-title" href="${escapeHtml(safeRestaurantUrl(item.url))}" target="_blank" rel="noopener noreferrer">${escapeHtml(item.title)}</a>
            <div class="rating-box">
                <span class="star-display filled">★</span>
                <span class="rating-score">${avg.toFixed(1)}</span>
                <span class="rating-count">(${Number(count) || 0})</span>
            </div>
            <div class="res-addr">${escapeHtml(item.addr)}</div>
            <div class="res-card-footer">
                <button class="route-link-btn">🚙 길찾기</button>
            </div>
        `;

        card.addEventListener('click', event => {
            if (!event.target.closest('a, button, .reviews-section')) focusOn(item, card);
        });
        container.appendChild(card);

        // 🚙 길찾기 버튼 바인딩
        card.querySelector('.route-link-btn')?.addEventListener('click', () => goRoute(item));
        addMarker(item, () => {
            focusOn(item, card);
            card.scrollIntoView({ behavior: 'smooth', block: 'center' });
        });
    });
}

export function focusOn(item, cardElement) {
    // 1. 다른 모든 카드의 활성 상태 제거 및 리뷰 목록 닫기
    document.querySelectorAll('.res-card').forEach(c => {
        c.classList.remove('active');
        const existingReviews = c.querySelector('.reviews-section');
        if (existingReviews) existingReviews.remove();
    });

    if (!cardElement) return;
    window.skueatTrack?.('detail', { restaurant_id: item.ID });
    cardElement.classList.add('active');
    focusMarker(item);
    mountReviews(item, cardElement);

    // 모바일(화면 너비 768px 이하)일 때 바텀시트를 충분히 올려주기
    if (window.innerWidth <= 768) {
        const sheet = document.getElementById('bottom-sheet');
        if (sheet) {
            const mainContent = document.querySelector('.main-content');
            const mainHeight = mainContent.getBoundingClientRect().height;
            const currentHeight = sheet.getBoundingClientRect().height;
            if (currentHeight < mainHeight * 0.4) {
                sheet.style.transition = 'height 0.3s ease-out';
                sheet.style.height = '45%';
            }
        }
    }
}

export function applyFilter(category, btn) {
    window.skueatTrack?.('category', { category });
    document.querySelectorAll('.cat-btn').forEach(b => b.classList.remove('active'));
    btn.classList.add('active');

    // 선택된 카테고리를 화면 안으로 부드럽게 스크롤
    btn.scrollIntoView({ behavior: 'smooth', inline: 'center', block: 'nearest' });

    // 카테고리 변경 시 40% 미만으로 접힌 목록만 확장합니다.
    expandBottomSheet(55, 40);

    const searchInput = document.getElementById('search-input');
    return fetchData(category, searchInput ? searchInput.value : '');
}

export function applySearch(recordSearch = true) {
    const input = document.getElementById('search-input');
    const activeBtn = document.querySelector('.cat-btn.active');
    const category = activeBtn ? activeBtn.dataset.category : 'all';

    // 모바일 가상 키보드가 검색 목록을 가리지 않도록 포커스 해제
    if (input) input.blur();

    // 💡 모바일에서 검색 시 자동으로 하단 네비게이션 바텀시트를 올려 바로 목록 확인 가능하게 처리
    expandBottomSheet(70);

    const keyword = input ? input.value.trim() : '';
    if (recordSearch && keyword) window.skueatTrack?.('search', { query: keyword.slice(0, 80), category });
    return fetchData(category, keyword);
}

// 🧭 상단 카테고리 바 수평 드래그 스크롤 및 탭 분리 제어
export function initCategoryScroll() {
    const nav = document.getElementById('category-nav');
    if (!nav) return;

    let isPointerDown = false;
    let startX = 0;
    let initialScrollLeft = 0;
    let isDragging = false;
    let dragDistance = 0;

    // 1. Pointer Events 지원 (모바일 터치 및 PC 마우스 드래그 공통 지원)
    nav.addEventListener('pointerdown', (e) => {
        if (e.pointerType === 'mouse' && e.button !== 0) return;
        isPointerDown = true;
        isDragging = false;
        dragDistance = 0;
        startX = e.clientX;
        initialScrollLeft = nav.scrollLeft;
    });

    window.addEventListener('pointermove', (e) => {
        if (!isPointerDown) return;
        const deltaX = e.clientX - startX;
        dragDistance = Math.abs(deltaX);
        if (dragDistance > 6) {
            isDragging = true;
            nav.scrollLeft = initialScrollLeft - deltaX;
        }
    });

    const endDrag = () => {
        if (!isPointerDown) return;
        isPointerDown = false;
        setTimeout(() => {
            isDragging = false;
        }, 100);
    };

    window.addEventListener('pointerup', endDrag);
    window.addEventListener('pointercancel', endDrag);

    // 2. 카테고리 버튼 클릭 이벤트 위임
    nav.addEventListener('click', (e) => {
        // 드래그 중이었다면 클릭 무시 (스와이프 스크롤 후 원치 않는 버튼 눌림 방지)
        if (isDragging || dragDistance > 6) {
            e.preventDefault();
            e.stopPropagation();
            return;
        }
        const btn = e.target.closest('.cat-btn');
        if (btn && btn.dataset.category) {
            applyFilter(btn.dataset.category, btn);
        }
    });
}
