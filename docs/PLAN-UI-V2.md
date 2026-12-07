# lazy-apt — Plan de UI/UX, segunda iteración

Estado: propuesta pendiente de aprobación
Ámbito: pulido visual y de interacción sobre la base multi-gestor ya implementada
Referencia funcional: `docs/spec.txt`
Última revisión: 2026-12-07

---

## 1. Punto de partida

La primera iteración ya dejó implementado:

- layout de cabecera, paneles, foco y footer contextual;
- búsqueda visible, filtros en borrador y modales;
- paginación explícita con página actual y total;
- modelo común para APT, Snap y Flatpak;
- catálogo de solo instalados y ventana de operación con PTY;
- detalle con fallback de descripción y avisos de riesgo.

Este plan no repite esa funcionalidad. Trabaja sobre tres problemas de lectura que
quedaron abiertos:

1. **La fuente del paquete no se escanea.** `apt`, `snap` y `flat` aparecen como
   texto atenuado más, sin una columna estable ni identidad visual.
2. **La disponibilidad de los gestores se pierde.** El aviso de gestor ausente
   solo se muestra a partir de 120 columnas y compite con el resto de la cabecera.
3. **Los estados finales no tienen peso.** El resultado de una operación vive en
   el footer como una línea más; el riesgo y los errores del detalle se confunden
   con los metadatos.

Además, la paginación se anuncia solo en el título y el footer no distingue entre
"PgUp/PgDn cambia de página" y "PgUp/PgDn desplaza el detalle".

---

## 2. Concepto

**Consola de inventario.** La aplicación no es una tienda ni un instalador: es el
inventario del sistema con capacidad de actuar. La interfaz debe leerse como un
manifiesto técnico, no como un dashboard.

La estructura actual ya es la correcta:

```text
estado del sistema → inventario → registro → transacción
     cabecera          lista        detalle      operación
```

El único elemento con carácter propio será la **rail de gestores** bajo la
cabecera. El resto se mantiene disciplinado: sin gradientes, sin dobles bordes,
sin iconos decorativos ni animaciones fuera de los spinners.

---

## 3. Sistema visual

### 3.1 Color

Se conserva la paleta adaptativa claro/oscuro y la dirección "Lazygit clásico",
añadiendo un color por gestor.

| Rol | Oscuro | Claro |
|---|---|---|
| Texto principal | `#E6EDF3` | `#1F2328` |
| Texto secundario | `#8B949E` | `#57606A` |
| Borde | `#30363D` | `#D0D7DE` |
| Selección (fondo) | `#1F3A5F` | `#CFE8FF` |
| Acento / APT | `#58A6FF` | `#0969DA` |
| Snap | `#E3873B` | `#B35900` |
| Flatpak | `#39C5B0` | `#0F766E` |
| Éxito | `#3FB950` | `#1A7F37` |
| Aviso | `#D29922` | `#9A6700` |
| Peligro | `#F85149` | `#CF222E` |

Reglas:

- El color del gestor aparece **solo** en la rail, en la etiqueta de fuente de la
  lista y en la etiqueta del título del detalle. Nunca en toda la fila.
- El estado siempre lleva glifo además de color: `●` instalado, `↑` actualizable,
  `×` no disponible, `⚠` riesgo, `✓` éxito, `✗` error, `◐` progreso indeterminado,
  `▌` selección.
- Ningún significado depende solo del color.

### 3.2 Tipografía

Una sola familia monoespaciada, con tres roles:

- títulos de panel y secciones: negrita, acento, sentence case;
- cuerpo: texto normal;
- metadatos, ayudas y etiquetas: atenuado.

Sin versalitas decorativas. Las etiquetas del detalle mantienen ancho fijo y los
números se alinean a la derecha con separador de miles.

### 3.3 Principios

- La estructura es la información: bordes y columnas existen para separar datos,
  no para decorar.
- Una sola cosa llamativa: la rail de gestores.
- Menos adornos, más contraste entre lo accionable, lo informativo y lo crítico.
- Cada tecla hace una sola cosa según el foco, y el footer lo dice.

---

## 4. Cambios P0

Impacto alto, superficie de cambio acotada.

### 4.1 Rail de gestores

Una fila bajo la cabecera con el estado real de cada gestor:

```text
 lazy-apt                                    1 113 paquetes · 15 actualizables
 apt 1 842 ●      snap 12 ●      flatpak × no disponible
```

- Muestra contador por gestor (`snapshot.Index.SourceCount`).
- Gestor disponible: etiqueta coloreada, contador y `●`.
- Gestor con error de carga: etiqueta, `⚠` y "con avisos".
- Gestor ausente: etiqueta atenuada, `×` y "no disponible" en tono de aviso.
- La rail se muestra cuando `height >= 18` y `width >= 72`; si no, la
  disponibilidad se pliega en la cabecera y en el footer, sin desaparecer.
- Si todos los gestores fallan, la rail no se muestra y el estado vacío explica
  el motivo y la tecla de reintento.

Implementación prevista:

- `theme.go`: colores por `domain.Source` y estilos de rail.
- `view.go`: `managerRail()` y ajuste de `layout()` para una fila de cabecera
  condicional; hoy `headerRows` está fijado a 1.
