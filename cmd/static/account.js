'use strict';

const emailPattern = /^[a-z0-9!#$%&'*+/=?^_`{|}~-]+(?:\.[a-z0-9!#$%&'*+/=?^_`{|}~-]+)*@(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/;
const length = value => Array.from(value).length;
const bytes = value => new TextEncoder().encode(value).length;

function strength(password) {
    const conditions = {
        letters: /[A-Z]/.test(password) && /[a-z]/.test(password),
        digit: /[0-9]/.test(password),
        special: /[!@#$%^&*]/.test(password),
    };
    const count = Object.values(conditions).filter(Boolean).length;
    return { conditions, level: count === 3 ? 'strong' : count === 2 ? 'normal' : 'weak' };
}

function todayInKorea() {
    const parts = new Intl.DateTimeFormat('en', { timeZone: 'Asia/Seoul', year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date());
    const values = Object.fromEntries(parts.map(({ type, value }) => [type, value]));
    return [values.year, values.month, values.day].join('-');
}

function emailError(email) {
    const normalized = email.trim().toLowerCase();
    if (normalized.length > 254 || normalized.split('@', 1)[0].length > 64 || !emailPattern.test(normalized)) {
        return '올바른 이메일 주소를 입력해 주세요.';
    }
    return '';
}

function signupErrors(values, today = todayInKorea()) {
    const errors = {};
    const name = values.name.trim();
    if (!name || length(name) > 15 || /\p{Cc}/u.test(name)) errors.name = '이름을 1~15자로 입력해 주세요.';
    const invalidEmail = emailError(values.email);
    if (invalidEmail) errors.email = invalidEmail;
    if (length(values.password) < 8 || bytes(values.password) > 72) {
        errors.password = '비밀번호를 8자 이상, 72바이트 이하로 입력해 주세요.';
    } else if (strength(values.password).level === 'weak') {
        errors.password = '영문 대소문자, 숫자, 지정 특수문자 중 2가지 이상을 충족해 주세요.';
    }
    const date = new Date(values.birth_date + 'T00:00:00Z');
    if (!/^\d{4}-\d{2}-\d{2}$/.test(values.birth_date) || values.birth_date.startsWith('0000') ||
        !Number.isFinite(date.getTime()) || date.toISOString().slice(0, 10) !== values.birth_date || values.birth_date > today) {
        errors.birth_date = '올바른 생년월일을 입력해 주세요. 미래 날짜는 사용할 수 없습니다.';
    }
    const department = values.department.trim();
    const studentNumber = values.student_number.trim();
    if (length(department) > 80 || /\p{Cc}/u.test(department)) errors.department = '학과는 80자 이내로 입력해 주세요.';
    if (length(studentNumber) > 30 || /\p{Cc}/u.test(studentNumber)) errors.student_number = '학번은 30자 이내로 입력해 주세요.';
    if (!/^[0-9]{8}$/.test(values.code)) errors.code = '이메일로 받은 8자리 인증 코드를 입력해 주세요.';
    return errors;
}

function showErrors(form, errors, fields) {
    let firstInvalid;
    for (const node of form.querySelectorAll('[data-error]')) {
        const name = node.dataset.error;
        if (fields && !fields.includes(name)) continue;
        const message = errors[name] || '';
        const field = form.elements.namedItem(name);
        node.textContent = message;
        if (message) {
            field.setAttribute('aria-invalid', 'true');
            firstInvalid ||= field;
        } else {
            field.removeAttribute('aria-invalid');
        }
    }
    firstInvalid?.focus();
}

async function postAccount(endpoint, values) {
    try {
        const response = await fetch('/api/account/' + endpoint, {
            method: 'POST',
            headers: { 'Content-Type': 'application/json' },
            body: JSON.stringify(values),
        });
        if (response.ok) return { ok: true };
        const result = await response.json().catch(() => ({}));
        return {
            ok: false,
            fields: result.fields,
            error: result.error || (result.fields ? '' : '요청을 처리하지 못했습니다. 다시 시도해 주세요.'),
            retryAfter: Number(response.headers.get('Retry-After')) || 0,
        };
    } catch {
        return { ok: false, error: '네트워크 연결을 확인해 주세요.' };
    }
}

async function submitAccount(form, button, endpoint, values, success) {
    if (button.disabled) return;
    const status = form.querySelector('.form-status');
    status.classList.remove('success');
    status.textContent = '';
    button.disabled = true;
    try {
        const result = await postAccount(endpoint, values);
        if (result.ok) success();
        else {
            showErrors(form, result.fields || {});
            status.textContent = result.error;
        }
    } finally {
        button.disabled = false;
    }
}

function mountEmailVerification(form) {
    const email = form.elements.namedItem('email');
    const code = form.elements.namedItem('code');
    const send = form.querySelector('#send-code');
    const status = form.querySelector('#code-status');
    const fields = ['email', 'code'];
    const normalizedEmail = () => email.value.trim().toLowerCase();
    let address = normalizedEmail();
    let revision = 0;
    let timer;
    let retryAt = 0;
    let sent = false;

    function updateButton() {
        clearTimeout(timer);
        const seconds = Math.ceil((retryAt - Date.now()) / 1000);
        send.disabled = seconds > 0;
        send.textContent = seconds > 0 ? seconds + '초 후 다시 받기' : sent ? '다시 보내기' : '인증 코드 받기';
        if (seconds > 0) timer = setTimeout(updateButton, 1000);
    }

    function reset(nextAddress) {
        address = nextAddress;
        revision++;
        sent = false;
        retryAt = 0;
        code.value = '';
        status.textContent = '';
        showErrors(form, {}, fields);
        updateButton();
    }
    email.addEventListener('input', () => {
        if (address !== normalizedEmail()) reset(normalizedEmail());
    });
    form.addEventListener('reset', () => reset(''));

    send.addEventListener('click', async () => {
        const target = normalizedEmail();
        if (address !== target) reset(target);
        if (send.disabled) return;
        const error = emailError(target);
        showErrors(form, { email: error }, fields);
        if (error) return;
        const request = ++revision;
        send.disabled = true;
        send.textContent = '보내는 중…';
        status.textContent = '';
        const result = await postAccount('email-code', { email: target });
        if (request !== revision) return;
        if (normalizedEmail() !== target) {
            reset(normalizedEmail());
            return;
        }
        if (result.ok) {
            sent = true;
            code.value = '';
            status.textContent = '메일로 받은 8자리 코드를 10분 안에 입력해 주세요.';
            code.focus();
        } else {
            showErrors(form, result.fields || {}, fields);
            status.textContent = result.error;
        }
        retryAt = Date.now() + (result.ok ? 60 : result.retryAfter || 0) * 1000;
        updateButton();
    });
}

function mountAccount() {
    const login = document.querySelector('#email-login');
    const signup = document.querySelector('#email-signup');
    const password = signup.elements.namedItem('password');
    const indicator = document.querySelector('#password-strength');
    signup.elements.namedItem('birth_date').max = todayInKorea();
    password.addEventListener('input', () => {
        const { level } = strength(password.value);
        indicator.dataset.level = level;
        indicator.textContent = password.value ? '비밀번호 강도: ' + { weak: '약함', normal: '보통', strong: '강함' }[level] : '';
    });
    mountEmailVerification(signup);
    signup.addEventListener('submit', event => {
        event.preventDefault();
        const values = Object.fromEntries(new FormData(signup));
        const errors = signupErrors(values);
        showErrors(signup, errors);
        if (Object.keys(errors).length) return;
        submitAccount(signup, signup.querySelector('button[type="submit"]'), 'register', values, () => {
            signup.reset();
            indicator.textContent = '';
            login.reset();
            showErrors(login, {});
            login.elements.namedItem('email').value = values.email.trim();
            window.location.replace('#login-heading');
            const status = login.querySelector('.form-status');
            status.classList.add('success');
            status.textContent = '가입이 완료됐어요. 비밀번호를 입력해 로그인하세요.';
            login.elements.namedItem('password').focus();
        });
    });
    login.addEventListener('submit', event => {
        event.preventDefault();
        const values = Object.fromEntries(new FormData(login));
        const errors = {};
        const error = emailError(values.email);
        if (error) errors.email = error;
        if (!values.password || bytes(values.password) > 72) errors.password = '비밀번호를 확인해 주세요.';
        showErrors(login, errors);
        if (Object.keys(errors).length) return;
        submitAccount(login, login.querySelector('button[type="submit"]'), 'login', values, () => window.location.replace('/'));
    });
}

if (typeof document !== 'undefined') document.addEventListener('DOMContentLoaded', mountAccount);
if (typeof module !== 'undefined') module.exports = { signupErrors, strength, showErrors, mountEmailVerification };
