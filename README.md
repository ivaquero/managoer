**Español** · [简体中文](README.zh-CN.md)

# mancha · Plataforma de gestión para granjas en El Salvador

mancha es una plataforma de producción y gestión agrícola pensada para la comunidad china en El Salvador. Lleva a digital el ciclo cerrado de gestión —demanda → plan → tarea → inspección → desempeño → revisión— para que cada decisión de gestión quede respaldada por datos, documentada y sujeta a revisión.

**Stack completo en Go**: interfaz de escritorio nativa con MyGo (sin WebView) · backend Gin · PostgreSQL · alertas en tiempo real mediante SSE.

## Problemas que resuelve

| Problema | Manifestación |
| --- | --- |
| Producción sin orden | Programación improvisada; productos que faltan y suministro insuficiente |
| Sin metas ni responsabilidades | Cada empleado actúa por su cuenta; el desempeño no alcanza las metas |
| Fallas de ejecución | Evasión de responsabilidades y demoras; se pierden oportunidades |
| Brecha de mentalidad y disciplina | El personal se esfuerza, pero rinde poco y no acata las normas |

El punto de dolor central es la ausencia de un ciclo cerrado de gestión: «planificación — responsabilidad — ejecución — inspección — incentivo — mejora». El software asume el trabajo administrativo, de registro y de seguimiento; la asignación de responsabilidades, el criterio agronómico en campo, la capacitación, la comunicación y las decisiones de desvinculación siguen siendo responsabilidad de los gestores.

```mermaid
flowchart LR
  A["Entrada de demanda<br/>ventas / procesamiento / restauración"] --> B["Plan rodante semanal<br/>stock de seguridad / alerta de desabastecimiento"]
  B --> C["Responsable asignado<br/>orden de tarea / suplente A-B"]
  C --> D["Registro de ejecución<br/>semillero→cosecha / fotos"]
  D --> E["Inspección y rectificación<br/>control diario y semanal / cierre con revisión"]
  E --> F["Panel de desempeño<br/>cumplimiento de suministro / retrasos / pérdidas"]
  F --> G["Revisión semanal<br/>rectificación de anomalías / evaluación de ensayos"]
  G --> B
```

Tres líneas de negocio: cultivo y cría (hojas verdes de primera y segunda tanda, solanáceas, cucurbitáceas, raíces, aromáticas, cultivos extensivos y ganadería), procesamiento (masas, productos estofados y otros semielaborados) y restauración (menús, costos, inspección sanitaria, compras y reservas).

**Límites**: sin microservicios, Kubernetes ni colas de mensajes; no es un ERP completo y por ahora no hay aplicación móvil. El software solo registra, resume y alerta; no decide automáticamente despidos ni sanciones.

## Objetivos y criterios de aceptación

- Suministro semanal de hojas verdes trazable y alerta temprana de riesgo de desabastecimiento; flujo «semillero→cosecha» digitalizado para cada variedad.
- Tareas asignadas a personas concretas, con plazo por día, inspección registrada y escalamiento de retrasos; el desempeño se calcula automáticamente a partir de los datos de negocio, sin llenado manual.
- Revisión semanal puntual, rectificación de anomalías y evaluación de ensayos trazables; base de datos unificada para inventario, ventas, procesamiento y capacitación.
- Indicadores de aceptación: tasa de cumplimiento del suministro semanal de hojas verdes y número de desabastecimientos; tasa de tareas a tiempo y tasa de retraso; tasa de registros de ejecución completados y tasa de cierre de rectificaciones a tiempo; tasa de pérdida, tasa de conformidad de calidad y tasa de éxito de ensayos; tiempo de registro en campo ≤ 3 minutos; tasa de revisiones semanales a tiempo.

## Módulos funcionales

