function isMobileSheet(sheet) {
    return window.innerWidth <= 768 || window.matchMedia('(max-width: 768px)').matches ||
        window.getComputedStyle(sheet).position === 'absolute';
}

export function expandBottomSheet(targetPercent, belowPercent) {
    const sheet = document.getElementById('bottom-sheet');
    if (!sheet || !isMobileSheet(sheet)) return;

    const mainHeight = document.querySelector('.main-content')?.getBoundingClientRect().height;
    if (belowPercent !== undefined) {
        const threshold = (mainHeight ?? window.innerHeight) * (belowPercent / 100);
        if (sheet.getBoundingClientRect().height >= threshold) return;
    }
    sheet.style.transition = 'height 0.35s cubic-bezier(0.2, 0.9, 0.3, 1)';
    sheet.style.height = mainHeight === undefined
        ? `${targetPercent}%`
        : `${Math.round(mainHeight * (targetPercent / 100))}px`;

    // 목록 스크롤을 맨 위로 올려서 검색 결과가 즉시 첫 항목부터 보이게 함
    const listContainer = document.getElementById('res-list');
    if (listContainer) listContainer.scrollTop = 0;
    sheet.scrollTop = 0;
}

// 📱 모바일 하단 네비게이션 바텀시트 터치 & 드래그 & 탭 제어
export function initBottomSheet() {
    const sheet = document.getElementById('bottom-sheet');
    const handle = document.getElementById('sheet-handle');
    const listInfo = document.getElementById('list-count');
    const mainContent = document.querySelector('.main-content');

    if (!sheet || !handle || !mainContent) return;

    let isDragging = false;
    let startY = 0;
    let startHeight = 0;
    let totalDeltaY = 0;
    let capturedElement = null;
    let activePointerId = null;

    function startDrag(clientY, target = null, pointerId = null) {
        if (!isMobileSheet(sheet)) return;
        isDragging = true;
        startY = clientY;
        totalDeltaY = 0;
        startHeight = sheet.getBoundingClientRect().height;
        sheet.style.transition = 'none';

        if (pointerId !== null && target && target.setPointerCapture) {
            try {
                target.setPointerCapture(pointerId);
                capturedElement = target;
                activePointerId = pointerId;
            } catch (err) {}
        }
    }

    function moveDrag(clientY, e = null) {
        if (!isDragging) return;
        if (e && e.cancelable) {
            e.preventDefault();
        }

        const deltaY = startY - clientY;
        totalDeltaY = deltaY;
        let newHeight = startHeight + deltaY;

        const mainHeight = mainContent.getBoundingClientRect().height;
        const minHeight = Math.max(65, mainHeight * 0.12);
        const maxHeight = mainHeight * 0.95;

        if (newHeight < minHeight) newHeight = minHeight;
        if (newHeight > maxHeight) newHeight = maxHeight;

        sheet.style.height = `${newHeight}px`;
    }

    function endDrag() {
        if (!isDragging) return;
        isDragging = false;

        if (capturedElement && activePointerId !== null && capturedElement.releasePointerCapture) {
            try {
                capturedElement.releasePointerCapture(activePointerId);
            } catch (err) {}
        }
        capturedElement = null;
        activePointerId = null;

        sheet.style.transition = 'height 0.3s cubic-bezier(0.2, 0.9, 0.3, 1)';

        const currentHeight = sheet.getBoundingClientRect().height;
        const mainHeight = mainContent.getBoundingClientRect().height;
        const ratio = currentHeight / mainHeight;

        // 이동 거리가 8px 미만이면 '탭/클릭'으로 인식하여 높이 자동 토글
        if (Math.abs(totalDeltaY) < 8) {
            sheet.style.height = ratio >= 0.28 && ratio < 0.70 ? '95%' : '45%';
            return;
        }

        // 드래그 종료 시 비율에 맞춰 부드럽게 스냅
        if (ratio > 0.65) {
            sheet.style.height = '95%';
        } else if (ratio < 0.28) {
            sheet.style.height = '15%';
        } else {
            sheet.style.height = '45%';
        }
    }

    // 드래그 트리거 영역 (핸들 바 + 주변 맛집 카운트 헤더)
    const dragTargets = [handle];
    if (listInfo) dragTargets.push(listInfo);

    // 1. 모던 포인터 이벤트 (Android Chrome, Samsung Internet, iOS Safari 등 완벽 대응)
    dragTargets.forEach(target => {
        target.addEventListener('pointerdown', (e) => {
            if (e.pointerType === 'mouse' && e.button !== 0) return;
            startDrag(e.clientY, target, e.pointerId);
        });

        target.addEventListener('pointermove', (e) => {
            moveDrag(e.clientY, e);
        });

        target.addEventListener('pointerup', endDrag);
        target.addEventListener('pointercancel', endDrag);

        target.addEventListener('touchstart', (e) => {
            if (e.touches && e.touches.length > 0) {
                startDrag(e.touches[0].clientY);
            }
        }, { passive: true });
    });

    document.addEventListener('touchmove', (e) => {
        if (!isDragging) return;
        if (e.touches && e.touches.length > 0) {
            moveDrag(e.touches[0].clientY, e);
        }
    }, { passive: false });

    document.addEventListener('touchend', endDrag);
    document.addEventListener('touchcancel', endDrag);
}
