# lazy-apt

TUI para consultar y gestionar paquetes de APT en Debian y Ubuntu. Está escrita en Go con Bubble Tea y Lip Gloss; ejecuta APT y dpkg como procesos externos.

## Requisitos

- Go 1.24 o posterior para compilar.
- `apt`, `apt-cache`, `apt-get`, `dpkg-query` y `sudo` para las operaciones.
- `fuser` es opcional; si no está disponible, APT detectará por sí mismo los bloqueos.

La aplicación puede usarse en modo de solo lectura sin privilegios. Las operaciones que requieren permisos elevan a `sudo` en el terminal real.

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

La vista principal muestra el catálogo a la izquierda y los detalles del paquete seleccionado a la derecha. El catálogo se carga en segundo plano; los datos disponibles se muestran de inmediato y la descripción completa se completa al seleccionar el paquete. La interfaz usa paneles redondeados, colores que se adaptan al tema del terminal y se apila en terminales de menos de 80 columnas.

| Tecla | Acción |
|---|---|
| `/` | Buscar por nombre o descripción corta |
| `Ctrl+U` | Limpiar búsqueda mientras se busca |
| `f` | Abrir filtros de estado, sección y prioridad |
| `Tab` | Alternar foco entre lista y detalle |
| `↑` / `↓` o `k` / `j` | Navegar por la lista o desplazar el detalle enfocado |
| `PgUp` / `PgDn` | Avanzar una página en el panel enfocado |
| `Home` / `End` | Ir al inicio o al final del panel enfocado |
| `i` | Instalar |
| `u` | Actualizar el paquete seleccionado |
| `d` | Eliminar |
| `p` | Purgar paquete y configuración |
| `r` | Refrescar índices de APT |
| `?` / `h` | Mostrar ayuda |
| `q` / `Ctrl+C` | Salir |

En los filtros, `Tab` cambia de categoría, las flechas mueven la selección, `Enter` aplica y `Esc` descarta; `c` limpia los filtros. Si falla la carga del catálogo, `Enter` o `Ctrl+R` la reintenta; si falla el detalle, selecciónalo y pulsa `Enter`.

Antes de cada operación, la TUI comprueba que APT/dpkg no esté ocupado y muestra el comando que ejecutará. Las operaciones sobre paquetes bloquean los marcados `Essential` o `Protected`; las prioridades `required` e `important` requieren escribir el nombre para confirmar. La actualización de índices pide confirmación normal. No se detectan eliminaciones indirectas de paquetes causadas por cambios de dependencias.

## Desarrollo

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
```

Los tests usan salidas de ejemplo de APT/dpkg; no modifican paquetes del sistema.
# lazy-apt
