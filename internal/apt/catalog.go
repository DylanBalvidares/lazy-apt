package apt

import (
	"bufio"
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"lazy-apt/internal/domain"
)

type Catalog interface {
	List(context.Context) ([]domain.Package, error)
	Detail(context.Context, string) (domain.Package, error)
}

type APTCatalog struct {
	mu           sync.RWMutex
	runner       CommandRunner
	cache        map[string]domain.Package
	detailLoaded map[string]bool
}

func NewCatalog(runner CommandRunner) *APTCatalog {
	return &APTCatalog{runner: runner, cache: make(map[string]domain.Package), detailLoaded: make(map[string]bool)}
}

func (c *APTCatalog) List(ctx context.Context) ([]domain.Package, error) {
	available, err := c.runner.Run(ctx, "apt-cache", "dumpavail")
	if err != nil {
		return nil, fmt.Errorf("apt-cache dumpavail: %w: %s", err, strings.TrimSpace(string(available)))
	}
	packages := parseAvailable(string(available))

	installed, err := c.runner.Run(ctx, "dpkg-query", "-W", "-f=${binary:Package}\t${db:Status-Abbrev}\t${Version}\t${Section}\t${Priority}\t${Essential}\\n")
	if err != nil {
		return nil, fmt.Errorf("dpkg-query: %w: %s", err, strings.TrimSpace(string(installed)))
	}
	parseInstalled(string(installed), packages)

	upgradable, err := c.runner.Run(ctx, "apt", "list", "--upgradable")
	if err != nil {
		return nil, fmt.Errorf("apt list --upgradable: %w: %s", err, strings.TrimSpace(string(upgradable)))
	}
	parseUpgradable(string(upgradable), packages)

	result := make([]domain.Package, 0, len(packages))
	for _, pkg := range packages {
		result = append(result, pkg)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	c.mu.Lock()
	c.cache = make(map[string]domain.Package, len(result))
	c.detailLoaded = make(map[string]bool)
	for _, pkg := range result {
		c.cache[pkg.Name] = pkg
	}
	c.mu.Unlock()
	return result, nil
}

func parseAvailable(raw string) map[string]domain.Package {
	packages := make(map[string]domain.Package)
	for _, stanza := range strings.Split(raw, "\n\n") {
		fields := parseFields(stanza)
		name := fields["Package"]
		if name == "" {
			continue
		}
		pkg := packages[name]
		pkg.Name = name
		if pkg.CandidateVersion == "" {
			pkg.CandidateVersion = fields["Version"]
			pkg.Section = fields["Section"]
			pkg.Priority = fields["Priority"]
			pkg.ShortDescription = strings.SplitN(fields["Description"], "\n", 2)[0]
			pkg.Description = fields["Description"]
			pkg.Essential = strings.EqualFold(fields["Essential"], "yes")
			pkg.Protected = strings.EqualFold(fields["Protected"], "yes")
			pkg.Depends = fields["Depends"]
			pkg.Size = fields["Installed-Size"]
		}
		packages[name] = pkg
	}
	return packages
}

func parseFields(stanza string) map[string]string {
	fields := make(map[string]string)
	scanner := bufio.NewScanner(strings.NewReader(stanza))
	last := ""
	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, " ") && last == "Description" {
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

func parseInstalled(raw string, packages map[string]domain.Package) {
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		parts := strings.Split(scanner.Text(), "\t")
		if len(parts) < 6 || parts[0] == "" {
			continue
		}
		pkg := packages[parts[0]]
		pkg.Name = parts[0]
		pkg.Installed = strings.HasPrefix(strings.TrimSpace(parts[1]), "ii")
		pkg.InstalledVersion = parts[2]
		if pkg.Section == "" {
			pkg.Section = parts[3]
		}
		if pkg.Priority == "" {
			pkg.Priority = parts[4]
		}
		pkg.Essential = pkg.Essential || strings.EqualFold(parts[5], "yes")
		packages[pkg.Name] = pkg
	}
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
			pkg.Name = name
		}
		pkg.Upgradable = pkg.Installed
		if pkg.Upgradable {
			if start := strings.Index(line, " "); start >= 0 {
				if end := strings.Index(line[start+1:], " "); end >= 0 {
					pkg.CandidateVersion = line[start+1 : start+1+end]
				}
			}
		}
		packages[name] = pkg
	}
}

func (c *APTCatalog) Detail(ctx context.Context, name string) (domain.Package, error) {
	if !validPackageName(name) {
		return domain.Package{}, fmt.Errorf("nombre de paquete inválido: %q", name)
	}
	c.mu.RLock()
	pkg, ok := c.cache[name]
	loaded := c.detailLoaded[name]
	c.mu.RUnlock()
	if ok && loaded {
		return pkg, nil
	}
	output, err := c.runner.Run(ctx, "apt-cache", "show", name)
	if err != nil {
		return domain.Package{}, fmt.Errorf("apt-cache show %s: %w: %s", name, err, strings.TrimSpace(string(output)))
	}
	fields := parseFields(strings.SplitN(string(output), "\n\n", 2)[0])
	pkg.Name = name
	if fields["Version"] != "" {
		pkg.CandidateVersion = fields["Version"]
	}
	if policy, policyErr := c.runner.Run(ctx, "apt-cache", "policy", name); policyErr == nil {
		for _, line := range strings.Split(string(policy), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "Candidate:") {
				candidate := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "Candidate:"))
				if candidate != "(none)" && candidate != "" {
					pkg.CandidateVersion = candidate
				}
				break
			}
		}
	}
	pkg.Section = fields["Section"]
	pkg.Priority = fields["Priority"]
	pkg.ShortDescription = strings.SplitN(fields["Description"], "\n", 2)[0]
	pkg.Description = fields["Description"]
	pkg.Depends = fields["Depends"]
	pkg.Size = fields["Installed-Size"]
	pkg.Essential = pkg.Essential || strings.EqualFold(fields["Essential"], "yes")
	pkg.Protected = pkg.Protected || strings.EqualFold(fields["Protected"], "yes")
	c.mu.Lock()
	c.cache[name] = pkg
	c.detailLoaded[name] = true
	c.mu.Unlock()
	return pkg, nil
}

func validPackageName(name string) bool {
	if name == "" || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+.-:", r)) {
			return false
		}
	}
	return true
}
