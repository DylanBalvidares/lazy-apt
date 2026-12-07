package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"lazy-apt/internal/domain"
	"lazy-apt/internal/service"
)

type layoutSizes struct {
	stacked      bool
	leftWidth    int
	rightWidth   int
	listHeight   int
	detailHeight int
	footerRows   int
}

func (m Model) View() string {
	if m.width <= 0 || m.height <= 0 {
		return "lazy-apt · iniciando…"
	}
	if m.op != nil {
		return m.operationView()
	}
	if m.height < 15 {
		return m.compactView()
	}
	if m.modal != "" {
		return m.modalView()
	}
	if m.filtering {
		return m.filterView()
	}
	sizes := m.layout()
	header := m.headerView(sizes.stacked)
	var panels string
	if sizes.stacked {
		panels = lipgloss.JoinVertical(lipgloss.Left,
			m.listView(sizes.leftWidth, sizes.listHeight),
			m.detailView(sizes.rightWidth, sizes.detailHeight),
		)
	} else {
		panels = lipgloss.JoinHorizontal(lipgloss.Top,
			m.listView(sizes.leftWidth, sizes.listHeight),
			" ",
			m.detailView(sizes.rightWidth, sizes.detailHeight),
		)
	}
	rows := []string{header}
	if rail := m.managerRail(); rail != "" {
		rows = append(rows, rail)
	}
	rows = append(rows, strings.Split(panels, "\n")...)
	rows = append(rows, m.footerLines(sizes.footerRows)...)
	return fitScreen(strings.Join(rows, "\n"), m.width, m.height)
}

// managerRailVisible folds the rail away on short or narrow terminals and when
// no manager could contribute to the catalog.
func (m Model) managerRailVisible() bool {
	if m.height < 18 || m.width < 72 {
		return false
	}
	for _, state := range m.snapshot.Sources {
		if state.Available {
			return true
		}
	}
	return false
}

func (m Model) layout() layoutSizes {
	headerRows := 1
	if m.managerRailVisible() {
		headerRows++
	}
	footerRows := 2
	if !m.managerRailVisible() && len(m.unavailableSources()) > 0 {
		footerRows++
	}
	panelHeight := max(2, m.height-headerRows-footerRows)
	stacked := m.width < 80
	if stacked {
		listHeight := max(6, panelHeight*2/5)
		if panelHeight-listHeight < 4 {
			listHeight = max(1, panelHeight/2)
		}
		return layoutSizes{
			stacked:      true,
			leftWidth:    m.width,
			rightWidth:   m.width,
			listHeight:   listHeight,
			detailHeight: panelHeight - listHeight,
			footerRows:   footerRows,
		}
	}
	gap := 1
	usable := m.width - gap
	leftWidth := usable * 42 / 100
	leftWidth = max(30, leftWidth)
	leftWidth = min(leftWidth, usable-30)
	return layoutSizes{
		leftWidth:    leftWidth,
		rightWidth:   usable - leftWidth,
		listHeight:   panelHeight,
		detailHeight: panelHeight,
		footerRows:   footerRows,
	}
}

func (m Model) compactView() string {
	lines := []string{styleTitle("lazy-apt")}
	if m.loading {
		lines = append(lines, styleMuted("cargando paquetes instalados…"))
	} else if len(m.matches) == 0 {
		lines = append(lines, "Sin paquetes visibles · f filtros · / buscar")
	} else {
		pkg := m.selectedPackage()
		lines = append(lines, trimText(statusGlyph(pkg)+" "+pkg.Source.Short()+" "+pkg.Name+" · "+versionText(pkg), max(1, m.width)))
	}
	lines = append(lines, styleMuted(trimText(m.status, max(1, m.width))))
	lines = append(lines, styleMuted(trimText(m.keyHintsShort(), max(1, m.width))))
	return fitScreen(strings.Join(lines, "\n"), m.width, m.height)
}

