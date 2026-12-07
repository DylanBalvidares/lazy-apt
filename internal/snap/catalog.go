package snap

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

// List returns installed snaps. A failure of `snap refresh --list` only
// removes upgrade information; the installed list is still returned.
func (c *Catalog) List(ctx context.Context) ([]domain.Package, error) {
	output, err := c.runner.Run(ctx, "snap", "list")
	if err != nil {
		return nil, fmt.Errorf("snap list: %w: %s", err, strings.TrimSpace(string(output)))
	}
	packages := parseList(string(output))

	if updates, err := c.runner.Run(ctx, "snap", "refresh", "--list"); err == nil {
		applyUpdates(string(updates), packages)
	}

	c.mu.Lock()
	c.cache = make(map[string]domain.Package, len(packages))
	for _, pkg := range packages {
		c.cache[pkg.ID] = pkg
	}
	c.mu.Unlock()
	return packages, nil
}

func parseList(raw string) []domain.Package {
	var packages []domain.Package
	scanner := bufio.NewScanner(strings.NewReader(raw))
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), " ")
		if strings.TrimSpace(line) == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 5 || fields[0] == "Name" || strings.HasPrefix(fields[0], "No snaps") {
			continue
		}
		name, version, revision, tracking, publisher := fields[0], fields[1], fields[2], fields[3], fields[4]
		notes := joinNotes(fields[5:])
		pkg := domain.Package{
			ID:               name,
			Name:             name,
			Source:           domain.SourceSnap,
			InstalledVersion: version,
			CandidateVersion: version,
			Status:           domain.StatusInstalled,
			Capabilities:     capabilities(),
			Details: []domain.Detail{
				{Key: "canal", Label: "Canal", Value: tracking},
				{Key: "revision", Label: "Revisión", Value: revision},
				{Key: "editor", Label: "Editor", Value: publisher},
			},
		}
		if notes != "" {
			pkg.Details = append(pkg.Details, domain.Detail{Key: "notas", Label: "Notas", Value: notes})
		}
		packages = append(packages, pkg)
	}
	return packages
}

func joinNotes(fields []string) string {
	notes := strings.Join(fields, " ")
	notes = strings.ReplaceAll(notes, " - ", " ")
	if notes == "-" {
		return ""
	}
	return notes
}

func applyUpdates(raw string, packages []domain.Package) {
	updates := map[string]string{}
	scanner := bufio.NewScanner(strings.NewReader(raw))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 || fields[0] == "Name" {
			continue
		}
		updates[fields[0]] = fields[1]
	}
	for i := range packages {
		if candidate, ok := updates[packages[i].ID]; ok && candidate != "" && candidate != packages[i].InstalledVersion {
			packages[i].CandidateVersion = candidate
			packages[i].Status = domain.StatusUpgradable
		}
	}
}

// Detail enriches a snap with local `snap info` metadata. The command may
// contact the store, so it is only run on demand and its failure is ignored.
func (c *Catalog) Detail(ctx context.Context, id string) (domain.Package, error) {
	if !validName(id) {
		return domain.Package{}, fmt.Errorf("nombre de snap inválido: %q", id)
	}
	c.mu.RLock()
	pkg, cached := c.cache[id]
	c.mu.RUnlock()
	if !cached {
		pkg = domain.Package{
			ID:           id,
			Name:         id,
			Source:       domain.SourceSnap,
			Status:       domain.StatusInstalled,
			Capabilities: capabilities(),
		}
	}

	if output, err := c.runner.Run(ctx, "snap", "info", id); err == nil {
		summary, description := parseInfo(string(output))
		if summary != "" {
			pkg.Summary = summary
		}
		if description != "" {
			pkg.Description = description
		}
	} else if !cached {
		return domain.Package{}, fmt.Errorf("snap info %s: %w", id, err)
	}

	pkg.RiskFlags = riskFlags(pkg)
	c.mu.Lock()
	c.cache[id] = pkg
	c.mu.Unlock()
	return pkg, nil
}

func parseInfo(raw string) (summary, description string) {
	lines := strings.Split(raw, "\n")
	var body []string
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if strings.HasPrefix(line, "summary:") {
			summary = strings.TrimSpace(strings.TrimPrefix(line, "summary:"))
			continue
		}
		if !strings.HasPrefix(line, "description:") {
			continue
		}
		inline := strings.TrimSpace(strings.TrimPrefix(line, "description:"))
		if inline != "" && inline != "|" && inline != ">" {
			body = append(body, inline)
			continue
		}
		for j := i + 1; j < len(lines); j++ {
			next := lines[j]
			if next == "" || strings.HasPrefix(next, "  ") || strings.HasPrefix(next, "\t") {
				body = append(body, strings.TrimSpace(next))
				i = j
				continue
			}
			break
		}
	}
	return summary, strings.TrimSpace(strings.Join(body, "\n"))
}

func validName(name string) bool {
	if name == "" || len(name) > 40 || strings.HasPrefix(name, "-") {
		return false
	}
	for _, r := range name {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
			return false
		}
	}
	return true
}