- Reutiliza `sourceState()` y `snapshot.Index.SourceCount()`; no hace falta
  ampliar `Snapshot`.

### 4.2 Cabecera sin contador redundante

Todo lo listado está instalado, así que "instalados" no aporta junto al total.

```text
Antes:  1 113 paquetes · 1 098 instalados · 15 actualizables
Después: 1 113 paquetes · 15 actualizables
```

En anchos estrechos: `1 113 pkg · 15 ↑`.

### 4.3 Lista con fuente escaneable

Columna fija para la fuente, nombre a la izquierda y versión a la derecha:

```text
╭ Página 1/45 · 1–25 de 1 113 ──────────────╮
│ / buscar…                                 │
│ gestor: apt · estado: actualizable   f →  │
│ ▌● apt   neovim          0.9.5 → 0.10.0   │
│  ● apt   nginx           1.24.0-1         │
│  ↑ snap  core22          20240501 → …     │
│  ● flat  org.gimp.GIMP   2.10.38          │
╰───────────────────────────────────────────╯
```

- Etiqueta de fuente de ancho fijo (4–5 caracteres) y color de gestor.
- El glifo de estado queda a la izquierda, separado de la fuente.
- El título añade el rango visible: `Página 1/45 · 1–25 de 1 113`.
- Al cambiar foco, el footer indica qué hace `PgUp/PgDn`:
  - lista: `PgUp/PgDn página`;
  - detalle: `PgUp/PgDn desplaza`.
- No se añade barra de pager: título y footer bastan y no roban una fila.

Implementación prevista: `view.go` (`listView`, `packageRow`, `keyHints`) y
`displayWidth` fijo para la etiqueta de fuente.

### 4.4 Resultado de operación con peso propio

La ventana de operación pasa de una lista plana de etiquetas a cuatro zonas:
comando, progreso, log y resultado.

```text
╭ apt · eliminar · neovim ───────────────────────────────────────────╮
│ Comando  sudo apt-get remove neovim                                 │
│ Fase     Calculando dependencias                        00:04       │
│ [████████████░░░░░░░░░░░░░░░░░░] 42 %                              │
│                                                                    │
│ Salida · siguiendo                                                 │
│ │ Leyendo lista de paquetes…                                      │
│ │ Se eliminarán los siguientes paquetes: neovim                    │
│ │ …                                                                │
│                                                                    │
│ ✓ Completado · código 0 · 6,3 s                   Enter vuelve     │
╰────────────────────────────────────────────────────────────────────╯
```

- El comando se muestra completo, con wrap; nunca truncado.
- Barra determinada de 32 celdas con porcentaje; indeterminada con fase visible.
- Log con gutter `│` y cabecera `Salida · siguiendo`; al desplazarse,
  `Salida · en pausa`.
- Resultado como banner final:
  - éxito: verde, `✓ Completado · código 0 · duración`;
  - error: rojo, `✗ Falló · código N · duración` más una línea de qué hacer.
- Aviso de cancelación y "ya no se puede cancelar" como bloque distinto.

En caso de error:

```text
│ ✗ Falló · código 100 · 3,1 s                                       │
│   Revisa la salida; el paquete puede seguir instalado.  Enter vuelve│
```

Implementación prevista: `operation.go` (`operationInfoLines`,
`operationFooterLines`, `operationView`) y `theme.go` para el banner. No cambia
la máquina de estados ni el contrato de eventos.

---

## 5. Cambios P1

### 5.1 Detalle con identidad fija

Hoy el scroll arrastra el nombre y el gestor fuera de pantalla. Se separa en dos
zonas: identidad fija y cuerpo desplazable.

```text
╭ neovim · apt · actualizable ───────────────╮
│ Instalada 0.9.5-1     Candidata 0.10.0-1   │
│ Tamaño 4,2 MB                              │
│ ⚠ Requiere confirmación reforzada          │
│ ─────────────────────────────────────────  │
│ Metadatos                                  │
│ Sección   editors                          │
│ Prioridad optional                         │
│                                            │
│ Descripción                                │
│ …                                          │
╰────────────────────────────────────────────╯
```

- Nombre, gestor, estado y delta de versión siempre visibles.
- Solo el cuerpo hace scroll; el indicador de posición se mantiene.
- Riesgo en bloque destacado antes de los metadatos.
- Error de detalle en bloque propio con acción (`Enter reintenta`).
- Se omiten filas vacías: "Candidata —" solo aparece si hay actualización.

Implementación prevista: `view.go` (`detailView`, `detailLinesFor`) con un
encabezado fijo y un cuerpo desplazable; `detailViewportRows` se ajusta al nuevo
encabezado.

### 5.2 Filtros con categorías visibles

```text
╭ Filtros ─────────────────────────────────╮
│ Gestor   Estado   Sección   Prioridad    │
│ ──────                                   │
│ › Todos                       1 113      │
│   apt                         1 096      │
│   snap                           12      │
│   flatpak                        34      │
│   flatpak (no disponible)                │
╰──────────────────────────────────────────╯
```

