# lazy-apt

TUI para consultar y gestionar los paquetes **ya instalados** en APT, Snap y Flatpak, al estilo de lazydocker o lazygit. No busca catálogos remotos ni instala paquetes nuevos: lista, detalla, actualiza, elimina y purga o borra datos de lo que ya está en el sistema.

Está escrita en Go con Bubble Tea y Lip Gloss, y ejecuta los gestores como procesos externos sobre un pseudo-terminal.

## Requisitos

- Go 1.24 o posterior para compilar.
- `sudo` para las operaciones que modifican el sistema.
- Cada gestor es opcional: si `apt`, `snap` o `flatpak` no están instalados, la aplicación sigue funcionando con los demás y lo indica en la cabecera y en el filtro de gestor.
- APT usa `dpkg-query`, `apt-cache` y `apt-get`; `fuser` es opcional para detectar bloqueos.

La aplicación puede usarse en modo de solo lectura sin privilegios.

## Ejecutar

```sh
go run ./cmd/lazy-apt
```

Para compilar un binario local:

```sh
go build -o lazy-apt ./cmd/lazy-apt
./lazy-apt
```

## Uso

La vista principal muestra el catálogo paginado a la izquierda y el detalle del paquete seleccionado a la derecha. La cabecera resume total y actualizables, sin repetir que todo está instalado. Bajo ella, la rail de gestores muestra el contador y el estado real de APT, Snap y Flatpak (`●` disponible, `⚠` con avisos, `×` no disponible); si no hay ancho o altura suficiente, la disponibilidad se pliega en la cabecera y en el pie.

Cada fila identifica el gestor en una columna fija con su color propio, el glifo de estado a la izquierda y la versión a la derecha, con el salto a la candidata cuando hay actualización.

El catálogo se carga en segundo plano y agrega APT, Snap y Flatpak. Si un gestor falla al listar, se muestra un aviso y el resto sigue disponible.

### Teclas

| Tecla | Acción |
|---|---|
| `/` | Buscar por nombre o descripción corta |
| `Ctrl+U` | Limpiar búsqueda |
| `f` | Abrir filtros (borrador; `Enter` aplica) |
| `Tab` | Alternar foco entre lista y detalle |
| `↑` / `↓` o `k` / `j` | Navegar por la lista o desplazar el detalle |
| `PgUp` / `PgDn` | Cambiar de página en la lista o desplazar el detalle, según el foco |
| `Home` / `End` | Ir al inicio o al final del panel enfocado |
| `u` | Actualizar el paquete |
| `d` | Eliminar |
| `p` | Purgar o borrar datos |
| `r` | Refrescar metadatos del gestor |
| `?` / `h` | Mostrar ayuda |
| `q` / `Ctrl+C` | Salir |

En los filtros, `Tab` cambia de categoría, las flechas mueven la selección, `Enter` aplica y `Esc` descarta; `c` limpia todos los filtros. La tira superior muestra las categorías visibles (gestor, estado y los metadatos propios de cada gestor: sección y prioridad en APT; canal, revisión y editor en Snap; remoto, rama y runtime en Flatpak). El valor activo se marca con `✓` y los gestores no disponibles aparecen deshabilitados con el motivo.

La lista se pagina con un tamaño fijo y muestra `Página 1/12 · 1–25 de 113`. La búsqueda y los filtros reinician la página. Los estados vacíos distinguen un catálogo sin paquetes de unos filtros que ocultan todo.

### Operaciones

| Operación | APT | Snap | Flatpak |
|---|---|---|---|
| Actualizar | `apt-get install --only-upgrade` | `snap refresh` | `flatpak update --system` |
| Eliminar | `apt-get remove` | `snap remove` | `flatpak uninstall --system` |
| Purgar / borrar datos | `apt-get purge` | `snap remove --purge` | `flatpak uninstall --system --delete-data` |
| Refrescar metadatos | `apt-get update` | No disponible | `flatpak update --system --appstream` |

La interfaz usa la etiqueta adecuada en cada gestor: «purgar» en APT, «eliminar sin snapshot» y «eliminar (con snapshot)» en Snap, y «desinstalar y borrar datos» en Flatpak. No existe la operación de instalar.

Antes de ejecutar, la TUI comprueba que el gestor no tenga otra operación en curso y muestra el comando exacto. Cada operación se confirma en la interfaz.

### Ventana de operación

Las operaciones no suspenden la TUI. Se ejecutan en una vista dedicada con cuatro zonas: comando completo (con wrap, nunca truncado), fase y barra de progreso determinada de 32 celdas o indeterminada, log con gutter `│` y cabecera `Salida · siguiendo`/`Salida · en pausa`, y un banner final de resultado (`✓ Completado · código 0 · duración` o `✗ Falló · código N · duración`).

El proceso corre sobre un PTY, de modo que `sudo` puede pedir contraseña y APT puede abrir preguntas interactivas. Las teclas se envían al proceso; `PgUp`/`PgDn` y las flechas desplazan el log. `Ctrl+C` solo cancela antes de que el gestor empiece a modificar paquetes. El log se limita en memoria.

### Seguridad y riesgo

- **APT**: `Essential` o `Protected` bloquean la operación. Las prioridades `required` e `important` piden escribir el nombre del paquete.
- **Snap**: los snaps base o del sistema (`snapd`, `core*`, `bare`, entornos gráficos) se bloquean. El confinamiento clásico y la eliminación sin snapshot advierten.
- **Flatpak**: los runtimes compartidos, las aplicaciones en ejecución y el borrado de datos advierten.
- Los avisos de riesgo aparecen también en el detalle.

## Limitaciones

- Solo se listan paquetes instalados; no hay búsqueda remota ni instalación.
- Flatpak se limita a instalaciones de sistema.
- Snap no ofrece un refresco de metadatos separado de la actualización, así que `r` no está disponible para Snap.
- El detalle de Snap usa `snap info` bajo demanda; si requiere red o falla, se muestran los metadatos locales.
- La detección de actualizaciones de Flatpak usa `flatpak remote-ls --updates` de forma best-effort.
- No se detectan eliminaciones indirectas causadas por dependencias ni se actualizan todos los paquetes a la vez.
- Cuando el gestor no ofrece un porcentaje fiable, la barra es indeterminada y se muestra la fase.

## Desarrollo

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
go test -run '^$' -bench . ./internal/service
```

Los tests usan salidas de ejemplo de APT, Snap y Flatpak; no modifican paquetes del sistema.
