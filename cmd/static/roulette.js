import { escapeHtml } from './common.js';
import { currentRestaurants, focusOn } from './restaurants.js';

let isRouletteRunning = false;

// 🎲 룰렛 제어 및 초기 설정
export function initRoulette() {
    const modal = document.getElementById('roulette-modal');
    const closeBtn = document.getElementById('btn-close-roulette');
    const startBtn = document.getElementById('btn-start-roulette');
    const randomBtn = document.getElementById('btn-random');

    if (!modal || !closeBtn || !startBtn || !randomBtn) return;

    randomBtn.addEventListener('click', () => {
        if (currentRestaurants.length === 0) {
            alert("추천할 음식점이 없습니다! 필터를 확인해 주세요.");
            return;
        }
        modal.classList.add('open');
        resetRoulette();
    });

    closeBtn.addEventListener('click', () => {
        if (isRouletteRunning) return;
        modal.classList.remove('open');
    });

    modal.addEventListener('click', (e) => {
        if (isRouletteRunning) return;
        if (e.target === modal) {
            modal.classList.remove('open');
        }
    });

    startBtn.addEventListener('click', () => runRouletteAnimation(currentRestaurants));
}

function resetRoulette() {
    const inner = document.getElementById('roulette-inner');
    const resultBox = document.getElementById('roulette-result');
    const startBtn = document.getElementById('btn-start-roulette');

    if (!inner || !resultBox || !startBtn) return;

    inner.style.transition = 'none';
    inner.style.transform = 'translateY(0)';
    inner.innerHTML = '<div class="roulette-item">🎲 룰렛을 돌려보세요! 🎲</div>';

    resultBox.classList.remove('show');
    resultBox.innerHTML = '';
    startBtn.disabled = false;
}

export function runRouletteAnimation(restaurants) {
    if (isRouletteRunning || restaurants.length === 0) return;

    // 💡 카페/술집 제외 옵션 필터링
    let candidates = [...restaurants];
    const excludeCafe = document.getElementById('chk-roulette-exclude-cafe')?.checked;
    const excludePub = document.getElementById('chk-roulette-exclude-pub')?.checked;

    if (excludeCafe) {
        candidates = candidates.filter(item => !/카페|커피|디저트/.test(item.food) && !item.tags?.includes('카페·디저트'));
    }
    if (excludePub) {
        candidates = candidates.filter(item => !/술집|호프|주점|포차/.test(item.food) && !item.tags?.includes('술집'));
    }

    if (candidates.length === 0) {
        alert("선택한 조건에 맞는 음식점이 없습니다! 제외 옵션을 해제해 주세요.");
        return;
    }

    isRouletteRunning = true;

    const startBtn = document.getElementById('btn-start-roulette');
    const inner = document.getElementById('roulette-inner');
    const resultBox = document.getElementById('roulette-result');

    if (startBtn) startBtn.disabled = true;
    if (resultBox) resultBox.classList.remove('show');

    // 1. 당첨 맛집 선정
    const winnerIndex = Math.floor(Math.random() * candidates.length);
    const winner = candidates[winnerIndex];
    window.skueatTrack?.('roulette', { restaurant_id: winner.ID });

    // 2. 흐르는 애니메이션을 위한 아이템 어레이 조립 (30개 배치)
    const totalItems = 30;
    const rouletteItems = [];

    for (let i = 0; i < totalItems - 1; i++) {
        const randItem = candidates[Math.floor(Math.random() * candidates.length)];
        rouletteItems.push(randItem.title);
    }
    // 마지막에 당첨 항목을 주입하여 이곳에 정확히 멈추게 함
    rouletteItems.push(winner.title);

    inner.innerHTML = rouletteItems.map(title => `<div class="roulette-item">${escapeHtml(title)}</div>`).join('');

    // 강제 리플로우
    inner.style.transition = 'none';
    inner.style.transform = 'translateY(0)';
    inner.offsetHeight;

    // 3. 룰렛 회전 애니메이션 시작 (3.2초간 가속/감속 커브 적용)
    inner.style.transition = 'transform 3.2s cubic-bezier(0.1, 0.8, 0.1, 1)';
    inner.style.transform = `translateY(-${(totalItems - 1) * 80}px)`;

    // 4. 애니메이션 종료 후 처리
    setTimeout(() => {
        isRouletteRunning = false;

        if (resultBox) {
            resultBox.innerHTML = `
                <div>🎉 오늘의 추천: <strong>${escapeHtml(winner.title)}</strong></div>
                <button class="roulette-go-btn" id="btn-go-winner">📍 이 맛집 보러가기</button>
            `;
            resultBox.classList.add('show');

            document.getElementById('btn-go-winner').addEventListener('click', () => {
                document.getElementById('roulette-modal').classList.remove('open');

                const cards = document.querySelectorAll('.res-card');
                let matchedCard = null;
                cards.forEach(card => {
                    if (parseInt(card.dataset.id) === winner.ID) {
                        matchedCard = card;
                    }
                });

                if (matchedCard) {
                    matchedCard.scrollIntoView({ behavior: 'smooth', block: 'center' });
                    focusOn(winner, matchedCard);
                }
            });
        }
    }, 3300);
}