| Módulo | Contenido | Estado |
| --- | --- | --- |
| M0 Base de plataforma | Usuarios / roles / permisos, parcelas, variedades, adjuntos, auditoría, configuración, SSE | Completado |
| M1 Demanda y consolidación | Resumen de demanda de ventas / procesamiento / restauración / otros; consolidación semanal | Completado |
| M2 Plan de producción | Plan rodante semanal, referencia de demanda y desvíos, stock de seguridad, alerta de desabastecimiento, instantáneas publicadas, cierre de revisión semanal | Completado |
| M3 Ejecución agrícola | Órdenes de tarea, registro semillero→cosecha, códigos de lote, carga de fotos, aviso de retrasos | Completado |
| M4 Inspección y rectificación | Listas de inspección, fotos de problemas, plazos de rectificación, cierre con revisión, escalamiento de anomalías | Completado |
| M5 Desempeño y panel | Tasa de cumplimiento de suministro, número de desabastecimientos, tasa de tareas a tiempo, tasa de pérdida, tasa de conformidad de calidad, tasa de éxito de ensayos y detalle por persona / parcela / variedad | Completado |
| M6 Inventario y compras | Lotes de insumos / productos agrícolas, movimientos de entrada y salida, saldos y pérdidas | Completado |
| M7 Ventas y distribución | Clientes, pedidos, entregas; la confirmación del pedido retroalimenta la demanda y la entrega descuenta inventario automáticamente | Completado |
| M8 Gestión de procesamiento | Lotes de procesamiento, consumo con salida automática de inventario, control de calidad, rendimiento y costo | Completado |
| M9 Conocimiento y capacitación | Documentos SOP y su publicación, sesiones de capacitación, asistencia y examen simple, estadísticas | Completado |
| M10 Personal y disciplina | Responsabilidades del puesto y suplentes A/B, traspasos de turno, amonestaciones escritas con cadena de evidencia, período de mejora (solo registro) | Completado |
| M11 Evaluación de ensayos | Lotes experimentales, rendimiento / costo / plagas / aceptación de mercado / valor de resiembra y conclusión | Completado |
| M12 Panel de informes | Informe semanal, informe mensual, exportación CSV, panel de dirección (agregación en tiempo real de solo lectura) | Completado |
| M13 Restauración y ocio | Menús y costos, menú diario, inspección sanitaria y rectificación, compras, reservas | Completado |
| Mejora operativa · Registro de auditoría | Consulta de registros de auditoría: filtros por operador / acción / entidad / rango de fechas / palabra clave, paginación, facetas de filtro y exportación CSV | Completado |
| Mejora operativa · Cuentas de usuario | Alta de cuentas, ajuste de rol y activación/desactivación con efecto inmediato, restablecimiento de contraseña por el administrador y cambio de contraseña propio para todos los roles | Completado |
| Empaquetado y aceptación del escritorio | `mygo.json` + `go tool mygo build`: instalador de Windows, paquete de aplicación de macOS, deb/rpm/install.sh de Linux; aceptación de 16 páginas en ventana real | Completado |

## Inicio rápido

Requisitos previos: Go 1.27+, PostgreSQL (conexión por defecto a 127.0.0.1:5432, usuario `postgres`, autenticación trust).

```bash
# 1) Iniciar PostgreSQL; el repositorio incluye un clúster local de desarrollo en .dev/pgdata
pg_ctl -D .dev/pgdata -l .dev/pg.log start

# 2) Iniciar el backend (por defecto :8080; crea la base mancha, ejecuta migraciones y siembra datos)
go run ./cmd/server

# 3) En otra terminal, iniciar el escritorio (UI nativa MyGo)
go run ./cmd/desktop
```

> Nota para desarrollo local: en Windows, PostgreSQL 19 puede sufrir ocasionalmente un fallo del worker de autovacuum (código de salida 5). Añade `autovacuum = off` a `.dev/pgdata/postgresql.conf`.

Cuentas de demostración (creadas por la semilla; contraseña inicial `mancha123`):

| Usuario | Nombre | Rol | Permisos principales |
| --- | --- | --- | --- |
| boss | Chen, jefe de granja | Jefe de granja / propietario | Todos los permisos |
| supervisor | Lin, supervisor | Supervisor de producción | Gestión de demanda, plan, tareas, ejecución, inspección y rectificación, módulos P1 y panel |
| worker | A Ming | Responsable de zona | Ver demanda / plan / tareas / panel; ejecutar sus propias tareas, registrar avances y subir fotos; ver capacitación |
| inspector | Xiao Zhou | Inspector | Ver plan / tareas / ejecución; registrar inspecciones y rectificaciones, cerrar con revisión; ver capacitación |
| processor | Maestro He | Procesamiento / restauración | Gestión de demanda, lotes de procesamiento y consumo, control de calidad, gestión de capacitación |
| sales | Su Xiaoli | Ventas | Gestión de demanda, clientes / pedidos / entregas, inventario y capacitación en solo lectura |
| employee | Xiao Li | Empleado | Solo ver sus propias tareas y registros de ejecución; puede registrar su propia ejecución |
| warehouse (rol) | — | Almacén | Ver inventario y gestionar entradas y salidas; ventas y capacitación en solo lectura (sin cuenta de demostración) |

## Variables de entorno

| Variable | Valor por defecto | Descripción |
| --- | --- | --- |
| `MANCHA_ADDR` | `:8080` | Dirección de escucha del backend |
| `MANCHA_DATABASE_URL` | `postgres://postgres@127.0.0.1:5432/mancha?sslmode=disable` | DSN de PostgreSQL; la base se crea automáticamente si no existe (comodidad en desarrollo) |
| `MANCHA_JWT_SECRET` | `mancha-dev-secret-change-me` | Clave de firma JWT; **obligatorio cambiarla en producción** |
| `MANCHA_TOKEN_TTL_HOURS` | `12` | Vigencia del token (horas) |
| `MANCHA_UPLOAD_DIR` | `./uploads` | Directorio local de imágenes (acceso estático en `GET /uploads/...`) |
| `MANCHA_API` | `http://127.0.0.1:8080` | Dirección del backend que utiliza el escritorio |

## Estructura del proyecto

