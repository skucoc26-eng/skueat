// XSS 방어를 위한 HTML 특수문자 이스케이프 함수
export function escapeHtml(str) {
    if (!str) return '';
    return String(str)
        .replace(/&/g, '&amp;')
        .replace(/</g, '&lt;')
        .replace(/>/g, '&gt;')
        .replace(/"/g, '&quot;')
        .replace(/'/g, '&#039;');
}

export async function fetchList(url) {
    const response = await fetch(url);
    if (!response.ok) throw new Error(`HTTP ${response.status}`);
    const items = await response.json();
    if (!Array.isArray(items)) throw new TypeError('목록 응답 형식이 잘못되었습니다.');
    return { items, next: response.headers?.get('X-Next-Cursor') };
}
