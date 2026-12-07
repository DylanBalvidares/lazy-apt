package flatpak

import (
	"bufio"
	"context"
	"fmt"
	"strings"
	"sync"

	"lazy-apt/internal/domain"
)

type Catalog struct {
	mu     sync.RWMutex
	runner Runner
	cache  map[string]domain.Package
}

func NewCatalog(runner Runner) *Catalog {
	return &Catalog{runner: runner, cache: make(map[string]domain.Package)}
}

const wideColumns = "application,name,ref,version,branch,origin,size,runtime"
const narrowColumns = "application,name,ref,version,branch,origin,size"

// List returns system-wide Flatpak applications and runtimes. The runtime
// column is optional: older Flatpak versions reject it, so the list falls back
// to the narrow column set.
func (c *Catalog) List(ctx context.Context) ([]domain.Package, error) {
	output, err := c.runner.Run(ctx, "flatpak", "list", "--system", "--columns="+wideColumns)
	wide := true
	if err != nil {
		output, err = c.runner.Run(ctx, "flatpak", "list", "--system", "--columns="+narrowColumns)
		wide = false
	}
	if err != nil {
		return nil, fmt.Errorf("flatpak list: %w: %s", err, strings.TrimSpace(string(output)))
	}
	packages := parseList(string(output), wide)
	byRef := make(map[string]int, len(packages))
	for i, pkg := range packages {
		byRef[pkg.ID] = i
	}

	if updates, err := c.runner.Run(ctx, "flatpak", "remote-ls", "--system", "--updates", "--columns=ref,version"); err == nil {
		applyUpdates(string(updates), packages, byRef)
	}
	if running, err := c.runner.Run(ctx, "flatpak", "ps", "--columns=application"); err == nil {
		markRunning(string(running), packages)
	}
	for i := range packages {
		packages[i].RiskFlags = riskFlags(packages[i])
		packages[i].Details = detailsFor(packages[i].Details)
	}

	c.mu.Lock()
	c.cache = make(map[string]domain.Package, len(packages))
	for _, pkg := range packages {
		c.cache[pkg.ID] = pkg
	}
	c.mu.Unlock()
	return packages, nil
}

func parseList(raw string, wide bool) []domain.Package {
	var packages []domain.Package
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "\t")
		if len(parts) < 3 || parts[2] == "" || strings.HasPrefix(parts[2], "Ref") || parts[2] == "ref" {
			continue
		}
		application, name, ref := parts[0], parts[1], parts[2]
		version, branch, origin, size, runtime := field(parts, 3), field(parts, 4), field(parts, 5), field(parts, 6), ""
		if wide {
			runtime = field(parts, 7)
		}
		if !strings.HasPrefix(ref, "app/") && !strings.HasPrefix(ref, "runtime/") {
			continue
		}
		id := application
		if id == "" {
			id = refID(ref)
		}
		if name == "" {
			name = id
		}
		pkg := domain.Package{
			ID:               ref,
			Name:             name,
			Source:           domain.SourceFlatpak,
			InstalledVersion: version,
			CandidateVersion: version,
			Status:           domain.StatusInstalled,
			Size:             size,
			Capabilities:     capabilities(),
		}
		pkg.Details = append(pkg.Details,
			domain.Detail{Key: "tipo", Label: "Tipo", Value: refType(ref)},
			domain.Detail{Key: "rama", Label: "Rama", Value: branch},
			domain.Detail{Key: "remoto", Label: "Remoto", Value: origin},
		)
		if runtime != "" {
			pkg.Details = append(pkg.Details, domain.Detail{Key: "runtime", Label: "Runtime", Value: runtime})
		}
		pkg.RiskFlags = riskFlags(pkg)
		packages = append(packages, pkg)
	}
	return packages
}

func field(parts []string, index int) string {
	if index >= len(parts) {
		return ""
	}
	return strings.TrimSpace(parts[index])
}

func refType(ref string) string {
	if strings.HasPrefix(ref, "runtime/") {
		return "runtime"
	}
	return "aplicación"
}

func refID(ref string) string {
	parts := strings.Split(ref, "/")
	if len(parts) > 1 {
		return parts[1]
	}
	return ref
}

