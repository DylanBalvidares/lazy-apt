package domain

import "strings"

// Source identifies the package manager that owns a package.
type Source string

const (
	SourceAPT     Source = "apt"
	SourceSnap    Source = "snap"
	SourceFlatpak Source = "flatpak"
)

// Sources is the presentation order used across the application.
var Sources = []Source{SourceAPT, SourceSnap, SourceFlatpak}

func (s Source) Label() string {
	switch s {
	case SourceAPT:
		return "APT"
	case SourceSnap:
		return "Snap"
	case SourceFlatpak:
		return "Flatpak"
	default:
		return string(s)
	}
}

// Short returns a compact badge used in dense list rows.
func (s Source) Short() string {
	switch s {
	case SourceAPT:
		return "apt"
	case SourceSnap:
		return "snap"
	case SourceFlatpak:
		return "flat"
	default:
		if s == "" {
			return "—"
		}
		return string(s)
	}
}

type PackageStatus int

const (
	StatusInstalled PackageStatus = iota
	StatusUpgradable
)

func (s PackageStatus) String() string {
	if s == StatusUpgradable {
		return "actualizable"
	}
	return "instalado"
}

// Detail is an ordered manager-specific metadata entry shown in the detail panel.
type Detail struct {
	Key   string
	Label string
	Value string
}

// Package is a package installed on the system, regardless of its manager.
type Package struct {
	ID               string
	Name             string
	Source           Source
	InstalledVersion string
	CandidateVersion string
	Status           PackageStatus
	Summary          string
	Description      string
	Size             string
	Details          []Detail
	Dependencies     []string
	RiskFlags        []string
	Capabilities     []Operation
}

// Key is stable across catalogs and safe to use as a map key.
func (p Package) Key() string { return string(p.Source) + "/" + p.ID }

func (p Package) Upgradable() bool { return p.Status == StatusUpgradable }

// SearchText is normalized once, when the index is built.
func (p Package) SearchText() string {
	return Normalize(p.Name + " " + p.ID + " " + p.Summary)
}

// DetailValue returns the metadata value for a normalized key.
func (p Package) DetailValue(key string) string {
	for _, detail := range p.Details {
		if detail.Key == key && detail.Value != "" {
			return detail.Value
		}
	}
	return ""
}

func (p Package) Supports(op Operation) bool {
	for _, capability := range p.Capabilities {
		if capability == op {
			return true
		}
	}
	return false
}

// Normalize lowercases text and folds Spanish accents for search.
func Normalize(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	if !strings.ContainsAny(value, "áéíóúüñ") {
		return value
	}
	replacer := strings.NewReplacer("á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u", "ü", "u", "ñ", "n")
	return replacer.Replace(value)
}

type Operation string

const (
	OpUpgrade Operation = "upgrade"
	OpRemove  Operation = "remove"
	OpPurge   Operation = "purge"
	OpRefresh Operation = "refresh"
)

// Operations lists package operations in presentation order.
var Operations = []Operation{OpUpgrade, OpRemove, OpPurge}

func (o Operation) String() string {
	switch o {
	case OpUpgrade:
		return "actualizar"
	case OpRemove:
		return "eliminar"
	case OpPurge:
		return "purgar"
	case OpRefresh:
		return "refrescar metadatos"
	default:
		return string(o)
	}
}

type RiskLevel int

const (
	RiskNone RiskLevel = iota
	RiskWarn
	RiskBlock
)

type Risk struct {
	Level   RiskLevel
	Reasons []string
}

// AddReason appends a human readable risk reason.
func (r *Risk) AddReason(reason string) {
	if reason != "" {
		r.Reasons = append(r.Reasons, reason)
	}
}
