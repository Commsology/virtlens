package httpapi

// HoldsToken says whether the in-cluster token cache holds an entry for the token. It is here, in a test file,
// so that tests can see who was let go without the production code growing a way to ask.
func (a *Auth) HoldsToken(token string) bool {
	c := a.tokens()
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.entries[tokenID(token)]
	return ok
}

// HeldTokens is how many entries the in-cluster token cache holds.
func (a *Auth) HeldTokens() int {
	c := a.tokens()
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}
