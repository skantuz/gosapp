# Gosapp

**Cliente nativo de WhatsApp en Go** ([`github.com/skantuz/gosapp`](https://github.com/skantuz/gosapp)), rápido, ligero y sin motor de navegador, construido con:

- **[Gio (`gioui.org`)](https://gioui.org)** — Interfaz nativa *immediate-mode* acelerada por GPU, con iconos vectoriales y sin motor de navegador.
- **[`whatsmeow`](https://github.com/tulir/whatsmeow)** — Protocolo multidispositivo de WhatsApp Web en Go puro.
- **[`modernc.org/sqlite`](https://pkg.go.dev/modernc.org/sqlite)** — Archivo local SQLite sin CGO para mensajes, chats, contactos, reacciones y protobuf crudo.

## Características

- **Vinculación nativa**: Código QR en pantalla y vinculación mediante código de 8 caracteres por número de teléfono.
- **Multi-cuenta aislada**: Vincula varios números en la misma ventana con almacenamiento completamente separado por cuenta (`state/accounts/<id>/` y `cache/accounts/<id>/`).
- **Archivo local persistente (SQLite)**:
  - Escrituras por lotes (*batching*) durante la sincronización de historial.
  - Conserva los bytes protobuf crudos para descargar adjuntos de forma diferida.
  - Barreras de borrado local (*deletion barriers*) para evitar que una resincronización restaure mensajes eliminados.
  - Búsqueda de chats y mensajes.
  - Exportación de historial a texto plano (`.txt`) o archivo `.zip` incluyendo adjuntos descargados.
- **Mensajería completa**: Texto con formato WhatsApp (`*negrita*`, `_cursiva_`, `~tachado~`, `` `código` ``, bloques de código y enlaces), respuestas citadas, reacciones rápidas, edición, mensajes destacados, borrado local y para todos, envío y descarga de imágenes/archivos, confirmaciones de lectura e indicador de *escribiendo...*.
- **Temas integrados**: `dark` (Gosapp), `light`, `nord`, `gruvbox` y `rosepine`.
- **Modo `--demo`**: Permite probar toda la interfaz con dos cuentas (una conectada con conversaciones, imagen de ejemplo y respuestas simuladas; y otra mostrando la pantalla QR/código) sin vincular una cuenta real.

## Arquitectura

```text
cmd/gosapp/             Punto de entrada CLI y bucle de ventana Gio
internal/
├── model/              Tipos de dominio propios + parser de formato WhatsApp (las vistas nunca tocan protobufs)
├── paths/              Aislamiento de rutas XDG/OS por cuenta (accounts/<id>/)
├── settings/           Persistencia atómica de preferencias y lista de cuentas
├── archive/            Almacén SQLite local, búsqueda y exportación TXT/ZIP
├── backend/            Puente Command/Event + worker whatsmeow + clasificador protobuf + modo --demo
├── theme/              Paletas de color y tipografía
└── ui/                 Interfaz Gio (iconos vectoriales, rail, login QR/teléfono, chats, conversación, compositor y modales)
```

## Requisitos de compilación

### Linux (Ubuntu / Debian / Pop!_OS)

Gio requiere los encabezados de desarrollo de Wayland/X11/EGL para compilar el binario nativo en Linux:

```sh
make install-linux-deps
```

### macOS y Windows

Solo necesitas Go 1.24+ (en Windows Gio compila en Go puro con `CGO_ENABLED=0`).

## Uso

```sh
# Probar sin vincular WhatsApp (modo demo interactivo)
go run ./cmd/gosapp --demo

# Ejecutar en modo normal (vinculación con WhatsApp)
go run ./cmd/gosapp

# Opciones disponibles
./gosapp --theme nord --data-dir ./datos-locales
```

## Tests

```sh
go test -race ./...
```

## Aviso

Gosapp es un cliente no oficial y no está afiliado con WhatsApp ni Meta. Todo el tráfico y almacenamiento permanece directamente entre tu equipo y los servidores de WhatsApp, sin servidores intermedios ni telemetría.

## Licencia

MIT — ver [LICENSE](LICENSE).