- Tira de categorías visible en lugar de solo "Tab cambia categoría".
- Valor activo marcado con `✓`.
- Valor deshabilitado con motivo, no un genérico "(no disponible)".
- Contadores ya existentes (`choiceCount`) alineados a la derecha.

Implementación prevista: `view.go` (`filterView`) y estilos en `theme.go`.

### 5.3 Estados vacíos y copy

| Situación | Texto propuesto |
|---|---|
| Sin filtros | `Todos los paquetes · f filtrar` |
| Filtros que ocultan todo | `Ningún paquete coincide · f limpia los filtros` |
| Catálogo vacío | `No hay paquetes instalados en los gestores disponibles` |
| Ningún gestor | `Ningún gestor disponible · Enter o Ctrl+R reintenta` |
| Detalle sin descripción | `Sin descripción disponible` (ya existe) |

Implementación prevista: `view.go` (`listView`, `searchLine`, `filterChipLine`).

---

## 6. Cambios P2 (opcionales)

- Atajos `1`–`4` desde la lista para filtrar por APT, Snap, Flatpak y todos.
  Solo si se aprueba que la rail sea también accionable; requiere actualizar
  ayuda, README y tests de teclado.
- Separadores sutiles por gestor cuando la lista esté ordenada por nombre y la
  rail esté oculta. Se descarta si añade ruido.

---

## 7. Reglas responsive

| Ancho / alto | Comportamiento |
|---|---|
| `height < 15` | Vista compacta actual; solo paquete seleccionado y estado |
| `width < 80` | Paneles apilados; rail visible solo si hay altura |
| `80–119` | Paneles laterales; cabecera abreviada; rail completa |
| `>= 120` | Cabecera completa y rail completa |
| `width < 72` o `height < 18` | Rail plegada; disponibilidad en cabecera y footer |

La pérdida de información por ancho nunca debe incluir la disponibilidad de un
gestor.

---

## 8. Accesibilidad

- Ningún estado se comunica solo con color: siempre glifo o texto.
- El foco de panel se mantiene visible por borde y peso del título.
- Contrastes revisados en tema claro y oscuro.
- El footer cambia según el foco para que las teclas ambiguas
  (`PgUp/PgDn`, `Enter`) tengan un significado explícito.
- Los modales conservan `Esc` como salida y `Enter` como acción principal.

---

## 9. Fuera de alcance

- Nuevas operaciones o gestores.
- Búsqueda remota o listado de disponibles.
- Animaciones fuera de spinners y aparición del resultado.
- Temas configurables por el usuario.
- Ratón.
- Cambios en el contrato de eventos de operación o en las reglas de riesgo.

---

## 10. Criterios de aceptación

1. La rail muestra contador y estado de APT, Snap y Flatpak, incluidos los
   gestores ausentes, en todos los anchos soportados.
2. La cabecera no muestra el contador redundante de "instalados".
3. Cada fila identifica el gestor en una columna estable y con su color.
4. El título de la lista muestra página, rango visible y total.
5. El footer explica `PgUp/PgDn` según el foco.
6. La operación muestra comando completo, progreso, log y resultado final
   diferenciado por éxito o error.
7. El detalle mantiene nombre, gestor y estado visibles al desplazarse.
8. Riesgo y error del detalle aparecen como bloques, no como metadatos.
9. Los filtros muestran categorías visibles, valor activo y motivo de
   indisponibilidad.
10. Los estados vacíos distinguen catálogo vacío de filtros sin resultados.
11. `go test ./...`, `go vet ./...` y `gofmt -l cmd internal` pasan.
12. Los tests de layout y modales se actualizan para los nuevos textos y alturas.

---

## 11. Verificación

```sh
gofmt -w cmd internal
go test ./...
go vet ./...
```

Verificación manual:

- arranque con los tres gestores disponibles;
- arranque con Snap o Flatpak ausente;
- terminal de 60, 79, 80, 119 y 120 columnas;
- altura menor de 15 y redimensionado en caliente;
- búsqueda, filtros y paginación;
- detalle largo con scroll y riesgo;
- operación correcta, operación fallida y cancelación antes de modificar;
- confirmación normal y confirmación escribiendo el nombre.

No se ejecutarán operaciones destructivas reales durante la verificación.

---

## 12. Orden de trabajo sugerido

1. Tokens de color por gestor y rail de gestores.
2. Cabecera, título de lista, columna de fuente y footer contextual.
3. Banner de resultado y comando con wrap en la operación.
4. Detalle con identidad fija y bloques de riesgo/error.
5. Filtros con categorías visibles y estados vacíos.
6. Tests de layout, textos y flujo; actualización de README y ayuda.

Cada paso debe dejar `go test ./...` y `go vet ./...` en verde.

---

## 13. Decisiones pendientes

1. Confirmar la rail de gestores como elemento distintivo y los tres colores
   por gestor (APT azul, Snap naranja, Flatpak verde azulado).
2. Confirmar que la paginación se queda en título + footer, sin fila de pager.
3. Decidir si se incluye el atajo opcional `1`–`4` para filtrar por gestor.
