import { escapeHtml, fetchList } from './common.js';

const pendingPages = new WeakMap();

export async function loadReviews(resId, listContainer, before = '', button = null) {
    const params = new URLSearchParams({ restaurant_id: resId });
    if (before) params.set('before', before);
    if (button) button.disabled = true;
    const request = fetchList(`/api/reviews?${params}`);
    pendingPages.set(listContainer, request);
    try {
        const { items: reviews, next } = await request;
        if (pendingPages.get(listContainer) !== request) return;
        if (button) button.remove();
        else listContainer.replaceChildren();

        if (!before && !reviews.length) {
            listContainer.textContent = '첫 번째 한 줄 평을 남겨보세요! ✍️';
            return;
        }

        reviews.forEach(rev => {
            const item = document.createElement('div');
            item.className = 'review-item';

            const scoreVal = Math.max(1, Math.min(5, Number(rev.score) || 5));
            const stars = '★'.repeat(scoreVal) + '☆'.repeat(5 - scoreVal);
            const displayName = escapeHtml(rev.author_name || '익명');
            const commentText = escapeHtml(rev.comment || '별점만 남겼습니다.');
            item.innerHTML = `
                <div class="review-item-header">
                    <span class="review-user">${displayName}</span>
                    <span class="review-stars">${stars}</span>
                </div>
                <div class="review-text">${commentText}</div>
            `;
            listContainer.appendChild(item);
        });
        if (next) {
            const more = document.createElement('button');
            more.type = 'button';
            more.className = 'review-more';
            more.textContent = '한 줄 평 더 보기';
            more.addEventListener('click', () => loadReviews(resId, listContainer, next, more));
            listContainer.appendChild(more);
        }
    } catch {
        if (pendingPages.get(listContainer) !== request) return;
        if (button) {
            button.disabled = false;
            button.textContent = '불러오기 실패 · 다시 시도';
        } else {
            listContainer.textContent = '한 줄 평을 불러오지 못했습니다.';
        }
    }
}

// 한 줄 평 제출 중복 방지 플래그
let isSubmittingReview = false;

// 한 줄 평 제출 함수
export async function submitComment(resId, form, reviewsList, item) {
    if (isSubmittingReview) return;

    const picker = form.querySelector('.star-picker');
    const score = picker.dataset.score || 5;
    const commentInput = form.querySelector('.review-comment-input');
    const comment = commentInput.value.trim();
    const limit = Number(document.body.dataset.reviewLimit);
    if ([...comment].length > limit) {
        alert(`한 줄 평은 ${limit}자까지 입력해 주세요.`);
        commentInput.focus();
        return;
    }

    const activeChip = form.querySelector('.author-chip.active');
    const authorType = activeChip ? activeChip.dataset.type : 'masked';
    const customInput = form.querySelector('.custom-nickname-input');
    const customName = customInput ? customInput.value.trim() : '';

    const formData = new URLSearchParams({
        restaurant_id: resId, score, comment, author_type: authorType, custom_name: customName,
    });

    isSubmittingReview = true;
    const submitBtn = form.querySelector('button[type="submit"]');
    if (submitBtn) submitBtn.disabled = true;

    try {
        const response = await fetch('/api/rate', {
            method: 'POST',
            headers: { 'Content-Type': 'application/x-www-form-urlencoded' },
            body: formData
        });
        const result = await response.json();
        if (response.ok) {
            alert("한 줄 평이 등록되었습니다! 🎉");
            commentInput.value = '';

            // 리뷰 새로고침
            loadReviews(resId, reviewsList);

            // 데이터 업데이트
            item.rating_count += 1;
            item.avg_rating = result.new_avg;

            // UI 갱신 (리스트의 평균 평점 및 개수 즉시 변경)
            const card = form.closest('.res-card');
            if (!card) return;
            const ratingScoreEl = card.querySelector('.rating-score');
            const ratingCountEl = card.querySelector('.rating-count');
            if (ratingScoreEl) ratingScoreEl.textContent = result.new_avg.toFixed(1);
            if (ratingCountEl) ratingCountEl.textContent = `(${item.rating_count})`;

            // 한 줄 평 목록 제목도 갱신
            const titleEl = card.querySelector('.reviews-title');
            if (titleEl) titleEl.textContent = `💬 한 줄 평 목록 (${result.new_avg.toFixed(1)} / 5.0)`;
        } else {
            alert(result.error || "평가 등록 실패");
        }
    } catch (e) {
        alert("네트워크 오류가 발생했습니다.");
    } finally {
        isSubmittingReview = false;
        if (submitBtn) submitBtn.disabled = false;
    }
}

