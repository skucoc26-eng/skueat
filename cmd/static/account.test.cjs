'use strict';

const test = require('node:test');
const assert = require('node:assert/strict');
const { signupErrors, strength, showErrors, mountEmailVerification } = require('./account.js');

test('password grades use the three requested groups and require eight characters', () => {
    assert.equal(strength('Abcd123!').level, 'strong');
    assert.equal(strength('Abcd1234').level, 'normal');
    assert.equal(strength('abcdef1!').level, 'normal');
    assert.equal(strength('abcd1234').level, 'weak');
    assert.equal(strength('Abcd123?').level, 'normal');
    const form = { name: '박스쿠', email: "a.b+id@example.com", password: 'Abcd1234', birth_date: '2004-02-29', department: '', student_number: '', code: '01234567' };
    assert.deepEqual(signupErrors(form, '2026-11-26'), {});
    assert.deepEqual(Object.keys(signupErrors({ ...form, name: '  ', email: 'a..b@example.com', password: 'Abc12!', birth_date: '2003-02-29', code: '' }, '2026-11-26')).sort(),
        ['birth_date', 'code', 'email', 'name', 'password']);
    assert.ok(signupErrors({ ...form, birth_date: '2026-11-27' }, '2026-11-26').birth_date);
});

test('field warnings use textContent, mark invalid fields and clear after correction', () => {
    let focused = 0;
    const attributes = new Map();
    const field = { setAttribute: (name, value) => attributes.set(name, value), removeAttribute: name => attributes.delete(name), focus: () => { focused++; } };
    const message = { dataset: { error: 'email' }, textContent: '' };
    const form = { querySelectorAll: () => [message], elements: { namedItem: () => field } };
    showErrors(form, { email: '이메일을 확인해 주세요.' });
    assert.equal(message.textContent, '이메일을 확인해 주세요.');
    assert.equal(attributes.get('aria-invalid'), 'true');
    assert.equal(focused, 1);
    showErrors(form, {});
    assert.equal(message.textContent, '');
    assert.equal(attributes.has('aria-invalid'), false);
});

function verificationForm(t) {
    function element() {
        return {
            listeners: {}, textContent: '', value: '', disabled: false,
            addEventListener(type, handler) { this.listeners[type] = handler; },
            focus() { this.focused = true; },
            setAttribute() {}, removeAttribute() {},
        };
    }
    const form = element();
    const email = element(), code = element(), send = element(), status = element();
    const errors = ['email', 'code', 'password'].map(error => ({ dataset: { error }, textContent: '' }));
    form.querySelectorAll = () => errors;
    form.querySelector = selector => ({ '#send-code': send, '#code-status': status })[selector];
    form.elements = { namedItem: name => ({ email, code })[name] };
    mountEmailVerification(form);
    const requests = [];
    t.mock.method(globalThis, 'fetch', (url, options) => new Promise(resolve => {
        requests.push({ url, values: JSON.parse(options.body), resolve });
    }));
    t.after(() => form.listeners.reset());
    function setEmail(value) {
        email.value = value;
        email.listeners.input();
    }
    return { form, code, send, status, errors, requests, setEmail };
}

test('send, retry countdown, resend, and address change update only the verification fields', async t => {
    let now = 1000, tick;
    t.mock.method(Date, 'now', () => now);
    t.mock.method(globalThis, 'setTimeout', fn => { tick = fn; return 1; });
    const { code, send, status, errors, requests, setEmail } = verificationForm(t);
    errors[2].textContent = '비밀번호를 확인해 주세요.';
    setEmail(' Student@Example.test ');
    const sending = send.listeners.click();
    await send.listeners.click();
    assert.equal(requests.length, 1);
    assert.equal(requests[0].url, '/api/account/email-code');
    assert.deepEqual(requests[0].values, { email: 'student@example.test' });
    requests[0].resolve(new Response(null, { status: 204 }));
    await sending;
    assert.equal(code.focused, true);
    assert.match(status.textContent, /8자리.*10분/);
    assert.equal(send.disabled, true);
    assert.match(send.textContent, /60초/);
    now += 59_000;
    tick();
    assert.match(send.textContent, /^1초/);
    now += 1000;
    tick();
    assert.equal(send.disabled, false);
    assert.equal(send.textContent, '다시 보내기');
    code.value = '01234567';
    const resend = send.listeners.click();
    requests[1].resolve(new Response(null, { status: 204 }));
    await resend;
    assert.equal(code.value, '');
    code.value = '02345678';
    setEmail('other@example.test');
    assert.equal(code.value, '');
    assert.equal(status.textContent, '');
    assert.equal(send.disabled, false);
    assert.equal(errors[2].textContent, '비밀번호를 확인해 주세요.');
});

test('late send results cannot overwrite a new address; server cooldown and reset are respected', async t => {
    const { form, send, status, errors, requests, setEmail } = verificationForm(t);
    setEmail('first@example.test');
    const first = send.listeners.click();
    setEmail('second@example.test');
    const second = send.listeners.click();
    requests[1].resolve(Response.json({ fields: { code: '잠시 후 다시 요청해 주세요.' } }, {
        status: 429, headers: { 'Retry-After': '7' },
    }));
    await second;
    requests[0].resolve(new Response(null, { status: 204 }));
    await first;
    assert.equal(status.textContent, '');
    assert.match(errors[1].textContent, /잠시 후/);
    assert.match(send.textContent, /7초/);
    assert.equal(send.disabled, true);
    form.listeners.reset();
    assert.equal(send.disabled, false);
    assert.equal(send.textContent, '인증 코드 받기');
    assert.equal(errors[1].textContent, '');
});
