package ustc

// NativeCASAutofillScript supplies the school login form protocol for a native
// web view. The caller provides username, password and a status display hook.
func NativeCASAutofillScript() string {
	return `
(function() {
    function fillForm() {
        const usernameInput = document.querySelector('input[id="nameInput"]') || document.querySelector('input[name="username"], input[name="user"]');
        const passwordInput = document.querySelector('input[type="password"]');
        const submitBtn = document.querySelector('button[id="submitBtn"], button[type="submit"], input[type="submit"]');

        if (!(usernameInput && passwordInput)) {
            setTimeout(fillForm, 500);
            return;
        }

        usernameInput.value = username;
        passwordInput.value = password;

        usernameInput.dispatchEvent(new Event('input', { bubbles: true }));
        usernameInput.dispatchEvent(new Event('change', { bubbles: true }));
        passwordInput.dispatchEvent(new Event('input', { bubbles: true }));
        passwordInput.dispatchEvent(new Event('change', { bubbles: true }));

        showAutofillStatus(usernameInput);

        if (!window.LIFE_USTC_AUTOSUBMIT_TRIGGERED && usernameInput.value && passwordInput.value) {
            window.LIFE_USTC_AUTOSUBMIT_TRIGGERED = true;
            const formEl = (usernameInput && usernameInput.closest('form')) || document.querySelector('form');
            setTimeout(function() {
                if (submitBtn) {
                    submitBtn.click();
                } else if (formEl && typeof formEl.requestSubmit === 'function') {
                    formEl.requestSubmit();
                } else if (formEl) {
                    formEl.submit();
                }
            }, 200);
        }
    }

    if (document.readyState === 'complete') {
        setTimeout(fillForm, 300);
    } else {
        window.addEventListener('load', function() { setTimeout(fillForm, 300); });
    }
})();
`
}