func applyUpdates(raw string, packages []domain.Package, byRef map[string]int) {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "\t")
		if len(parts) < 2 {
			continue
		}
		ref, version := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		index, ok := byRef[ref]
		if !ok || version == "" || version == packages[index].InstalledVersion {
			continue
		}
		packages[index].CandidateVersion = version
		packages[index].Status = domain.StatusUpgradable
	}
}

func markRunning(raw string, packages []domain.Package) {
	running := map[string]bool{}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.EqualFold(line, "Application") || strings.EqualFold(line, "application") {
			continue
		}
		running[line] = true
	}
	for i := range packages {
		if running[refID(packages[i].ID)] {
			packages[i].Details = append(packages[i].Details, domain.Detail{Key: "en_ejecucion", Label: "En ejecución", Value: "sí"})
		}
	}
}

func detailsFor(details []domain.Detail) []domain.Detail {
	seen := map[string]bool{}
	result := make([]domain.Detail, 0, len(details))
	for _, detail := range details {
		if detail.Value == "" || seen[detail.Key] {
			if seen[detail.Key] {
				for i := range result {
					if result[i].Key == detail.Key && result[i].Value == "" {
						result[i].Value = detail.Value
					}
				}
			}
			continue
		}
		seen[detail.Key] = true
		result = append(result, detail)
	}
	return result
}

// Detail reads `flatpak info` on demand. If it fails, the list metadata is
// returned without error.
func (c *Catalog) Detail(ctx context.Context, id string) (domain.Package, error) {
	if !validRef(id) {
		return domain.Package{}, fmt.Errorf("referencia de Flatpak inválida: %q", id)
	}
	c.mu.RLock()
	pkg, cached := c.cache[id]
	c.mu.RUnlock()
	if !cached {
		idPart := refID(id)
		pkg = domain.Package{
			ID:           id,
			Name:         idPart,
			Source:       domain.SourceFlatpak,
			Status:       domain.StatusInstalled,
			Capabilities: capabilities(),
			Details: []domain.Detail{
				{Key: "tipo", Label: "Tipo", Value: refType(id)},
			},
		}
	}

	if output, err := c.runner.Run(ctx, "flatpak", "info", "--system", id); err == nil {
		match := parseInfo(string(output))
		mergeNonEmpty(&pkg.Name, match["Name"])
		mergeNonEmpty(&pkg.InstalledVersion, match["Version"])
		if pkg.CandidateVersion == "" {
			pkg.CandidateVersion = pkg.InstalledVersion
		}
		mergeNonEmpty(&pkg.Size, match["Installed size"])
		if runtime := match["Runtime"]; runtime != "" {
			pkg.Details = setDetail(pkg.Details, "runtime", "Runtime", runtime)
		}
		mergeNonEmpty(&pkg.Description, match["Description"])
		mergeNonEmpty(&pkg.Summary, match["Summary"])
		mergeNonEmpty(&pkg.Summary, firstLine(pkg.Description))
	} else if !cached {
		return domain.Package{}, fmt.Errorf("flatpak info %s: %w", id, err)
	}

	pkg.RiskFlags = riskFlags(pkg)
	c.mu.Lock()
	c.cache[id] = pkg
	c.mu.Unlock()
	return pkg, nil
}

func parseInfo(raw string) map[string]string {
	fields := map[string]string{}
	for _, line := range strings.Split(raw, "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}
		fields[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return fields
}

func mergeNonEmpty(target *string, value string) {
	if value = strings.TrimSpace(value); value != "" {
		*target = value
	}
}

func firstLine(value string) string {
	return strings.TrimSpace(strings.SplitN(value, "\n", 2)[0])
}

func setDetail(details []domain.Detail, key, label, value string) []domain.Detail {
	for i := range details {
		if details[i].Key == key {
			details[i].Value = value
			return details
		}
	}
	return append(details, domain.Detail{Key: key, Label: label, Value: value})
}

func validRef(ref string) bool {
	if ref == "" || strings.HasPrefix(ref, "-") || len(ref) > 512 {
		return false
	}
	for _, r := range ref {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("._-/", r)) {
			return false
		}
	}
	return true
}
