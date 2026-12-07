package apt

import (
	"bufio"
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"lazy-apt/internal/domain"
)

type Catalog interface {
	List(context.Context) ([]domain.Package, error)
	Detail(context.Context, string) (domain.Package, error)
}

// installedFormat keeps one line per installed package. dpkg-query expands the
// backslash escapes itself.
const installedFormat = `${binary:Package}\t${db:Status-Abbrev}\t${Version}\t${Section}\t${Priority}\t${Essential}\t${Protected}\t${Installed-Size}\t${binary:Summary}\n`

type APTCatalog struct {
	mu     sync.RWMutex
	runner CommandRunner
	cache  map[string]domain.Package
}

func NewCatalog(runner CommandRunner) *APTCatalog {
	return &APTCatalog{runner: runner, cache: make(map[string]domain.Package)}
}

// List returns installed packages only. Candidate versions come from
// `apt list --upgradable`; a failure there degrades to "installed".
func (c *APTCatalog) List(ctx context.Context) ([]domain.Package, error) {
	installed, err := c.runner.Run(ctx, "dpkg-query", "-W", "-f="+installedFormat)
	if err != nil {
		return nil, fmt.Errorf("dpkg-query: %w: %s", err, strings.TrimSpace(string(installed)))
	}
	packages := parseInstalled(string(installed))

	if upgradable, err := c.runner.Run(ctx, "apt", "list", "--upgradable"); err == nil {
		parseUpgradable(string(upgradable), packages)
	}

	result := make([]domain.Package, 0, len(packages))
	for _, pkg := range packages {
		pkg.Capabilities = capabilities()
		pkg.RiskFlags = riskFlags(pkg)
		pkg.Details = detailsFor(pkg)
		result = append(result, pkg)
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Name == result[j].Name {
			return result[i].Source < result[j].Source
		}
		return result[i].Name < result[j].Name
	})

	c.mu.Lock()
	c.cache = make(map[string]domain.Package, len(result))
	for _, pkg := range result {
		c.cache[pkg.ID] = pkg
	}
	c.mu.Unlock()
	return result, nil
}

func capabilities() []domain.Operation {
	return []domain.Operation{domain.OpUpgrade, domain.OpRemove, domain.OpPurge, domain.OpRefresh}
}

func parseInstalled(raw string) map[string]domain.Package {
	packages := make(map[string]domain.Package)
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "\t")
		if len(parts) < 8 || parts[0] == "" {
			continue
		}
		status := strings.TrimSpace(parts[1])
		if !strings.HasPrefix(status, "i") {
			continue
		}
		size := ""
		if parts[7] != "" {
			if kib, err := strconv.ParseInt(strings.TrimSpace(parts[7]), 10, 64); err == nil {
				size = formatSize(kib)
			}
		}
		pkg := domain.Package{
			ID:               parts[0],
			Name:             parts[0],
			Source:           domain.SourceAPT,
			InstalledVersion: parts[2],
			CandidateVersion: parts[2],
			Status:           domain.StatusInstalled,
			Details:          nil,
			Size:             size,
		}
		pkg.Details = append(pkg.Details, domain.Detail{Key: "seccion", Label: "Sección", Value: parts[3]})
		pkg.Details = append(pkg.Details, domain.Detail{Key: "prioridad", Label: "Prioridad", Value: parts[4]})
		if status != "ii" {
			pkg.Details = append(pkg.Details, domain.Detail{Key: "estado", Label: "Estado dpkg", Value: status})
		}
		pkg.Details = append(pkg.Details, domain.Detail{Key: "essential", Label: "Essential", Value: boolText(strings.EqualFold(parts[5], "yes"))})
		pkg.Details = append(pkg.Details, domain.Detail{Key: "protected", Label: "Protected", Value: boolText(strings.EqualFold(parts[6], "yes"))})
		if len(parts) > 8 {
			pkg.Summary = strings.TrimSpace(strings.Join(parts[8:], "\t"))
		}
		packages[pkg.ID] = pkg
	}
	return packages
}

func parseUpgradable(raw string, packages map[string]domain.Package) {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "Listing") || !strings.Contains(line, "[upgradable from:") {
			continue
		}
		name := strings.SplitN(line, "/", 2)[0]
		pkg, ok := packages[name]
		if !ok {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			pkg.CandidateVersion = fields[1]
			if pkg.CandidateVersion != "" && pkg.CandidateVersion != pkg.InstalledVersion {
				pkg.Status = domain.StatusUpgradable
			}
		}
		packages[name] = pkg
	}
}

