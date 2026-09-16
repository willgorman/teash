package main

import (
	"context"
	"flag"
	"fmt"
	"net/url"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/willgorman/teash/internal/app"
	"github.com/willgorman/teash/internal/cache"
	"github.com/willgorman/teash/internal/filtersets"
	"github.com/willgorman/teash/internal/labels"
	"github.com/willgorman/teash/internal/teleport"
	"github.com/willgorman/teash/internal/tui"
)

func main() {
	cluster := flag.String("cluster", "", "override cluster name")
	exportFormat := flag.String("format", "yaml", "export format: yaml or toml")
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `Usage: teash [options] [command]

Commands:
  (none)                     Launch the TUI
  import <source>            Import labels from a YAML/TOML file, URL, or git repo
  export                     Export labels to stdout
  import-filters <path|url>  Import saved filter sets from a YAML/TOML file or URL
  export-filters             Export saved filter sets to stdout

Import sources:
  /path/to/labels.yaml                                  local file
  https://example.com/labels.yaml                        HTTP(S) URL
  git+https://github.com/org/repo.git//labels.yaml#main  git repo (path + optional ref after //)

Options:
`)
		flag.PrintDefaults()
	}
	flag.Parse()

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

func fatalf(format string, args ...any) {
	fmt.Fprintf(os.Stderr, format+"\n", args...)
	os.Exit(1)
}
