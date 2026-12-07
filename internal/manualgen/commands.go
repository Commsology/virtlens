package manualgen

import (
	"fmt"
	"strings"
)

func (g *gen) commandPages() error {
	g.section("Command line")
	title, err := fitTitle("Find a VirtLens command and the flags it takes")
	if err != nil {
		return err
	}
	desc, err := describe("Each virtlens command has a page that lists its flags, the type of value each takes and the default used when you leave it out.")
	if err != nil {
		return err
	}
	head, err := g.open(title, desc, GroupCommandLine, g.in.Intros[GroupCommandLine], commandLineTerms)
	if err != nil {
		return err
	}
	var idx strings.Builder
	idx.WriteString(head)
	var crows []row
	for _, c := range g.in.Commands {
		crows = append(crows, row{"virtlens " + c.Name, fmt.Sprintf("| %s | %d |\n", link("virtlens "+c.Name, CommandSlug(c.Name)), len(c.Flags))})
	}
	writeRows(&idx, "Commands", "", "| Command | Flags |\n| --- | --- |\n", crows)
	idx.WriteString(nextSteps(nextInstall, nextPerms, link("Find a VirtLens API route and what it returns", apiPage), link("Look up a VirtLens health check and how to fix it", healthPage)))
	if err := g.page(cmdPage, "the command line index", idx.String()); err != nil {
		return err
	}
	for _, c := range g.in.Commands {
		page, err := g.commandPage(c)
		if err != nil {
			return err
		}
		if err := g.page(CommandSlug(c.Name), "command "+c.Name, page); err != nil {
			return err
		}
	}
	return nil
}

func (g *gen) commandPage(c Command) (string, error) {
	title, err := fitTitle("Use the virtlens " + c.Name + " command: flags and defaults")
	if err != nil {
		return "", fmt.Errorf("command %s: %v", c.Name, err)
	}
	var parts []string
	if len(c.Flags) == 0 {
		parts = []string{"The virtlens " + c.Name + " command takes no flags, so there is nothing to set.", "Run it as virtlens " + c.Name + ".", "The command line page lists every command."}
	} else {
		parts = []string{fmt.Sprintf("This page lists the %d flags of the virtlens %s command, the type of value each takes, its default, and what the flag does.", len(c.Flags), c.Name),
			"A flag you leave out has its default."}
	}
	desc, err := describe(parts...)
	if err != nil {
		return "", fmt.Errorf("command %s: %v", c.Name, err)
	}
	head, err := g.open(title, desc, GroupCommandLine, "", commandTerms(len(c.Flags) > 0))
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(head)
	if len(c.Flags) == 0 {
		b.WriteString("This command takes no flags.\n")
		b.WriteString(commandNextSteps(c.Name))
		return b.String(), nil
	}
	lead := fmt.Sprintf("A flag of `virtlens %s` is written with two dashes, `--name value`, or `--name` for a flag that is on or off; one dash works too. A flag you do not give has the default shown.", c.Name)
	var rows []row
	for _, f := range c.Flags {
		def := "none"
		if f.Default != "" {
			def = cellCode(f.Default)
		}
		typ := f.Type
		if typ == "" { // a flag with no value is on or off; the flag package prints a default only for on
			typ, def = "on or off", "off"
			if f.Default == "true" {
				def = "on"
			}
		}
		rows = append(rows, row{"--" + f.Name, fmt.Sprintf("| %s | %s | %s | %s |\n", cellCode("--"+f.Name), cell(typ), def, cell(sentence(f.Usage)))})
	}
	writeRows(&b, "Flags", lead, "| Flag | Value | Default | What it does |\n| --- | --- | --- | --- |\n", rows)
	b.WriteString(commandNextSteps(c.Name))
	return b.String(), nil
}

// commandNextSteps closes a command page with the command list and the page that uses the command.
func commandNextSteps(name string) string {
	links := []string{link("Find a VirtLens command and the flags it takes", cmdPage)}
	switch name {
	case "serve":
		links = append(links, nextInstall, nextPerms)
	case "export":
		links = append(links, "[Export the VirtLens inventory to a file on a schedule](scheduled-export.md)", nextExport)
	case "mcp":
		links = append(links, "[Ask VirtLens questions from an AI assistant with MCP](connect-ai-assistant.md)")
	case "check-cel":
		links = append(links, nextRules)
	case "diff":
		links = append(links, "[Compare two VirtLens workbooks to see what changed](tutorial-compare-workbooks.md)")
	case "capture":
		links = append(links, "[Start VirtLens and sign in to a cluster or the demo](getting-started.md)")
	default:
		links = append(links, nextInstall)
	}
	return nextSteps(links...)
}
