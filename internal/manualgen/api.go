package manualgen

import (
	"fmt"
	"strings"
)

func (g *gen) apiPage() error {
	g.section("API")
	title, err := fitTitle("Find a VirtLens API route and what it returns")
	if err != nil {
		return err
	}
	desc, err := describe("Each route of the VirtLens API is listed with what it does and whether it needs a signed-in user, read from the API contract.")
	if err != nil {
		return err
	}
	head, err := g.open(title, desc, GroupAPI, g.in.Intros[GroupAPI], apiTerms)
	if err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString(head)
	var rows []row
	for _, r := range g.in.Routes {
		rows = append(rows, row{r.Method + " " + r.Path, fmt.Sprintf("| %s | %s | %s |\n", cellCode(r.Method+" "+r.Path), cell(r.Summary), signIn(r))})
	}
	writeRows(&b, "Routes", "", "| Route | What it does | Sign-in |\n| --- | --- | --- |\n", rows)
	for _, r := range g.in.Routes {
		fmt.Fprintf(&b, "## %s %s\n\n", r.Method, escapeText(r.Path))
		if strings.TrimSpace(r.Summary) == "" {
			return fmt.Errorf("route %s %s has no summary in the contract", r.Method, r.Path)
		}
		b.WriteString(bullet("What it does:", text(sentence(r.Summary))))
		b.WriteString(bullet("Sign-in:", signInText(r)))
		if strings.TrimSpace(r.Description) != "" {
			b.WriteString("\n" + text(r.Description) + "\n")
		}
		b.WriteString("\n")
	}
	b.WriteString(nextSteps(link("Find a VirtLens table and read its columns and sources", tablesPage), "[Choose how people sign in to VirtLens on your cluster](sign-in-methods.md)", "[Ask VirtLens questions from an AI assistant with MCP](connect-ai-assistant.md)"))
	return g.page(apiPage, "the API page", b.String())
}

func signIn(r Route) string {
	if r.SignIn {
		return "signed-in user."
	}
	return "none."
}

func signInText(r Route) string {
	if r.SignIn {
		return "needs a signed-in user. What it returns is limited to what that user's own token may read on the cluster."
	}
	return "none."
}
