package service

import (
	"context"
	"sort"
	"strings"

	"lazy-apt/internal/apt"
	"lazy-apt/internal/domain"
)

type Filter struct {
	Status   string
	Section  string
	Priority string
}

type Packages struct{ catalog apt.Catalog }

func NewPackages(catalog apt.Catalog) *Packages { return &Packages{catalog: catalog} }

func (p *Packages) List(ctx context.Context) ([]domain.Package, error) {
	return p.catalog.List(ctx)
}

func (p *Packages) Detail(ctx context.Context, name string) (domain.Package, error) {
	return p.catalog.Detail(ctx, name)
}

func SearchAndFilter(packages []domain.Package, query string, filter Filter) []domain.Package {
	query = strings.ToLower(strings.TrimSpace(query))
	result := make([]domain.Package, 0, len(packages))
	for _, pkg := range packages {
		if query != "" && !strings.Contains(pkg.SearchText(), query) {
			continue
		}
		if filter.Status != "" && filter.Status != "todos" && pkg.Status().String() != filter.Status {
			continue
		}
		if filter.Section != "" && filter.Section != "todas" && !strings.EqualFold(pkg.Section, filter.Section) {
			continue
		}
		if filter.Priority != "" && filter.Priority != "todas" && !strings.EqualFold(pkg.Priority, filter.Priority) {
			continue
		}
		result = append(result, pkg)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result
}
