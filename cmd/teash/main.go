package main

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"os"
	"runtime/debug"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/ansible"
	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/teleport"
	"github.com/willgorman/teash/internal/tui"
)

// version is set by goreleaser's default ldflags (-X main.version=...).
var version string

func main() {
	cluster := flag.String("cluster", "", "override cluster name")
	exportFormat := flag.String("format", "yaml", "export format: yaml or toml")
	showVersion := flag.Bool("version", false, "print the teash version and exit")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: teash [options] [command]

Commands:
  (none)                     Launch the TUI
  import <source>            Import labels from a YAML/TOML file, URL, or git repo
  import-ansible <source>    Import ansible inventory groups and host vars as labels
  export                     Export labels to stdout
  import-filters <path|url>  Import saved filter sets from a YAML/TOML file or URL
  export-filters             Export saved filter sets to stdout

Import sources:
  /path/to/labels.yaml                                  local file
  https://example.com/labels.yaml                        HTTP(S) URL
  git+https://github.com/org/repo.git//labels.yaml#main  git repo (path + optional ref after //)

Ansible inventory sources (import-ansible, run it with -h for its own options):
  /path/to/hosts.yaml                                   a single inventory file
  /path/to/inventory/                                   a directory, walked recursively
  git+https://github.com/org/repo.git//inventory#main   git repo (directory or file after //)

Options:
`)
		flag.PrintDefaults()
	}
	flag.Parse()

	// Before DetectCluster, so it works without tsh or a login.
	if *showVersion {
		fmt.Println("teash", versionString())
		return
	}

	client := teleport.NewTshClient()

	cacheStore, err := cache.NewFileStore()
	if err != nil {
		fatalf("cache init: %v", err)
	}

	labelStore, err := labels.NewFileStore()
	if err != nil {
		fatalf("label store init: %v", err)
	}

	filterSetStore, err := filtersets.NewFileStore()
	if err != nil {
		fatalf("filter set store init: %v", err)
	}

	svc := app.NewService(client, cacheStore, labelStore, filterSetStore)

	if err := svc.DetectCluster(context.Background()); err != nil {
		fatalf("detecting cluster: %v", err)
	}

	if *cluster != "" {
		svc.SetCluster(*cluster)
	}

	args := flag.Args()
	if len(args) == 0 {
		runTUI(svc)
		return
	}

	switch args[0] {
	case "import":
		runImport(svc, args[1:])
	case "import-ansible":
		runImportAnsible(svc, args[1:])
	case "export":
		runExport(svc, *exportFormat)
	case "import-filters":
		runImportFilterSets(svc, args[1:])
	case "export-filters":
		runExportFilterSets(svc, *exportFormat)
	default:
		fatalf("unknown command: %s", args[0])
	}
}

func runTUI(svc *app.Service) {
	model := tui.New(svc)
	p := tea.NewProgram(model, tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fatalf("error: %v", err)
	}
}

func runImport(svc *app.Service, args []string) {
	if len(args) == 0 {
		fatalf("import requires a file path, URL, or git+ source")
	}
	source := args[0]

	data, err := labels.Import(source)
	if err != nil {
		fatalf("import: %v", err)
	}

	if err := svc.ImportLabels(data); err != nil {
		fatalf("import: %v", err)
	}

	fmt.Println("Labels imported successfully.")
}

// runImportAnsible parses its own flag set: the global-flag style used above
// can't express per-command flags, and flag.Parse stops at the first
// non-flag argument, so everything after the subcommand is still here.
func runImportAnsible(svc *app.Service, args []string) {
	fs := flag.NewFlagSet("import-ansible", flag.ExitOnError)
	varSpec := fs.String("vars", "", "host vars to import as labels: comma-separated, each optionally <var>:<label-key>; \"none\" for no var labels (default \""+strings.Join(ansible.DefaultVarKeys, ",")+"\")")
	groupsKey := fs.String("groups-key", "", "label key for the joined group list; \"none\" to skip group labels (default \""+ansible.GroupsLabelKey+"\")")
	prefix := fs.String("prefix", "", "prefix applied to var-derived label keys, e.g. ansible_")
	files := fs.String("files", "", "comma-separated file names to look for when the source is a directory (default \""+strings.Join(ansible.DefaultFileNames, ",")+"\")")
	dryRun := fs.Bool("dry-run", false, "report what would be imported without writing any labels")
	verbose := fs.Bool("v", false, "list every unmatched hostname instead of the first 10")
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: teash import-ansible [options] <source>

Imports an ansible inventory's group memberships (as one space-separated
%s label) and a subset of its host vars as user labels on the
matching teleport hosts.

Sources:
  /path/to/hosts.yaml                                   a single inventory file
  /path/to/inventory/                                   a directory, walked recursively
  git+https://github.com/org/repo.git//inventory#main   git repo (directory or file after //)

Options:
`, ansible.GroupsLabelKey)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		return
	}

	rest := fs.Args()
	if len(rest) == 0 {
		fs.Usage()
		fatalf("import-ansible requires an inventory file, directory, or git+ source")
	}
	source := rest[0]

	varMappings, err := ansible.ParseVarSpecs(*varSpec)
	if err != nil {
		fatalf("import-ansible: %v", err)
	}

	var loadOpts ansible.LoadOptions
	if *files != "" {
		loadOpts.FileNames = splitList(*files)
	}

	inv, err := ansible.Load(source, loadOpts)
	if err != nil {
		fatalf("import-ansible: %v", err)
	}

	report, err := svc.ImportAnsibleInventory(inv, app.AnsibleImportOptions{
		Options: ansible.Options{
			GroupsKey: *groupsKey,
			Vars:      varMappings,
			Prefix:    *prefix,
		},
		DryRun: *dryRun,
	})
	if err != nil {
		fatalf("import-ansible: %v", err)
	}

	limit := 10
	if *verbose {
		limit = 0
	}
	fmt.Print(report.Detail(limit))

	// An import that matched nothing wrote nothing; exiting 0 would make it
	// look like it worked.
	if report.Matched == 0 {
		fatalf("\nNo inventory hosts matched any host in cluster %q. Check the source path,\n"+
			"refresh the server cache (press 'r' in teash), or compare the unmatched lists\n"+
			"above (with -v) to see whether the inventory uses a different hostname shape.",
			svc.ActiveCluster())
	}
}

