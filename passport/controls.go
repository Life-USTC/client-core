package passport

// Controls describes the current Passport fields, submit controls and tabs.
// Browser adapters add their own visibility and actionability checks.
type Controls struct {
	Username       string `json:"username"`
	Password       string `json:"password"`
	PasswordSubmit string `json:"password_submit"`
	OTPInput       string `json:"otp_input"`
	OTPSubmit      string `json:"otp_submit"`
	PasswordTab    string `json:"password_tab"`
	OTPTab         string `json:"otp_tab"`
}

func BrowserControls() Controls {
	return Controls{
		Username:       "#nameInput",
		Password:       `input[type="password"]`,
		PasswordSubmit: "button#submitBtn",
		OTPInput:       "input.opt_code_input",
		OTPSubmit:      `button[type="submit"]`,
		PasswordTab:    "账号密码",
		OTPTab:         "动态口令",
	}
}
