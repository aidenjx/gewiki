# Gewiki

Wiki personal ligera en Go para varias bibliotecas Markdown independientes, con una portada para elegir wiki, búsqueda y filtros progresivos (GET normal y HTMX). El contenido vive separado del servidor y puede estar en cualquier carpeta, por ejemplo `~/www/wikis`.

## Requisitos

- Go 1.23 o posterior para compilar.
- Caddy solo si se va a publicar detrás de un proxy HTTPS.

## Ejecutar en local

```powershell
go run . -reindex
go run .
```

Abre `http://127.0.0.1:8081`. `-reindex` comprueba Markdown y rutas del contenido, muestra cuántos artículos se cargarían y termina sin abrir el servidor.

Variables opcionales:

| Variable | Predeterminado | Uso |
|---|---|---|
| `GEWIKI_ADDR` | `127.0.0.1:8081` | Dirección de escucha. Mantén loopback cuando Caddy sea el proxy. |
| `GEWIKI_CONTENT_DIR` | `content/wikis` | Carpeta que contiene una subcarpeta por wiki. Acepta una ruta absoluta. |

Ejemplo PowerShell con contenido externo:

```powershell
$env:GEWIKI_CONTENT_DIR = "$HOME\www\wikis"
$env:GEWIKI_ADDR = "127.0.0.1:8081"
go run . -reindex
go run .
```

El directorio debe existir y tener esta estructura:

```text
wikis/
  phasmophobia/
    wiki.json
    guias/
      mi-guia.md
    evidencias/
    equipo/
    fantasmas/
    comparativas/
  otra-wiki/
    wiki.json
    guias/
      introduccion.md
```

Cada subcarpeta contiene un `wiki.json` con `name`, `description` y un `theme` (`violet`, `ember`, `ocean` o `forest`). Aparecerá automáticamente en la portada para elegirla. Dentro, los nombres de carpeta son categorías válidas; cada `.md` va directamente en una categoría y usa un nombre en minúsculas con guiones. El primer `# Título` se muestra como título del artículo. Se acepta Markdown habitual; HTML crudo no se representa y se descartan enlaces a esquemas inseguros.

## Actualizar contenido

1. Añade o edita un `.md` en la carpeta de categoría de la wiki correspondiente, o crea otra subcarpeta de wiki con su `wiki.json`.
2. Valida el conjunto con `go run . -reindex` (o `gewiki -reindex` si usas el binario).
3. Reinicia `gewiki` para cargar los cambios. La biblioteca se construye en memoria al arrancar; no hay una base de datos ni un comando administrativo expuesto en la web.

Para desarrollar, ejecuta `go test ./...` y `go vet ./...`.

## Compilar

```powershell
go build -o gewiki.exe .
.\gewiki.exe -reindex
.\gewiki.exe
```

En Linux, sustituye el nombre de salida por `gewiki`.

## Caddy

Ejemplo de `Caddyfile` para un servidor Linux, con el proceso Go escuchando solo en `127.0.0.1:8081`:

```caddyfile
wiki.example.org {
    encode zstd gzip
    reverse_proxy 127.0.0.1:8081
}
```

Caddy gestiona HTTPS y reenvía las peticiones; Gewiki no implementa autenticación ni escritura remota. Mantén el servidor Go en loopback y restringe los permisos del directorio de contenido a la cuenta que lo administra.

Ejemplo mínimo de servicio `systemd` (ajusta rutas y usuario):

```ini
[Unit]
Description=Gewiki
After=network.target

[Service]
User=gewiki
WorkingDirectory=/opt/gewiki
Environment=GEWIKI_ADDR=127.0.0.1:8081
Environment=GEWIKI_CONTENT_DIR=/home/gewiki/www/wikis
ExecStart=/opt/gewiki/gewiki
Restart=on-failure
NoNewPrivileges=true
ProtectSystem=strict
ProtectHome=read-only
ReadOnlyPaths=/home/gewiki/www/wikis

[Install]
WantedBy=multi-user.target
```

Valida primero el directorio con `GEWIKI_CONTENT_DIR=/home/gewiki/www/wikis /opt/gewiki/gewiki -reindex`; después, reinicia el servicio con el gestor de servicios del sistema.

## Contenido de muestra

`content/wikis/phasmophobia/` contiene la guía de inicio y referencias de pruebas, equipo y fantasmas. Las guías citan anuncios oficiales de Kinetic Games y Steam, y marcan explícitamente cuándo una tabla mecánica procede de una wiki comunitaria, no de documentación oficial. Comprueba el diario del juego después de cada parche.

HTMX se carga desde un CDN para mejorar únicamente búsqueda y filtros; los formularios GET y enlaces siguen funcionando si no se carga JavaScript.