```text
mancha/
├─ cmd/
│  ├─ server/          # Backend Gin (monolito modular)
│  └─ desktop/         # Escritorio nativo MyGo (login + páginas de negocio + cliente REST/SSE)
├─ internal/
│  ├─ platform/        # M0: configuración, migraciones, usuarios/JWT/RBAC, idempotencia, auditoría, semillas, SSE
│  ├─ demand/          # M1 Demanda y consolidación semanal
│  ├─ plan/            # M2 Plan rodante semanal, instantáneas publicadas, revisión semanal
│  ├─ task/            # M3 Tareas y registros de ejecución
│  ├─ upload/          # M3 Carga de imágenes
│  ├─ inspection/      # M4 Inspección y rectificación
│  ├─ performance/     # M5 Panel de desempeño y detalle
│  ├─ inventory/       # M6 Inventario y compras
│  ├─ sales/           # M7 Ventas y distribución
│  ├─ processing/      # M8 Gestión de procesamiento
│  ├─ training/        # M9 Conocimiento y capacitación
│  ├─ people/          # M10 Personal y disciplina
│  ├─ trial/           # M11 Evaluación de ensayos
│  ├─ report/          # M12 Panel de informes
│  └─ dining/          # M13 Restauración y ocio (menús, costos, higiene, compras, reservas)
│     (platform/audit.go: consulta del registro de auditoría, filtros / facetas / CSV)
│     (platform/users.go: alta, activación/desactivación, rol y contraseñas de cuentas)
├─ pkg/                # dto / errs / validate / sse
├─ migrations/         # Migraciones de PostgreSQL (embed, se ejecutan por orden de nombre)
├─ scripts/smoke.sh    # Prueba de humo de extremo a extremo
├─ deploy/             # Ejemplo de variables de entorno, script de respaldo
├─ docs/               # Documento de diseño design.md; informes de lote y capturas (artefactos locales, no versionados)
├─ README.md           # Documento principal (español, este archivo)
├─ README.zh-CN.md     # Documento en chino
└─ .dev/pgdata         # Directorio de datos de PostgreSQL para desarrollo local (no versionado)
```

## Pruebas y verificación

```bash
go vet ./...
go test ./...                                           # Pruebas unitarias + de vistas + instantáneas sin ventana
MANCHA_PASS=mancha123 bash scripts/smoke.sh            # Prueba de humo E2E (requiere el backend en marcha)
go test ./cmd/desktop -run AgainstServer -v -count=1    # Pruebas de contrato escritorio ↔ backend real
go test ./cmd/desktop -run TestSnapshots                # Regenera docs/snapshots/*.png
GOOS=darwin GOARCH=arm64 go build -o /tmp/mancha-desktop ./cmd/desktop   # Verificación de compilación cruzada
```

## Documentación

- Diseño de software (arquitectura, selección tecnológica, modelo de datos, API, permisos, despliegue e hitos): `docs/design.md`
- Informes de implementación por lote y capturas del escritorio: `docs/` (artefactos locales, no versionados)
- Hoja de ruta: M0–M13, la consulta de auditoría, la gestión de cuentas y el empaquetado del escritorio completados; próximos pasos (móvil, firma y actualizaciones automáticas, mejoras operativas) a definir

## Empaquetado y aceptación del escritorio

El empaquetado se define en `mygo.json` (raíz: `main: ./cmd/desktop`, `out: build`, icono `resources/icon.png`); la CLI de MyGo está fijada como herramienta de Go en `go.mod`:

```sh
go tool mygo doctor                                  # comprueba Go / NSIS / signtool
go tool mygo vet                                     # go vet + comprobaciones del modelo de UI nativa
go tool mygo build -platform windows/amd64           # Mancha.exe + mancha-setup-0.1.0-amd64.exe
go tool mygo build -platform darwin/universal,linux/amd64
```

- Windows: el instalador instala en `%LOCALAPPDATA%\Programs\Mancha` sin permisos de administrador; `/S` instala en silencio; se desinstala desde «Configuración > Aplicaciones» o con `Uninstall.exe`.
- macOS: desde Windows/Linux solo se genera `build/darwin-universal/Mancha.app` sin firmar; el `.dmg`, la firma Developer ID y la notarización requieren macOS.
- Linux: `build/linux-amd64/` incluye el ejecutable, `.deb`, `.rpm`, `PKGBUILD`, `install.sh` y el archivo tar.
- Los artefactos no están firmados: Windows mostrará el aviso de SmartScreen; antes de distribuir, configure `windows.certificate` o `signCommand` en `mygo.json` (en macOS, `macos.signingIdentity` y `macos.notarize`).
- Aceptación en ventana real: inicie PostgreSQL y el backend, ejecute `Mancha.exe`, entre con una cuenta de demostración y recorra las 16 páginas de «Ciclo de gestión / Ampliación P1 / Soporte P2 / Mejora operativa», el estado SSE y el envío de formularios; capturas reales en `docs/snapshots/real-*.png`.
