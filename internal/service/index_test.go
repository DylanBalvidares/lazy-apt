package service

import (
	"fmt"
	"testing"

	"lazy-apt/internal/domain"
)

func indexFixture() *Index {
	return NewIndex([]domain.Package{
		{
			ID: "zlib1g", Name: "zlib1g", Source: domain.SourceAPT, Status: domain.StatusInstalled,
			Summary: "compression library",
			Details: []domain.Detail{{Key: "seccion", Label: "Sección", Value: "libs"}, {Key: "prioridad", Label: "Prioridad", Value: "optional"}},
		},
		{
			ID: "bash", Name: "bash", Source: domain.SourceAPT, Status: domain.StatusUpgradable,
			Summary: "GNU shell",
			Details: []domain.Detail{{Key: "seccion", Label: "Sección", Value: "shells"}, {Key: "prioridad", Label: "Prioridad", Value: "required"}},
		},
		{
			ID: "firefox", Name: "firefox", Source: domain.SourceSnap, Status: domain.StatusInstalled,
			Summary: "Navegador web",
			Details: []domain.Detail{{Key: "canal", Label: "Canal", Value: "latest/stable"}},
		},
	})
}

func TestIndexFilterBySourceStatusAndMetadata(t *testing.T) {
	index := indexFixture()

	if got := index.Filter(Filter{Source: domain.SourceSnap}, ""); len(got) != 1 || got[0].Name != "firefox" {
		t.Fatalf("source filter = %#v", got)
	}
	if got := index.Filter(Filter{Status: "actualizable"}, ""); len(got) != 1 || got[0].Name != "bash" {
		t.Fatalf("status filter = %#v", got)
	}
	if got := index.Filter(Filter{Meta: map[string]string{"seccion": "libs"}}, ""); len(got) != 1 || got[0].Name != "zlib1g" {
		t.Fatalf("metadata filter = %#v", got)
	}
	if got := index.Filter(Filter{}, "COMPRESS"); len(got) != 1 || got[0].Name != "zlib1g" {
		t.Fatalf("search filter = %#v", got)
	}
	if got := index.Filter(Filter{}, "navegador"); len(got) != 1 || got[0].Name != "firefox" {
		t.Fatalf("accent-insensitive search = %#v", got)
	}
}

func TestIndexBuildsMetadataTabs(t *testing.T) {
	index := indexFixture()
	tabs := index.Tabs()
	if len(tabs) != 3 {
		t.Fatalf("tabs = %#v", tabs)
	}
	if tabs[0].Key != "seccion" || len(tabs[0].Values) != 2 {
		t.Fatalf("section tab = %#v", tabs[0])
	}
	if tabs[2].Key != "canal" || tabs[2].Label != "Canal" {
		t.Fatalf("channel tab = %#v", tabs[2])
	}
}

func TestCountsIgnoreTheirOwnFacet(t *testing.T) {
	index := indexFixture()
	counts := index.Counts(Filter{Source: domain.SourceAPT}, "")
	if counts["source"][""] != 3 {
		t.Fatalf("source total with source cleared = %d, want 3", counts["source"][""])
	}
	if counts["source"][string(domain.SourceAPT)] != 2 {
		t.Fatalf("apt count = %d, want 2", counts["source"][string(domain.SourceAPT)])
	}
	if counts["status"]["actualizable"] != 1 {
		t.Fatalf("upgradable count = %d, want 1", counts["status"]["actualizable"])
	}
	if counts["seccion"]["libs"] != 1 {
		t.Fatalf("section count = %d, want 1", counts["seccion"]["libs"])
	}
}

func TestPaginate(t *testing.T) {
	items := make([]domain.Package, 23)
	page := Paginate(items, 2, 10)
	if page.Page != 2 || page.TotalPages != 3 || len(page.Items) != 10 || page.Total != 23 {
		t.Fatalf("page = %#v", page)
	}
	page = Paginate(items, 9, 10)
	if page.Page != 3 || len(page.Items) != 3 {
		t.Fatalf("clamped page = %#v", page)
	}
	empty := Paginate(nil, 1, 10)
	if empty.Page != 1 || empty.TotalPages != 1 || len(empty.Items) != 0 {
		t.Fatalf("empty page = %#v", empty)
	}
}

func BenchmarkIndexFilterLargeCatalog(b *testing.B) {
	packages := make([]domain.Package, 0, 5000)
	for i := 0; i < 5000; i++ {
		packages = append(packages, domain.Package{
			ID: fmt.Sprintf("package-%04d", i), Name: fmt.Sprintf("package-%04d", i),
			Source: domain.SourceAPT, Summary: "benchmark package",
			Details: []domain.Detail{{Key: "seccion", Value: fmt.Sprintf("section-%d", i%20)}},
		})
	}
	index := NewIndex(packages)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = index.Filter(Filter{Status: "instalado"}, "package")
	}
}

func BenchmarkIndexBuildLargeCatalog(b *testing.B) {
	packages := make([]domain.Package, 0, 5000)
	for i := 0; i < 5000; i++ {
		packages = append(packages, domain.Package{ID: fmt.Sprintf("package-%04d", i), Name: "benchmark", Summary: "benchmark package"})
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = NewIndex(packages)
	}
}
