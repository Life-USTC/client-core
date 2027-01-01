package portal

// Session carries an existing portal grant. Its owner is responsible for
// storage and renewal. JSON output must not expose the grant by default.
type Session struct {
	PortalToken string `json:"-"`
}
