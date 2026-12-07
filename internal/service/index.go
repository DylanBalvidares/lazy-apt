package service

import (
	"sort"
	"strings"

	"lazy-apt/internal/domain"
)

// Filter narrows the installed catalog. An empty Source or Status means "all".
type Filter struct {
	Source domain.Source
	Status string
	Meta   map[string]string
}

func (f Filter) Clone() Filter {
	clone := f
	if f.Meta != nil {
		clone.Meta = make(map[string]string, len(f.Meta))
		for key, value := range f.Meta {
			clone.Meta[key] = value
		}
	}
	return clone
}

func (f Filter) IsZero() bool {
	return f.Source == "" && f.Status == "" && len(f.Meta) == 0
}

type FilterTab struct {
	Key    string
	Label  string
	Values []string
}

// filterableKeys limits facets to manager metadata that users actually filter
// by: APT section/priority, Snap channel/revision/publisher and Flatpak
// remote/branch/runtime.
var filterableKeys = map[string]bool{
	"seccion":   true,
	"prioridad": true,
	"canal":     true,
	"revision":  true,
	"editor":    true,
	"remoto":    true,
	"rama":      true,
	"runtime":   true,
}

// Index is built once per catalog load. Search text, counters and filter
// values are precomputed so rendering and keystrokes never re-scan metadata.
type Index struct {
	packages   []domain.Package
	search     []string
	total      int
	installed  int
	upgradable int
	bySource   map[domain.Source]int
	tabs       []FilterTab
}

func NewIndex(packages []domain.Package) *Index {
	sorted := make([]domain.Package, len(packages))
	copy(sorted, packages)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Name == sorted[j].Name {
			return sorted[i].Source < sorted[j].Source
		}
		return sorted[i].Name < sorted[j].Name
	})

	index := &Index{
		packages: sorted,
		search:   make([]string, len(sorted)),
		total:    len(sorted),
		bySource: make(map[domain.Source]int, len(domain.Sources)),
	}
	tabIndex := map[string]int{}
	for i, pkg := range sorted {
		index.search[i] = pkg.SearchText()
		index.bySource[pkg.Source]++
		if pkg.Upgradable() {
			index.upgradable++
		} else {
			index.installed++
		}
		for _, detail := range pkg.Details {
			if detail.Value == "" || !filterableKeys[detail.Key] {
				continue
			}
			tab, ok := tabIndex[detail.Key]
			if !ok {
				tab = len(index.tabs)
				tabIndex[detail.Key] = tab
				index.tabs = append(index.tabs, FilterTab{Key: detail.Key, Label: detail.Label})
			}
			index.tabs[tab].Values = append(index.tabs[tab].Values, detail.Value)
		}
	}
	for i := range index.tabs {
		index.tabs[i].Values = uniqueSorted(index.tabs[i].Values)
	}
	return index
}

func uniqueSorted(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

func (i *Index) Packages() []domain.Package { return i.packages }

func (i *Index) Totals() (total, installed, upgradable int) {
	return i.total, i.installed, i.upgradable
}

func (i *Index) SourceCount(source domain.Source) int { return i.bySource[source] }

// Tabs returns manager metadata facets (section, priority, channel, remote...).
func (i *Index) Tabs() []FilterTab { return i.tabs }

func (i *Index) Tab(key string) (FilterTab, bool) {
	for _, tab := range i.tabs {
		if tab.Key == key {
			return tab, true
		}
	}
	return FilterTab{}, false
}

// Filter returns the packages matching query and filter in index order.
func (i *Index) Filter(filter Filter, query string) []domain.Package {
	query = domain.Normalize(query)
	result := make([]domain.Package, 0, i.total)
	for n, pkg := range i.packages {
		if query != "" && !strings.Contains(i.search[n], query) {
			continue
		}
		if !filter.matches(pkg) {
			continue
		}
		result = append(result, pkg)
	}
	return result
}

func (f Filter) matches(pkg domain.Package) bool {
	if f.Source != "" && pkg.Source != f.Source {
		return false
	}
	if f.Status != "" && f.Status != "todos" && pkg.Status.String() != f.Status {
		return false
	}
	for key, value := range f.Meta {
		if value == "" {
			continue
		}
		if pkg.DetailValue(key) != value {
			return false
		}
	}
	return true
}

// Counts returns the number of packages per facet value with the other active
// filters applied. Keys are "source", "status" and every metadata key; the
// empty value counts the packages matching the other facets.
func (i *Index) Counts(filter Filter, query string) map[string]map[string]int {
	counts := map[string]map[string]int{}
	record := func(key, value string) {
		if counts[key] == nil {
			counts[key] = map[string]int{}
		}
		counts[key][value]++
	}

	sourceFilter := filter
	sourceFilter.Source = ""
	for _, pkg := range i.Filter(sourceFilter, query) {
		record("source", "")
		record("source", string(pkg.Source))
	}

	statusFilter := filter
	statusFilter.Status = ""
	for _, pkg := range i.Filter(statusFilter, query) {
		record("status", "")
		record("status", pkg.Status.String())
	}

	for _, tab := range i.tabs {
		metaFilter := filter.Clone()
		if metaFilter.Meta != nil {
			delete(metaFilter.Meta, tab.Key)
		}
		for _, pkg := range i.Filter(metaFilter, query) {
			record(tab.Key, "")
			record(tab.Key, pkg.DetailValue(tab.Key))
		}
	}
	return counts
}

// Page is one slice of a query result.
type Page struct {
	Items      []domain.Package
	Total      int
	Page       int
	PageSize   int
	TotalPages int
}

// Paginate slices items for a 1-based page number.
func Paginate(items []domain.Package, page, pageSize int) Page {
	if pageSize < 1 {
		pageSize = 1
	}
	total := len(items)
	totalPages := (total + pageSize - 1) / pageSize
	if totalPages < 1 {
		totalPages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	return Page{
		Items:      items[start:end],
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}
}