// Detail loads metadata for an installed package. It never replaces a known
// value with an empty one and prefers the stanza of the candidate version.
func (c *APTCatalog) Detail(ctx context.Context, name string) (domain.Package, error) {
	if !validPackageName(name) {
		return domain.Package{}, fmt.Errorf("nombre de paquete inválido: %q", name)
	}
	c.mu.RLock()
	pkg, cached := c.cache[name]
	c.mu.RUnlock()
	if !cached {
		pkg = domain.Package{ID: name, Name: name, Source: domain.SourceAPT}
	}
	if pkg.InstalledVersion == "" {
		if _, err := c.List(ctx); err != nil {
			return domain.Package{}, err
		}
		c.mu.RLock()
		pkg, cached = c.cache[name]
		c.mu.RUnlock()
		if !cached {
			return domain.Package{}, fmt.Errorf("el paquete %q no está instalado", name)
		}
	}

	output, err := c.runner.Run(ctx, "apt-cache", "show", name)
	if err != nil {
		return domain.Package{}, fmt.Errorf("apt-cache show %s: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	stanzas := parseStanzas(string(output))
	if len(stanzas) == 0 {
		return pkg, nil
	}

	candidate := pkg.CandidateVersion
	if policy, policyErr := c.runner.Run(ctx, "apt-cache", "policy", name); policyErr == nil {
		if value := parsePolicyCandidate(string(policy)); value != "" {
			candidate = value
			pkg.CandidateVersion = value
		}
	}

	fields := chooseStanza(stanzas, candidate)
	if value := strings.TrimSpace(fields["Section"]); value != "" {
		pkg.Details = setDetail(pkg.Details, "seccion", "Sección", value)
	}
	if value := strings.TrimSpace(fields["Priority"]); value != "" {
		pkg.Details = setDetail(pkg.Details, "prioridad", "Prioridad", value)
	}
	if value := formatInstalledSize(fields["Installed-Size"]); value != "" {
		pkg.Size = value
	}
	if description := strings.TrimSpace(fields["Description"]); description != "" {
		pkg.Description = description
		if summary := firstLine(description); summary != "" {
			pkg.Summary = summary
		}
	}
	if pkg.Summary == "" {
		pkg.Summary = strings.TrimSpace(fields["Summary"])
	}
	if depends := splitList(fields["Depends"]); len(depends) > 0 {
		pkg.Dependencies = depends
	}
	if value := strings.TrimSpace(fields["Version"]); value != "" {
		if candidate == "" || value == candidate {
			pkg.CandidateVersion = value
		}
	}

	pkg.Details = detailsFor(pkg)
	if fields["Essential"] != "" {
		pkg.Details = append(pkg.Details, domain.Detail{Key: "essential", Label: "Essential", Value: boolText(strings.EqualFold(fields["Essential"], "yes"))})
	}
	if fields["Protected"] != "" {
		pkg.Details = append(pkg.Details, domain.Detail{Key: "protected", Label: "Protected", Value: boolText(strings.EqualFold(fields["Protected"], "yes"))})
	}
	if arch := fields["Architecture"]; arch != "" {
		pkg.Details = append(pkg.Details, domain.Detail{Key: "arquitectura", Label: "Arquitectura", Value: arch})
	}
	pkg.RiskFlags = riskFlags(pkg)
	pkg.Capabilities = capabilities()

	c.mu.Lock()
	c.cache[name] = pkg
	c.mu.Unlock()
	return pkg, nil
}

func detailsFor(pkg domain.Package) []domain.Detail {
	details := make([]domain.Detail, 0, len(pkg.Details)+2)
	seen := map[string]bool{}
	for _, detail := range pkg.Details {
		if detail.Value == "" || seen[detail.Key] {
			continue
		}
		seen[detail.Key] = true
		details = append(details, detail)
	}
	if len(details) == 0 {
		return nil
	}
	return details
}

func formatInstalledSize(value string) string {
	if value == "" {
		return ""
	}
	kib, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil {
		return value
	}
	return formatSize(kib)
}

func formatSize(kib int64) string {
	if kib < 1024 {
		return fmt.Sprintf("%d KiB", kib)
	}
	return fmt.Sprintf("%.1f MiB", float64(kib)/1024)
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

func firstLine(value string) string {
	return strings.TrimSpace(strings.SplitN(value, "\n", 2)[0])
}

func splitList(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			result = append(result, item)
		}
	}
	return result
}

func parseStanzas(raw string) []map[string]string {
	var stanzas []map[string]string
	for _, block := range strings.Split(raw, "\n\n") {
		fields := parseFields(block)
		if fields["Package"] != "" {
			stanzas = append(stanzas, fields)
		}
	}
	return stanzas
}

func chooseStanza(stanzas []map[string]string, candidate string) map[string]string {
	if candidate != "" {
		for _, stanza := range stanzas {
			if stanza["Version"] == candidate {
				return stanza
			}
		}
	}
	return stanzas[0]
}

func parsePolicyCandidate(raw string) string {
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "Candidate:") {
			continue
		}
		candidate := strings.TrimSpace(strings.TrimPrefix(trimmed, "Candidate:"))
		if candidate == "(none)" {
			return ""
		}
		return candidate
	}
	return ""
}

func parseFields(stanza string) map[string]string {
	fields := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(stanza))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	last := ""
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, " ") && last != "" {
			value := strings.TrimSpace(line)
			if value == "." {
				fields[last] += "\n"
			} else {
				fields[last] += "\n" + value
			}
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		last = key
		fields[key] = strings.TrimSpace(value)
	}
	return fields
}

func boolText(value bool) string {
	if value {
		return "sí"
	}
	return "no"
}

func validPackageName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+.-:~", r)) {
			return false
		}
	}
	return true
}