// splitList splits a comma-separated flag value, dropping blank entries.
func splitList(value string) []string {
	var out []string
	for _, part := range strings.Split(value, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func runExport(svc *app.Service, format string) {
	data, err := svc.ExportLabels()
	if err != nil {
		fatalf("export: %v", err)
	}

	switch strings.ToLower(format) {
	case "yaml", "yml":
		if err := labels.ExportToYAML(os.Stdout, data); err != nil {
			fatalf("export: %v", err)
		}
	case "toml":
		if err := labels.ExportToTOML(os.Stdout, data); err != nil {
			fatalf("export: %v", err)
		}
	default:
		fatalf("unsupported format: %s (use yaml or toml)", format)
	}
}

func runImportFilterSets(svc *app.Service, args []string) {
	if len(args) == 0 {
		fatalf("import-filters requires a file path or URL")
	}
	source := args[0]

	var data filtersets.Data
	var err error

	if isURL(source) {
		data, err = filtersets.ImportFromURL(source)
	} else {
		data, err = filtersets.ImportFromFile(source)
	}
	if err != nil {
		fatalf("import-filters: %v", err)
	}

	if err := svc.ImportFilterSets(data); err != nil {
		fatalf("import-filters: %v", err)
	}

	fmt.Println("Filter sets imported successfully.")
}

func runExportFilterSets(svc *app.Service, format string) {
	data, err := svc.ExportFilterSets()
	if err != nil {
		fatalf("export-filters: %v", err)
	}

	switch strings.ToLower(format) {
	case "yaml", "yml":
		if err := filtersets.ExportToYAML(os.Stdout, data); err != nil {
			fatalf("export-filters: %v", err)
		}
	case "toml":
		if err := filtersets.ExportToTOML(os.Stdout, data); err != nil {
			fatalf("export-filters: %v", err)
		}
	default:
		fatalf("unsupported format: %s (use yaml or toml)", format)
	}
}

func isURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https")
}

// versionString falls back to the module version that `go install ...@vX.Y.Z`
// records when the binary wasn't built by goreleaser.
func versionString() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
