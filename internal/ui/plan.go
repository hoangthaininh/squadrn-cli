package ui

import (
	"slices"
	"strconv"
	"strings"

	"github.com/hoangthaininh/squadrn-cli/internal/msg"
	"github.com/hoangthaininh/squadrn-cli/internal/state"
)

// group orders the headings of a plan: this machine, then accounts, then workspaces.
func group(c state.Change) string {
	switch {
	case c.Workspace != "":
		return "2" + c.Workspace
	case c.Account != "":
		return "1" + c.Account
	}
	return "0"
}

var symbols = map[state.Action]struct {
	mark  string
	style style
}{
	state.ActionCreate: {"+", green},
	state.ActionModify: {"~", yellow},
	state.ActionDelete: {"-", red},
}

// Plan prints the changes a write command is about to make, grouped (machine-wide changes
// first, then by account, then by workspace) and sorted by path, then the summary line. An
// empty plan prints "Nothing to change.". Quiet and JSON modes print nothing.
func (p *Printer) Plan(pl state.Plan) {
	if p.opts.JSON || p.opts.Quiet {
		return
	}
	if len(pl) == 0 {
		_ = p.write(p.out, msg.Text("apply.nothing", nil)+"\n")
		return
	}
	sorted := slices.Clone(pl)
	slices.SortStableFunc(sorted, func(a, b state.Change) int {
		if c := strings.Compare(group(a), group(b)); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	var b strings.Builder
	counts := map[state.Action]int{}
	for i, c := range sorted {
		if i == 0 || group(c) != group(sorted[i-1]) {
			header := msg.Text("plan.machine", nil)
			switch {
			case c.Workspace != "":
				header = msg.Text("plan.workspace", map[string]string{"workspace": c.Workspace})
			case c.Account != "":
				header = msg.Text("plan.header", map[string]string{"account": c.Account})
			}
			b.WriteString(paint(p.outColor, bold, header) + "\n")
		}
		sym := symbols[c.Action]
		b.WriteString("  " + paint(p.outColor, sym.style, sym.mark) + " " + p.display(c.Path))
		if label := c.KeyLabel(); label != "" {
			b.WriteString("  (" + msg.Escape(label) + ")")
		}
		b.WriteString("\n")
		counts[c.Action]++
	}
	b.WriteString("\n" + msg.Text("plan.summary", map[string]string{
		"create": strconv.Itoa(counts[state.ActionCreate]),
		"modify": strconv.Itoa(counts[state.ActionModify]),
		"delete": strconv.Itoa(counts[state.ActionDelete]),
	}) + "\n")
	_ = p.write(p.out, b.String())
}