func (m Model) headerView(compact bool) string {
	left := styleTitle("lazy-apt") + styleMuted(" · paquetes instalados")
	right := "cargando…"
	if !m.loading {
		total, _, upgradable := m.packageCounts()
		if m.width < 80 {
			right = fmt.Sprintf("%s pkg · %s ↑", countText(total), countText(upgradable))
		} else {
			right = fmt.Sprintf("%s paquetes · %s actualizables", countText(total), countText(upgradable))
		}
	}
	if compact {
		left = styleTitle("lazy-apt")
	}
	// Availability never disappears: with the rail hidden it folds into the
	// header when there is room and into the footer in every case.
	if warnings := m.unavailableSources(); len(warnings) > 0 && !m.managerRailVisible() && m.width >= 80 {
		left += styleMuted(" · " + joinWarnings(warnings))
	}
	return alignLine(left, styleMuted(right), m.width)
}

// managerRail is the single distinctive element: one row with the real state
// and package count of every configured manager.
func (m Model) managerRail() string {
	if !m.managerRailVisible() {
		return ""
	}
	parts := make([]string, 0, len(m.service.Sources()))
	for _, source := range m.service.Sources() {
		state, ok := m.sourceState(source)
		count := 0
		if m.snapshot.Index != nil {
			count = m.snapshot.Index.SourceCount(source)
		}
		switch {
		case !ok || !state.Available:
			parts = append(parts, styleMuted(source.Short())+" "+styleWarning("× no disponible"))
		case state.Err != "":
			parts = append(parts, styleSource(source, source.Short())+" "+countText(count)+" "+styleWarning("⚠ con avisos"))
		default:
			parts = append(parts, styleSource(source, source.Short())+" "+countText(count)+" "+styleSuccess("●"))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return trimText(" "+strings.Join(parts, "    "), m.width)
}

func (m Model) footerLines(rows int) []string {
	state := m.status
	if state == "" {
		state = "Listo"
	}
	if m.statusTone == toneError {
		state = styleDanger(state)
	} else if m.statusTone == toneSuccess {
		state = styleSuccess(state)
	} else {
		state = styleMuted(state)
	}
	hints := styleMuted(m.keyHints())
	if rows == 1 {
		return []string{trimText(state+" · "+m.keyHintsShort(), m.width)}
	}
	lines := []string{trimText(state, m.width), trimText(hints, m.width)}
	if rows >= 3 {
		availability := joinWarnings(m.unavailableSources())
		if availability == "" {
			availability = "todos los gestores disponibles"
		}
		lines = append(lines, trimText(styleWarning(availability), m.width))
	}
	return lines
}

func (m Model) keyHints() string {
	switch {
	case m.searching:
		return "Enter/Esc terminar · Ctrl+U limpiar · escribir para buscar"
	case m.filtering:
		return "↑/↓ mover · Tab categoría · Enter aplicar · Esc cancelar · c limpiar"
	case m.modal == "checking":
		return "Esc cancela la comprobación"
	case m.modal == "confirm" || m.modal == "confirmName":
		return "Enter confirma · Esc cancela · PgUp/PgDn desplaza"
	case m.modal != "":
		return "Enter confirmar/cerrar · Esc volver · PgUp/PgDn desplazar"
	case m.focus == focusDetail:
		if m.width < 150 {
			return "Tab lista · ↑↓ · PgUp/Dn desplaza · Home/End · u/d/p/r · ? · q salir"
		}
		return "Tab lista · ↑/↓ desplazar · PgUp/PgDn desplaza · Home/End · u actualizar · d eliminar · p purgar · r metadatos · ? ayuda · q salir"
	default:
		if m.width < 150 {
			return "Tab detalle · ↑↓ · PgUp/Dn página · / buscar · f filtros · u/d/p/r · ? · q salir"
		}
		return "Tab detalle · ↑/↓ o j/k mover · PgUp/PgDn página · / buscar · f filtros · u actualizar · d eliminar · p purgar · r metadatos · ? ayuda · q salir"
	}
}

func (m Model) keyHintsShort() string {
	if m.searching {
		return "Enter/Esc terminar · Ctrl+U limpiar"
	}
	if m.filtering {
		return "↑/↓ mover · Enter aplicar · Esc cancelar"
	}
	if m.modal != "" {
		return "Enter continuar · Esc cancelar"
	}
	if m.focus == focusDetail {
		return "Tab lista · ↑↓ · PgUp/Dn desplaza · u/d/p/r · ? · q salir"
	}
	return "Tab detalle · ↑↓ · PgUp/Dn página · / buscar · f filtros · u/d/p/r · ? · q salir"
}

func (m Model) listView(width, height int) string {
	innerWidth := max(1, width-4)
	innerHeight := max(1, height-2)
	visibleRows := max(1, innerHeight-3)
	m = m.withListScroll(visibleRows)
	page := m.currentPage()
	items := page.Items
	start := min(m.listScroll, max(0, len(items)-1))
	end := min(len(items), start+visibleRows)
	title := listTitle(page, len(m.snapshot.Packages))
	pageStart := (page.Page - 1) * page.PageSize
	lines := []string{m.searchLine(innerWidth), m.filterChipLine(innerWidth)}
	if len(items) == 0 {
		switch {
		case m.loading:
			lines = append(lines, styleMuted("Esperando paquetes instalados…"))
		case m.catalogFailed:
			lines = append(lines, styleDanger("Ningún gestor disponible · Enter o Ctrl+R reintenta"))
		case len(m.snapshot.Packages) == 0:
			lines = append(lines, styleMuted("No hay paquetes instalados en los gestores disponibles"))
		default:
			lines = append(lines, styleMuted("Ningún paquete coincide · f limpia los filtros"))
		}
	} else {
		for i := start; i < end; i++ {
			lines = append(lines, m.packageRow(items[i], pageStart+i == m.selected, innerWidth))
		}
	}
	return renderPanel(title, lines, width, height, m.focus == focusList)
}

func (m Model) withListScroll(rows int) Model {
	page := m.currentPage()
	if len(page.Items) == 0 {
		m.listScroll = 0
		return m
	}
	offset := m.selected - (page.Page-1)*page.PageSize
	if offset < 0 {
		offset = 0
	}
	if offset < m.listScroll {
		m.listScroll = offset
	}
	if offset >= m.listScroll+rows {
		m.listScroll = offset - rows + 1
	}
	m.listScroll = max(0, min(m.listScroll, max(0, len(page.Items)-rows)))
	return m
}

func (m Model) searchLine(width int) string {
	value := m.query
	if m.searching {
		if value == "" {
			value = "buscar…"
		}
		return trimText(styleTitle("/")+" "+value+styleTitle("▏"), width)
	}
	if value == "" {
		return trimText(styleMuted("/ buscar…"), width)
	}
	return trimText("/ "+value, width)
}

func (m Model) filterChipLine(width int) string {
	chips := make([]string, 0, 3)
	if m.filter.Source != "" {
		chips = append(chips, "gestor:"+m.filter.Source.Label())
	}
	if m.filter.Status != "" {
		chips = append(chips, "estado:"+m.filter.Status)
	}
	for _, key := range sortedKeys(m.filter.Meta) {
		if value := m.filter.Meta[key]; value != "" {
			chips = append(chips, m.metaLabel(key)+":"+value)
		}
	}
	if len(chips) == 0 {
		return trimText(styleMuted("Todos los paquetes · f filtrar"), width)
	}
	return trimText(strings.Join(chips, "  ")+"  "+styleMuted("f editar"), width)
}

func (m Model) metaLabel(key string) string {
	if m.snapshot.Index != nil {
		if tab, ok := m.snapshot.Index.Tab(key); ok {
			return strings.ToLower(tab.Label)
		}
	}
	return key
}

func (m Model) packageRow(pkg domain.Package, selected bool, width int) string {
	marker, color := "●", colors.success
	if pkg.Upgradable() {
		marker, color = "↑", colors.warning
	}
	contentWidth := max(1, width-2)
	rightWidth := min(34, max(10, contentWidth/2))
	version := trimText(versionText(pkg), rightWidth)
	sourceLabel := fmt.Sprintf("%-4s", pkg.Source.Short())
	prefix := marker + " " + sourceLabel + " "
	nameWidth := max(1, contentWidth-lipgloss.Width(prefix)-rightWidth-1)
	name := trimText(pkg.Name, nameWidth)
	spaces := max(1, contentWidth-lipgloss.Width(prefix)-lipgloss.Width(name)-lipgloss.Width(version))
	if selected {
		// Every segment repaints the selection background so the source keeps
		// its color without breaking the highlight.
		rest := lipgloss.NewStyle().Foreground(colors.text).Background(colors.selected)
		markerStyle := lipgloss.NewStyle().Foreground(color).Background(colors.selected)
		sourceStyle := lipgloss.NewStyle().Foreground(sourceColor(pkg.Source)).Background(colors.selected)
		row := markerStyle.Render(marker) + rest.Render(" ") +
			sourceStyle.Render(sourceLabel) + rest.Render(" "+name+strings.Repeat(" ", spaces)+version)
		return trimText(lipgloss.NewStyle().Foreground(colors.accent).Render("▌")+" "+row, width)
	}
	left := lipgloss.NewStyle().Foreground(color).Render(marker) + " " + styleSource(pkg.Source, sourceLabel) + " " + name
	return trimText("  "+left+strings.Repeat(" ", spaces)+version, width)
}

// listTitle reports page, visible range and total so pagination is readable
// without an extra pager row.
func listTitle(page service.Page, catalogTotal int) string {
	first, last := 0, 0
	if len(page.Items) > 0 {
		first = (page.Page-1)*page.PageSize + 1
		last = first + len(page.Items) - 1
	}
	title := fmt.Sprintf("Página %d/%d · %s–%s de %s", page.Page, page.TotalPages, countText(first), countText(last), countText(page.Total))
	if page.Total != catalogTotal {
		title += fmt.Sprintf(" (de %s)", countText(catalogTotal))
	}
	return title
}

// detailPackage returns the selected package with the richer detail data when
// it has already been loaded.
func (m Model) detailPackage() domain.Package {
	pkg := m.selectedPackage()
	if m.detail != nil && m.detail.Key() == pkg.Key() {
		pkg = *m.detail
	}
	return pkg
}

func (m Model) detailView(width, height int) string {
	pkg := m.selectedPackage()
	if pkg.Key() == "" {
		return renderPanel("Detalle", []string{styleMuted("Selecciona un paquete de la lista para ver sus detalles.")}, width, height, m.focus == focusDetail)
	}
	pkg = m.detailPackage()
	title := pkg.Name + " · " + pkg.Source.Short() + " · " + m.packageStatusText(pkg) + m.detailScrollPosition()
	if m.detailLoading {
		title += " " + []string{"◐", "◓", "◑", "◒"}[m.spinner]
	}
	innerWidth := max(1, width-4)
	identity := m.detailIdentityLines(pkg, innerWidth)
	body := m.detailLinesFor(pkg, innerWidth)
	visible := m.detailViewportRows()
	start := min(m.detailScroll, max(0, len(body)-visible))
	end := min(len(body), start+visible)
	if start > 0 && end > start {
		body[start] = styleMuted("↑ contenido anterior")
	}
	if end < len(body) && end > start {
		body[end-1] = styleMuted("↓ más contenido · PgDn")
	}
	lines := append([]string{}, identity...)
	lines = append(lines, body[start:end]...)
	return renderPanel(title, lines, width, height, m.focus == focusDetail)
}

// detailIdentityLines is the fixed header: name/source/status live in the title
// and these lines keep versions, size, risk and detail errors in view while the
// body scrolls.
func (m Model) detailIdentityLines(pkg domain.Package, width int) []string {
	if pkg.Key() == "" {
		return nil
	}
	lines := []string{}
	installed := "Instalada " + valueOr(pkg.InstalledVersion, "—")
	if pkg.Upgradable() {
		candidate := "Candidata " + valueOr(pkg.CandidateVersion, "—")
		gap := width - lipgloss.Width(installed) - lipgloss.Width(candidate)
		if gap >= 2 {
			lines = append(lines, installed+strings.Repeat(" ", gap)+candidate)
		} else {
			lines = append(lines, installed, candidate)
		}
	} else {
		lines = append(lines, installed)
	}
	if pkg.Size != "" {
		lines = append(lines, "Tamaño "+pkg.Size)
	}
	if len(pkg.RiskFlags) > 0 {
		for _, line := range wrapText("⚠ "+strings.Join(pkg.RiskFlags, " · "), width) {
			lines = append(lines, styleDanger(line))
		}
	}
	if m.detailErr != "" {
		lines = append(lines, styleDanger("✗ No se pudo completar el detalle"))
		for _, line := range wrapText("Enter reintenta; se muestran los datos disponibles del catálogo", max(1, width-2)) {
			lines = append(lines, styleMuted("  "+line))
		}
	}
	lines = append(lines, styleMuted(strings.Repeat("─", max(1, width))))
	return lines
}

func (m Model) detailLines() []string {
	return m.detailLinesFor(m.detailPackage(), m.detailContentWidth())
}

func (m Model) detailLinesFor(pkg domain.Package, width int) []string {
	if pkg.Key() == "" {
		return []string{"Selecciona un paquete de la lista para ver sus detalles."}
	}
	labelWidth := min(20, max(12, width/3))
	lines := []string{}
	addMeta := func(label, value string) {
		prefix := fmt.Sprintf("%-*s", labelWidth, label)
		wrapped := wrapText(valueOr(value, "—"), max(1, width-labelWidth))
		if len(wrapped) == 0 {
			wrapped = []string{"—"}
		}
		lines = append(lines, prefix+wrapped[0])
		for _, continuation := range wrapped[1:] {
			lines = append(lines, strings.Repeat(" ", labelWidth)+continuation)
		}
	}
	lines = append(lines, styleTitle("Metadatos"))
	addMeta("ID", pkg.ID)
	addMeta("Resumen", pkg.Summary)
	for _, detail := range pkg.Details {
		if detail.Value == "" {
			continue
		}
		addMeta(detail.Label, detail.Value)
	}
	lines = append(lines, "", styleTitle("Dependencias"))
	if len(pkg.Dependencies) == 0 {
		lines = append(lines, "  —")
	} else {
		lines = append(lines, wrapIndented(strings.Join(pkg.Dependencies, ", "), width, "  ")...)
	}
	lines = append(lines, "", styleTitle("Descripción"))
	description := strings.TrimSpace(pkg.Description)
	if description == "" {
		description = strings.TrimSpace(pkg.Summary)
	}
	if description == "" {
		description = "Sin descripción disponible"
	}
	lines = append(lines, wrapIndented(description, width, "  ")...)
	return lines
}

func (m Model) modalView() string {
	title, body := m.modalContent()
	modalWidth := min(100, max(10, m.width-2))
	modalHeight := min(max(5, m.height-2), max(7, len(body)+5))
	if modalHeight > m.height {
		modalHeight = m.height
	}
	innerWidth := max(1, modalWidth-6)
	body = wrapStyledLines(body, innerWidth)
	innerHeight := max(1, modalHeight-5)
	start := min(m.modalScroll, max(0, len(body)-innerHeight))
	end := min(len(body), start+innerHeight)
	visible := append([]string{styleTitle(title)}, body[start:end]...)
	modal := lipgloss.NewStyle().
		Width(modalWidth-2).
		Height(modalHeight-2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colors.accent).
		Padding(1, 2).
		Render(strings.Join(visible, "\n"))
	return fitScreen(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal), m.width, m.height)
}

func (m Model) modalContent() (string, []string) {
	switch m.modal {
	case "checking":
		return "Comprobando " + m.pending.Source.Label(), []string{
			"Comprobando estado de " + m.pending.Source.Label() + "… " + []string{"◐", "◓", "◑", "◒"}[m.spinner],
			"Esc cancela",
		}
	case "confirm":
		label := m.service.Label(m.pending, m.pendingOp)
		body := "Se ejecutará " + label
		if m.pendingOp != domain.OpRefresh {
			body += " sobre " + m.pending.Name
		}
		body += "."
		lines := []string{"Comando: " + m.service.CommandLine(m.pending, m.pendingOp), "", body}
		if len(m.risk.Reasons) > 0 {
			lines = append(lines, "", styleDanger("Advertencias"))
			for _, reason := range m.risk.Reasons {
				lines = append(lines, styleDanger("• "+reason))
			}
		}
		if m.pendingOp == domain.OpRemove || m.pendingOp == domain.OpPurge {
			lines = append(lines, "", styleDanger("Esta operación modifica paquetes instalados."))
		}
		lines = append(lines, "", "Enter confirma · Esc cancela · PgUp/PgDn desplaza")
		return "Confirmar operación", lines
	case "confirmName":
		label := m.service.Label(m.pending, m.pendingOp)
		lines := []string{
			"Comando: " + m.service.CommandLine(m.pending, m.pendingOp),
			"",
			"Se ejecutará " + label + " sobre " + m.pending.Name + ".",
			"Escribe exactamente el nombre del paquete:",
			m.pending.Name,
			"",
			"› " + m.confirmText + "▏",
		}
		if m.confirmBad {
			lines = append(lines, styleDanger("El nombre no coincide; revisa el texto e inténtalo otra vez."))
		}
		for _, reason := range m.risk.Reasons {
			lines = append(lines, styleDanger("• "+reason))
		}
		lines = append(lines, "Enter confirma · Esc cancela · PgUp/PgDn desplaza")
		return "Confirmación requerida", lines
	case "blocked":
		lines := []string{"Esta operación está bloqueada por la política de paquetes críticos."}
		for _, reason := range m.risk.Reasons {
			lines = append(lines, styleDanger("• "+reason))
		}
		lines = append(lines, "Enter/Esc cierra")
		return "Operación bloqueada", lines
	case "error":
		return "No se pudo preparar la operación", []string{m.status, "Revisa el mensaje y vuelve a intentarlo.", "Enter/Esc cierra"}
	case "help":
		return "Ayuda", []string{
			"Navegación: Tab cambia lista/detalle · ↑/↓ o j/k mueve/desplaza",
			"PgUp/PgDn cambia de página en la lista y desplaza el detalle · Home/End inicio/fin · q o Ctrl+C salir",
			"Cabecera: la rail muestra contador y estado de APT, Snap y Flatpak",
			"Búsqueda: / abrir · Ctrl+U limpiar · Enter/Esc terminar",
			"Filtros: f abrir · Tab categoría · ↑/↓ valor · Enter aplicar · Esc cancelar · c limpiar",
			"Filtros disponibles: gestor, estado y metadatos propios de cada gestor",
			"Paquetes: u actualizar · d eliminar · p purgar o borrar datos · r refrescar metadatos",
			"Solo se listan paquetes ya instalados; no se pueden instalar nuevos",
			"Errores: Enter reintenta el detalle o el catálogo · Ctrl+R reintenta el catálogo",
			"Modales: Enter continuar/confirmar · Esc cancelar · PgUp/PgDn desplazar",
			"Cada operación muestra el comando y pide confirmación antes de ejecutarse.",
			"Essential/Protected se bloquean; las prioridades required/important requieren escribir el nombre.",
			"No se detectan eliminaciones indirectas causadas por dependencias.",
			"Enter/Esc cierra esta ayuda",
		}
	default:
		return "lazy-apt", []string{"Estado desconocido", "Esc cierra"}
	}
}

func (m Model) filterTabStrip(innerWidth int) string {
	tabs := m.filterTabsList()
	labels := make([]string, 0, len(tabs))
	for i, tab := range tabs {
		if i == m.filterTab {
			labels = append(labels, lipgloss.NewStyle().Foreground(colors.accent).Bold(true).Underline(true).Render(tab.label))
		} else {
			labels = append(labels, styleMuted(tab.label))
		}
	}
	return trimText(strings.Join(labels, "   "), innerWidth)
}

func (m Model) filterView() string {
	width := min(88, max(10, m.width-2))
	tab := m.currentFilterTab()
	height := min(max(7, m.height-2), max(8, len(tab.values)+12))
	if height > m.height {
		height = m.height
	}
	innerWidth := max(1, width-6)
	innerHeight := max(1, height-4)
	choices := tab.values
	visibleLimit := max(1, innerHeight-8)
	start := min(m.filterScroll, max(0, len(choices)-visibleLimit))
	end := min(len(choices), start+visibleLimit)

	labelWidth, countWidth := 0, 0
	for _, choice := range choices {
		labelWidth = max(labelWidth, lipgloss.Width(choice.label))
		if !choice.disabled {
			countWidth = max(countWidth, lipgloss.Width(countText(m.choiceCount(tab, choice))))
		}
	}
	active := m.tabValue(tab)

	rows := []string{m.filterTabStrip(innerWidth), styleMuted(strings.Repeat("─", min(innerWidth, 16))), ""}
	for i := start; i < end; i++ {
		choice := choices[i]
		cursor := "  "
		if i == m.filterCursor[m.filterTab] {
			cursor = "› "
		}
		check := "  "
		if choice.value == active {
			check = "✓ "
		}
		if choice.disabled {
			reason := valueOr(choice.reason, "no disponible")
			rows = append(rows, cursor+check+styleMuted(choice.label)+"  "+styleMuted("("+reason+")"))
			continue
		}
		count := countText(m.choiceCount(tab, choice))
		line := check + choice.label +
			strings.Repeat(" ", max(1, labelWidth-lipgloss.Width(choice.label)+2)) +
			strings.Repeat(" ", max(0, countWidth-lipgloss.Width(count))) + count
		if i == m.filterCursor[m.filterTab] {
			rows = append(rows, styleSelected(trimText(cursor+line, innerWidth)))
			continue
		}
		if choice.value == active {
			line = styleSuccess("✓ ") + strings.TrimPrefix(line, "✓ ")
		}
		rows = append(rows, cursor+line)
	}
	rows = append(rows, "", styleDanger("Limpiar todos los filtros"), "", "↑/↓ mover · Enter aplicar · Esc cancelar · c limpiar")
	for i := range rows {
		rows[i] = trimText(rows[i], innerWidth)
	}
	content := append([]string{styleTitle("Filtros · " + tab.label)}, rows...)
	if len(content) > innerHeight {
		content = content[:innerHeight]
	}
	modal := lipgloss.NewStyle().
		Width(width-2).
		Height(height-2).
		Border(lipgloss.RoundedBorder()).
		BorderForeground(colors.accent).
		Padding(1, 2).
		Render(strings.Join(content, "\n"))
	return fitScreen(lipgloss.Place(m.width, m.height, lipgloss.Center, lipgloss.Center, modal), m.width, m.height)
}

func (m Model) filterViewportRows() int {
	height := min(max(7, m.height-2), max(8, len(m.currentFilterTab().values)+12))
	if height > m.height {
		height = m.height
	}
	return max(1, height-12)
}

func (m Model) detailContentWidth() int {
	sizes := m.layout()
	return max(1, sizes.rightWidth-4)
}

func (m Model) listViewportRows() int { return max(1, m.layout().listHeight-5) }

func (m Model) detailViewportRows() int {
	pkg := m.detailPackage()
	identity := len(m.detailIdentityLines(pkg, m.detailContentWidth()))
	return max(1, m.layout().detailHeight-3-identity)
}

func (m Model) modalViewportRows() int {
	_, body := m.modalContent()
	width := min(100, max(10, m.width-2))
	innerWidth := max(1, width-6)
	wrapped := wrapStyledLines(body, innerWidth)
	height := min(max(5, m.height-2), max(7, len(wrapped)+5))
	if height > m.height {
		height = m.height
	}
	return max(1, height-5)
}

func (m Model) modalLines() []string {
	_, body := m.modalContent()
	width := min(100, max(10, m.width-2))
	return wrapStyledLines(body, max(1, width-6))
}

func (m Model) detailScrollPosition() string {
	lines := len(m.detailLines())
	visible := m.detailViewportRows()
	if lines <= visible {
		return ""
	}
	return fmt.Sprintf(" · %d–%d/%d", m.detailScroll+1, min(lines, m.detailScroll+visible), lines)
}

func renderPanel(title string, lines []string, width, height int, focused bool) string {
	innerWidth := max(1, width-4)
	innerHeight := max(1, height-2)
	rows := make([]string, 0, innerHeight)
	rows = append(rows, trimText(title, innerWidth))
	rows = append(rows, lines...)
	for i := range rows {
		rows[i] = trimText(rows[i], innerWidth)
	}
	if len(rows) > innerHeight {
		rows = rows[:innerHeight]
	}
	style := panelStyle(width, height, focused)
	return style.Render(strings.Join(rows, "\n"))
}

func (m Model) packageStatusText(pkg domain.Package) string {
	if pkg.Upgradable() {
		return styleState("↑ actualizable", false)
	}
	return styleState("● instalado", true)
}

func statusGlyph(pkg domain.Package) string {
	if pkg.Upgradable() {
		return "↑"
	}
	return "●"
}

func versionText(pkg domain.Package) string {
	if pkg.Upgradable() {
		return valueOr(pkg.InstalledVersion, "—") + " → " + valueOr(pkg.CandidateVersion, "—")
	}
	return valueOr(pkg.InstalledVersion, "—")
}

func wrapIndented(value string, width int, indent string) []string {
	wrapped := wrapText(value, max(1, width-lipgloss.Width(indent)))
	for i := range wrapped {
		wrapped[i] = indent + wrapped[i]
	}
	return wrapped
}

func alignLine(left, right string, width int) string {
	if lipgloss.Width(left)+lipgloss.Width(right)+1 > width {
		return trimText(left, width)
	}
	return left + strings.Repeat(" ", max(1, width-lipgloss.Width(left)-lipgloss.Width(right))) + right
}

func fitScreen(value string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	style := lipgloss.NewStyle().MaxWidth(width).MaxHeight(height)
	return style.Render(value)
}

func wrapStyledLines(lines []string, width int) []string {
	var result []string
	for _, line := range lines {
		if lipgloss.Width(line) <= width {
			result = append(result, line)
			continue
		}
		wrapped := lipgloss.NewStyle().Width(width).Render(line)
		result = append(result, strings.Split(strings.TrimRight(wrapped, " \n"), "\n")...)
	}
	return result
}

func countText(value int) string {
	text := fmt.Sprintf("%d", value)
	if value < 1000 {
		return text
	}
	var groups []string
	for len(text) > 3 {
		groups = append([]string{text[len(text)-3:]}, groups...)
		text = text[:len(text)-3]
	}
	groups = append([]string{text}, groups...)
	return strings.Join(groups, " ")
}

func valueOr(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func boolText(value bool) string {
	if value {
		return "sí"
	}
	return "no"
}
