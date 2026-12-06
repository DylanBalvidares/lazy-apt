package domain

import "strings"

type PackageStatus int

const (
	StatusAvailable PackageStatus = iota
	StatusInstalled
	StatusUpgradable
)

func (s PackageStatus) String() string {
	switch s {
	case StatusInstalled:
		return "instalado"
	case StatusUpgradable:
		return "actualizable"
	default:
		return "disponible"
	}
}

type RiskLevel int

const (
	RiskNone RiskLevel = iota
	RiskWarn
	RiskBlock
)

type Package struct {
	Name             string
	Installed        bool
	Upgradable       bool
	InstalledVersion string
	CandidateVersion string
	Section          string
	Priority         string
	ShortDescription string
	Description      string
	Depends          string
	Size             string
	Essential        bool
	Protected        bool
}

func (p Package) Status() PackageStatus {
	if p.Upgradable {
		return StatusUpgradable
	}
	if p.Installed {
		return StatusInstalled
	}
	return StatusAvailable
}

func (p Package) SearchText() string {
	return strings.ToLower(p.Name + " " + p.ShortDescription)
}

type Operation string

const (
	OpInstall Operation = "install"
	OpUpgrade Operation = "upgrade"
	OpRemove  Operation = "remove"
	OpPurge   Operation = "purge"
	OpUpdate  Operation = "update"
)

func (o Operation) String() string {
	switch o {
	case OpInstall:
		return "instalar"
	case OpUpgrade:
		return "actualizar"
	case OpRemove:
		return "eliminar"
	case OpPurge:
		return "purgar"
	case OpUpdate:
		return "refrescar índices"
	default:
		return string(o)
	}
}

type UpgradeInfo struct {
	Name             string
	CurrentVersion   string
	CandidateVersion string
}
