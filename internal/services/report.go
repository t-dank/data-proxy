package services

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"text/tabwriter"

	"data-proxy/internal/config"
	"data-proxy/internal/moduleapi"
)

// AccessReport shows who can use what: one table by client, one by module.
func AccessReport(cfg *config.Config, modules map[string]moduleapi.Entry, access moduleapi.Access) string {
	var b strings.Builder
	w := tabwriter.NewWriter(&b, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "CLIENT\tMODULES\tLIMITS")
	users := map[string][]string{}
	for _, name := range slices.Sorted(maps.Keys(cfg.Clients)) {
		fmt.Fprintf(w, "%s\t%s\t%s\n", name, strings.Join(access[name], ", "), cfg.Clients[name].Limits())
		for _, m := range access[name] {
			users[m] = append(users[m], name)
		}
	}
	w.Flush()
	b.WriteString("\n")
	w = tabwriter.NewWriter(&b, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "MODULE\tDATABASES\tUSED BY\tSTATUS")
	for _, m := range moduleapi.Names(modules) {
		who := strings.Join(users[m], ", ")
		if who == "" {
			who = "(nobody)"
		}
		dbs := strings.Join(modules[m].Databases, ", ")
		if dbs == "" {
			dbs = "-"
		}
		status := "ok"
		if err := cfg.CheckDatabases(modules[m].Databases); err != nil {
			status = "OFF: " + err.Error()
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", m, dbs, who, status)
	}
	w.Flush()
	return b.String()
}
