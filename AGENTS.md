# Guía para agentes: contenido de Gewiki

Estas reglas aplican al contenido de `content/wikis/` (o al directorio indicado por `GEWIKI_CONTENT_DIR`). Mantén el contenido separado del motor de Gewiki: no cambies el servidor ni sus plantillas para una edición normal de artículos.

## Estructura

```text
content/wikis/
  <wiki-slug>/
    wiki.json
    guias/
      <articulo-slug>.md
    evidencias/
    equipo/
    fantasmas/
    comparativas/
```

- Cada subdirectorio inmediato de `wikis/` es una wiki independiente y debe contener `wiki.json` y al menos un artículo.
- `wiki.json` requiere `name`, `description` y `theme`. Los temas admitidos son `violet`, `ember`, `ocean` y `forest`.
- Las categorías admitidas actualmente son `guias`, `evidencias`, `equipo`, `fantasmas` y `comparativas`. Usa esos nombres exactos. Para añadir una categoría nueva también hay que actualizar `categoryNames` en `server.go` y sus pruebas; no la inventes solo en contenido.
- Cada artículo Markdown va directamente dentro de una carpeta de categoría, sin subdirectorios.
- Tanto el directorio de la wiki como el nombre del archivo deben ser slugs en minúsculas, con letras ASCII, números y guiones entre palabras (por ejemplo, `phasmophobia`, `distinguir-fantasmas.md`). No uses espacios, tildes ni guiones al principio o al final.
- La ruta del artículo determina su categoría y URL: `/<categoria>/<slug>` dentro de la wiki seleccionada. No dupliques una combinación categoría/slug.

## Crear o actualizar un artículo

1. Confirma la wiki y la categoría correctas; crea el archivo en `<wiki>/<categoria>/<slug>.md`.
2. Empieza el archivo directamente con un único título de primer nivel (`# Título del artículo`), seguido de una línea en blanco y un párrafo introductorio breve. No pongas metadatos ni texto antes del título.
3. Usa encabezados descriptivos (`##` y `###`), listas y tablas cuando ayuden a consultar los datos. No añadas YAML front matter ni HTML: la aplicación no lo necesita y no representa HTML crudo.
4. Comprueba los datos, especialmente las mecánicas que puedan cambiar con actualizaciones. Redacta resúmenes propios; no presentes información comunitaria como oficial ni copies texto extenso de las fuentes.
5. Termina con `## Fuentes y alcance`. Para cada referencia, indica si es oficial o complementaria/no oficial, enlaza a la fuente y anota la fecha real de consulta. No inventes fuentes ni fechas; explica qué partes no están confirmadas oficialmente.

El primer `# Título` se usa como título del artículo. Gewiki también toma como resumen la primera línea de texto normal que encuentra después del título; por eso el párrafo introductorio debe describir el contenido y no empezar con un enlace, una tabla u otro encabezado. La búsqueda excluye el texto desde `Fuentes y alcance`, así que deja las fuentes en esa sección final.

## Editar o eliminar contenido

- Para actualizar, edita el Markdown existente en su sitio y conserva las afirmaciones que sigan siendo válidas. Si un dato cambió, actualiza el texto y sus fuentes/fecha de consulta.
- Para retirar un artículo, elimina únicamente el archivo solicitado. Antes de hacerlo, verifica que estás en la wiki correcta y que no es el último artículo: cada wiki debe conservar al menos uno para que Gewiki arranque.
- Para cambiar nombre, descripción o tema, edita el `wiki.json` de esa wiki; conserva los tres campos requeridos y usa un tema admitido.
- No elimines una wiki completa ni archivos ajenos al contenido solicitado. Una wiki retirada deja de aparecer al quitar su directorio, pero hazlo solo cuando se haya pedido expresamente y tras comprobar su contenido.

## Añadir otra wiki

Crea un subdirectorio con slug propio bajo `content/wikis/`, añade un `wiki.json` válido y al menos un artículo en una categoría admitida. No pongas archivos sueltos en `content/wikis/`; Gewiki trata cada subdirectorio como una wiki.

## Validar y publicar los cambios

Desde la raíz del proyecto, ejecuta:

```powershell
go run . -reindex
```

El comando valida la estructura y el Markdown, informa cuántas wikis y artículos se cargarían y termina. Si el contenido está en otra ruta, configura `GEWIKI_CONTENT_DIR` antes de ejecutarlo. La aplicación carga el índice en memoria al arrancar: después de editar, crear o eliminar contenido, reinicia Gewiki para que los cambios aparezcan. No hay edición ni reindexación remota desde la web.

Antes de terminar, comprueba que:

- `-reindex` finaliza sin errores.
- Cada artículo empieza con su título y tiene una introducción útil.
- Los enlaces de fuentes son HTTPS y corresponden a las afirmaciones.
- La wiki conserva al menos un artículo y las categorías/rutas siguen la estructura indicada.