// 평점 입력 폼 스타 토글러
export function setFormScore(picker, score) {
    picker.dataset.score = score;
    picker.querySelectorAll('.star-picker-star').forEach(star => {
        const value = Number(star.dataset.score);
        star.classList.toggle('active', value <= score);
        star.setAttribute('aria-pressed', String(value === score));
    });
}

export function mountReviews(item, cardElement) {
    const reviewsSec = document.createElement('div');
    reviewsSec.className = 'reviews-section';

    const reviewsTitle = document.createElement('div');
    reviewsTitle.className = 'reviews-title';
    reviewsTitle.textContent = `💬 한 줄 평 목록 (${(item.avg_rating || 0).toFixed(1)} / 5.0)`;
    reviewsSec.appendChild(reviewsTitle);

    const reviewsList = document.createElement('div');
    reviewsList.className = 'reviews-list';
    reviewsList.innerHTML = '<div style="text-align:center; padding:12px; color:#999; font-size:12px;">한 줄 평 불러오는 중...</div>';
    reviewsSec.appendChild(reviewsList);

    // 로그인 상태 유무에 따른 작성 폼 노출
    if (document.body.dataset.loggedIn === 'true') {
        const limit = Number(document.body.dataset.reviewLimit);
        const form = document.createElement('form');
        form.className = 'review-form';
        form.addEventListener('submit', e => {
            e.preventDefault();
            submitComment(item.ID, form, reviewsList, item);
        });
        form.innerHTML = `
            <div class="review-form-header">
                <span>한 줄 평 쓰기</span>
                <div class="star-picker" role="group" aria-label="별점" data-score="5">
                    ${[1, 2, 3, 4, 5].map(score => `
                        <button type="button" class="star-picker-star active" data-score="${score}"
                            aria-label="${score}점" aria-pressed="${score === 5}">★</button>`).join('')}
                </div>
            </div>
            <div class="author-selector-row">
                <div class="author-selector-title">👤 작성자 표기:</div>
                <div class="author-type-chips" role="group" aria-label="작성자 표기">
                    <button type="button" class="author-chip active" data-type="masked" aria-pressed="true" title="이름 마스킹 (예: 홍*동)">🛡️ 마스킹</button>
                    <button type="button" class="author-chip" data-type="anon" aria-pressed="false" title="완전 익명 표기">🎭 익명</button>
                    <button type="button" class="author-chip" data-type="custom" aria-pressed="false" title="원하는 닉네임 직접 입력">✏️ 닉네임</button>
                    <button type="button" class="author-chip" data-type="real" aria-pressed="false" title="로그인한 계정의 이름 그대로 표기">💬 계정 이름</button>
                </div>
                <input type="text" class="custom-nickname-input" placeholder="원하는 닉네임을 입력하세요 (최대 10자)" maxlength="10">
            </div>
            <div class="review-input-row">
                <input type="text" placeholder="한 줄 평을 남겨보세요! (최대 ${limit}자)" class="review-comment-input" required>
                <button type="submit" class="review-submit-btn">등록</button>
            </div>
        `;

        const picker = form.querySelector('.star-picker');
        picker.addEventListener('click', event => {
            const star = event.target.closest('.star-picker-star');
            if (star) setFormScore(picker, Number(star.dataset.score));
        });

        const chips = form.querySelectorAll('.author-chip');
        const customInput = form.querySelector('.custom-nickname-input');
        chips.forEach(chip => {
            chip.addEventListener('click', () => {
                chips.forEach(c => {
                    c.classList.toggle('active', c === chip);
                    c.setAttribute('aria-pressed', String(c === chip));
                });
                const custom = chip.dataset.type === 'custom';
                customInput.classList.toggle('show', custom);
                if (custom) customInput.focus();
            });
        });

        reviewsSec.appendChild(form);
    } else {
        const loginMsg = document.createElement('div');
        loginMsg.className = 'review-login-msg';
        loginMsg.innerHTML = `평가 및 한 줄 평 작성을 위해 <a class="review-login-link" href="/account">로그인</a>이 필요합니다.`;
        reviewsSec.appendChild(loginMsg);
    }

    cardElement.appendChild(reviewsSec);

    // 리뷰 실시간 로드
    loadReviews(item.ID, reviewsList);
}
