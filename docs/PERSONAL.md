# Versión personal de Nimbus

Fork de uso personal de [Turbootzz/Nimbus](https://github.com/Turbootzz/Nimbus). Parte de la rama `docs/roadmap-distribution` del autor (todo lo previsto para la versión posterior a la 2.0.0) y añade funciones propias para el homelab.

No es una versión oficial. No se abren solicitudes de cambio contra el repositorio original desde aquí.

Al día con la versión 2.1.1 del autor (su rama principal del 8 de diciembre de 2026, fusionada el 14).

## Ramas

| Rama | Para qué |
|---|---|
| `personal` | La versión que se despliega. Cada cambio que llega aquí compila la imagen. |
| `tanda-<n>` y otras de trabajo | Trabajo en curso. Se fusionan en `personal` con una solicitud de cambio dentro del fork, que pasa las comprobaciones sin publicar nada. Git no admite una rama `personal/algo` mientras exista `personal`. |
| El resto | Copia de las ramas del autor. No se tocan. |

## Compilación

El flujo `.github/workflows/personal.yml` pasa las mismas comprobaciones que el CI del autor (formato, `go vet`, pruebas del backend con PostgreSQL, lint, tipos y pruebas del frontend). En una solicitud de cambio compila además la imagen sin publicarla, que es donde se ejecuta la compilación de producción del frontend. En la rama `personal` publica:

- `ghcr.io/ismatron/nimbus:personal`
- `ghcr.io/ismatron/nimbus:personal-<commit>`, para volver a una compilación anterior.

## Reglas para no chocar con el autor

1. **Migraciones con prefijo 9** (`900001_nombre.up.sql`). El migrador apunta cada migración por su nombre de fichero, así que las del autor se siguen aplicando aunque las propias tengan un número mayor.
2. **Ficheros nuevos antes que modificados.** Cada integración es un fichero que se registra solo; los datos propios van en tablas aparte.
3. **Textos**: cada texto nuevo de la interfaz va en los cinco ficheros de `frontend/messages/`. Las pruebas exigen que todos tengan las mismas claves que `en.json`.
4. **Nada nuevo en `backend/cmd/server/`**: el `.gitignore` del autor ignora `server`, y un fichero nuevo ahí no llega al repositorio.

Ficheros del autor que esta versión modifica (donde puede haber conflictos al traer sus cambios): `backend/cmd/server/main.go`, `internal/services/health_check.go`, `internal/workers/health_monitor.go`, `internal/middleware/auth_middleware.go`, `internal/integrations/integration.go` y `registry.go`, `internal/mcpserver/server.go` y `tools.go`, `internal/models/group.go`, los manejadores de sesión (`auth_handler.go`, `oauth_handler.go`) y, en el frontend, `ServiceCard`, `ServicesGrid`, `ServiceIcon`, `DashboardView`, `GroupSections`, `GroupForm`, `CommandPalette`, `UserMenu`, `widgets/registry.ts`, `lib/api.ts`, `lib/tiles.ts`, `lib/dashboard-store.ts`, `types/index.ts`, `styles/globals.css` y las páginas de inicio de sesión, detalle de servicio e integraciones.

## Funciones propias

Todo el cableado está en `backend/internal/personal/personal.go`; `main.go` solo lo llama. Los datos propios van en tablas aparte (`service_checks`, `service_tags`, `group_parents`, `service_releases`, `raindrop_links`, `group_layouts`, `login_accounts`), sin tocar las del autor.

| N.º | Función | Dónde se usa |
|---|---|---|
| 1 | Sesión de «Recordarme» configurable | Variable `REMEMBER_ME_DAYS` |
| 2 | Solo lectura sin contraseña desde la red de casa | Variables `LAN_GUEST_*`; botón en la página de inicio de sesión |
| 3 | Subgrupos (un nivel), como bloques rotulados dentro de la pestaña o sección del padre | Editar un grupo → «Dentro del grupo» |
| 4 | Etiquetas y filtro `#etiqueta` | Detalle del servicio → «Comprobaciones y extras»; buscador (`Ctrl+K`) |
| 5 | Sincronización con Raindrop que no resucita lo borrado | Integración Raindrop.io → botones «Adopt» y «Sync» |
| 6 | Intervalo y códigos HTTP aceptados por tarjeta | Detalle del servicio |
| 7 | Comprobaciones TCP y DNS | Detalle del servicio |
| 8 | Caducidad del certificado | Marca en la tarjeta a 15 días o menos; detalle del servicio |
| 9 | Modo mantenimiento | Detalle del servicio (30 min, 2 h u 8 h) |
| 10–15 | Integraciones Technitium, NetAlertX, What's Up Docker, Plex, Railway y n8n | Ajustes → Integraciones |
| 16 | Widget de FRED con minigráfica | Añadir widget → «Series de FRED» (necesita la integración FRED) |
| 17 | Versión nueva por tarjeta | Detalle del servicio → repositorio de GitHub |
| 18 | Cambiar la RTX 3060 de VM | Integración «Proxmox VM switch» + widget «Botón de acción» |
| 19 | Widget de acción (webhook, flujo de n8n) | Integración «Webhook action» + widget «Botón de acción» |
| 20 | MCP para ver y organizar el panel: pestañas, secciones, tarjetas, diseño libre, etiquetas, cuentas de acceso y widgets | Token con permisos `mcp` y `write:services`; cliente MCP apuntando a `/mcp` |
| 21 | Doce estilos de mosaico más | Editar un grupo → «Estilo de mosaico» |
| 22 | Diseño libre por pestaña: secciones con ancho, tarjetas de cualquier tamaño y en cualquier celda | Modo edición → «Esta pestaña» → «Diseño libre» |
| 23 | Organizador: todas las pestañas y secciones en una pantalla, como lista o como tablero | Modo edición → «Panel» → «Organizar pestañas y secciones…» |
| 24 | Barra de pestañas en varias filas o como barra lateral | Modo edición → «Panel» → «Pestañas» |
| 25 | Barra de edición: todo lo del modo edición en una barra con tres menús | Modo edición, en la vista de pestañas |
| 26 | Fondo con un degradado hecho del color del grupo de la pestaña abierta | Modo edición → «Panel» → «Fondo» |
| 27 | Cuentas de acceso: el correo con el que se entra en cada servicio, en su tarjeta, en un marco con botón de copiar | Índice en modo edición → «Panel» → «Cuentas de acceso…»; se elige en el formulario de cada servicio |
| 28 | Uso de la API de Claude: gasto, tokens, modelos, claves, límites y Claude Code, leído una vez al día | Integración «Claude (Anthropic)» + widget «Uso de Claude» |
| 29 | Railway de un vistazo: todos los proyectos del espacio, con sus servicios, su último despliegue y lo que cuesta el periodo | Integración «Railway» + widget «Railway» |
| 30 | Cada cuánto se actualiza un widget, elegido en su diálogo | Añadir o editar un widget → «Actualizar cada» |
| 31 | Proxmox de un vistazo: el nodo con su CPU, memoria y disco, todas las máquinas virtuales y contenedores, y el almacenamiento | Integración «Proxmox VE» (la del autor) + widget «Proxmox» |
| 32 | Trakt de un vistazo: próximos episodios, lo último visto, los pendientes, los totales y las tendencias de un perfil público | Integración «Trakt» + widget «Trakt» |

### 1. Sesión de «Recordarme»

`REMEMBER_ME_DAYS` fija cuántos días dura una sesión iniciada con «Recordarme» marcado. Por defecto 30, como en el original; admite de 1 a 365. Un valor no válido deja los 30 días.

### 2. Solo lectura desde casa

Un navegador de la red de casa entra sin contraseña con una sesión que solo puede leer: cualquier petición que no sea `GET` responde 403. Apagado mientras no se definan las variables.

| Variable | Para qué | Valor para este homelab |
|---|---|---|
| `LAN_GUEST_EMAIL` | La cuenta con la que entran los invitados. Nunca un administrador: si lo es, no entra nadie. | Una cuenta nueva solo para esto |
| `LAN_GUEST_NETWORKS` | Redes que cuentan como «casa» | `192.168.1.0/24,192.168.50.0/24` |
| `LAN_GUEST_EXCLUDE` | Direcciones de esas redes que no cuentan | `192.168.1.25` (el router de subred de Tailscale: todo lo que llega por Tailscale viene de ahí) |
| `LAN_GUEST_PROXIES` | Proxies inversos a los que se les cree la cabecera `X-Forwarded-For` | `192.168.1.22` (Caddy) |

Cómo funciona y qué hay que saber:

- El invitado aterriza en el primer tablero que un administrador comparte con todos. Sin tablero compartido ve el panel (vacío) de la cuenta de invitado. Crea la cuenta desde Administración y **no guardes nada en ella**: quien entra como invitado puede leer todo lo que tenga.
- En un tablero compartido el invitado ve las marcas (mantenimiento, certificado, versión nueva), las etiquetas y los subgrupos, pero no cómo se comprueba cada servicio.
- La página de inicio de sesión entra sola como invitado. Para iniciar sesión con tu cuenta desde casa: menú de usuario → «Cerrar sesión»; aparece el formulario y el acceso de invitado pasa a ser un botón (en esa pestaña).
- La dirección del cliente sale de `X-Forwarded-For` **solo** cuando la conexión viene de un proxy de `LAN_GUEST_PROXIES`, y se toma la última dirección de la cadena que no sea un proxy de confianza. Caddy sustituye esa cabecera por la dirección real del cliente salvo que se le configure `trusted_proxies`; no lo configures para este sitio.
- Si Docker no conserva la dirección de origen (modo *rootless*, `userland-proxy` forzado), Nimbus ve la puerta de enlace del puente en vez de Caddy y nadie entra como invitado. No añadas esa puerta de enlace a `LAN_GUEST_PROXIES`: cualquiera que llegue al puerto 3002 podría entonces fingir su dirección.
- La interfaz no sabe que la sesión es de invitado: en el panel propio de la cuenta de invitado se ven los botones de un usuario normal y fallan con 403.

### 3. Subgrupos

Un grupo puede ir dentro de otro del mismo tablero, a un nivel. Al borrar el padre, el hijo vuelve al nivel superior.

- **Vista por secciones:** el subgrupo se ve sangrado bajo su padre.
- **Vista por pestañas:** el subgrupo no tiene pestaña propia. La pestaña del padre muestra primero sus tarjetas y después cada subgrupo bajo un rótulo con su nombre y el número de tarjetas; un subgrupo vacío no se rotula. En modo edición vuelve a haber una pestaña por grupo, para poder editar, borrar y arrastrar como siempre.

Para rotular un bloque de tarjetas dentro de una pestaña (por ejemplo «OSINT» dentro de Seguridad): crea un grupo con ese nombre, edítalo y elige el padre en «Dentro del grupo», y mueve a él las tarjetas.

### 4. Etiquetas

Hasta 10 por servicio, de 30 caracteres, en minúsculas. En el buscador, `#ia` lista los servicios con esa etiqueta y `#ia #seg` los que tienen las dos (la última vale como prefijo mientras se escribe).

### 5. Raindrop

Integración «Raindrop.io» (URL `https://api.raindrop.io`, token de prueba de una aplicación creada en *Settings → Integrations → For Developers*). Dos acciones en Ajustes → Integraciones:

1. **Adopt**, una vez: enlaza los marcadores que ya tienen tarjeta (misma dirección) y marca el resto como vistos sin crear nada.
2. **Sync**: crea una tarjeta sin monitorización por cada marcador que no se haya visto antes, en un grupo con el nombre de su colección (estilo *chips*). Como mucho 500 por ejecución.

Un marcador se trata una sola vez. Borrar su tarjeta no hace que vuelva en la siguiente sincronización. La opción `auto: yes` de la integración repite «Sync» cada 6 horas. Las tarjetas se crean sin icono.

### 6–9. Comprobaciones por servicio

En el detalle de cada servicio, bloque «Comprobaciones y extras»:

- **Tipo**: HTTP (el de siempre), puerto TCP (`equipo:puerto`) o consulta DNS (`nombre@servidor[:puerto]`, por ejemplo `nimbus.home.arpa@192.168.1.20`).
- **Códigos aceptados**: lista como `200-399,401`. Vacío equivale a 200–399.
- **Intervalo**: segundos entre comprobaciones, de 30 a 86400; 0 sigue a `HEALTH_CHECK_INTERVAL`. Solo sirve para comprobar **menos** a menudo que ese valor (60 s por defecto), nunca más.
- **Mantenimiento**: pausa las comprobaciones periódicas, y con ellas los avisos, durante el tiempo elegido. El estado se queda como estaba. «Comprobar ahora» sigue funcionando.
- **Certificado**: cada comprobación HTTPS apunta cuándo caduca el certificado. La tarjeta lleva una marca cuando faltan 15 días o menos, o ya ha caducado. **No envía avisos** por webhook: los avisos del autor solo saltan con cambios de estado.

### 10–15. Integraciones nuevas

| Aplicación | Cifras | Credenciales | Notas |
|---|---|---|---|
| Technitium DNS | consultas, % bloqueadas, % desde caché, clientes (última hora) | token de API | Token de un usuario que solo pueda ver el panel (Administration → Sessions → Create Token). Se envía en el cuerpo de la petición, nunca en la URL. |
| NetAlertX | conectados, nuevos, caídos, dispositivos | token | La dirección del servidor de API (puerto 20212) y el `API_TOKEN` de los ajustes. |
| What's Up Docker | contenedores vigilados, con actualización | token, usuario y contraseña, o ninguna | Lee `/api/containers`. Token personal como `Bearer`; usuario y contraseña para instancias con autenticación básica. |
| Plex | reproducciones, transcodificando vídeo, bibliotecas | token | El `X-Plex-Token` de la cuenta. Lee `/status/sessions` y `/library/sections`. |
| Railway | servicios, despliegues fallidos, último despliegue y, sin proyecto, lo gastado en el periodo | token de cuenta o de espacio | URL `https://backboard.railway.com`. Sin opciones lee **todos los proyectos** del espacio; con **Project ID**, solo ese. Con un token de espacio hace falta **Workspace ID**. Un token de proyecto no vale. Se actualiza cada 15 minutos (5 como mínimo). Alimenta el widget de Railway (función 29). |
| n8n | flujos activos, ejecuciones con error en 24 h | clave de API | Settings → n8n API. Cuenta como mucho 250 errores («250+»). |
| FRED | último valor, anterior, fecha de una serie | clave de API | URL `https://api.stlouisfed.org`. Alimenta también el widget de FRED. |
| Claude (Anthropic) | gasto de 30 días, gasto del último día, tokens | clave de administrador | URL `https://api.anthropic.com`. Se actualiza una vez al día. Alimenta el widget de uso de Claude (función 28). |
| Trakt | pendientes, reproducciones | Client ID de una app de API | URL `https://api.trakt.tv` y, en «Username», el nombre del perfil, que tiene que ser **público**. No inicia sesión. Alimenta el widget de Trakt (función 32). |

### 16. Widget de FRED

Hasta cuatro series (ID tal como aparece en fred.stlouisfed.org, como `DGS10` o `VIXCLS`), cada una con su último valor y una minigráfica de los últimos 30, 90 o 250 valores.

### 17. Versión nueva por tarjeta

En el detalle del servicio se indica el repositorio de GitHub de la aplicación (`propietario/nombre`). Nimbus consulta la última versión publicada cada 6 horas (sin token: 60 consultas por hora como máximo, 20 repositorios por pasada). La primera versión que ve se da por instalada; cuando aparece otra, la tarjeta lleva una marca hasta pulsar «Marcar como vista». No sabe qué versión tienes instalada de verdad: compara con la última que diste por vista.

### 18. Cambiar la RTX 3060 de VM

Integración «Proxmox VM switch» (solo administradores): URL de Proxmox, token **propio** `usuario@pve!id=secreto` con solo `VM.Audit` y `VM.PowerMgmt` sobre las dos VM, y las opciones **Node**, **VM A** y **VM B** (100 y 101). Acciones «Switch to VM A» y «Switch to VM B»: apaga la otra VM con `shutdown` (espera hasta 150 s), y arranca la elegida; si la elegida ya estaba encendida sin la tarjeta, la reinicia. La petición vuelve al momento y el resultado queda en la cifra «Last switch» (hora del servidor). Si la otra VM no se apaga a tiempo, no arranca nada.

### 19. Botón de acción

Integración «Webhook action» (solo administradores): la URL completa del webhook, credenciales opcionales (token `Bearer` o usuario y contraseña) y un cuerpo JSON fijo. Su acción «Run» hace un `POST`. El widget «Botón de acción» pone en el tablero un botón para cualquier acción de una integración (webhook, cambio de VM, Raindrop); siempre pide confirmación, y en un tablero ajeno o en modo quiosco está desactivado.

### 20. MCP: ver y organizar el panel

El servidor MCP del autor (`/mcp`, ver [MCP.md](MCP.md)) deja a un asistente leer servicios, disponibilidad, widgets e integraciones. Aquí, además, puede ver cómo está organizado el panel y cambiarlo.

| Herramienta | Qué hace |
|---|---|
| `get_structure` | Un tablero como se ve: pestañas, secciones de cada pestaña y tarjetas (servicios y widgets) de cada una, en el orden de la página. Admite `tab` (solo una pestaña) y `no_tiles` (solo recuentos) |
| `get_layout` | El diseño libre de una pestaña (función 22), con la explicación de sus campos |
| `add_service`, `update_service` | Crear un servicio; cambiar nombre, dirección, descripción, icono, tamaño, comprobación o grupo de uno. Solo cambia lo que se indica |
| `move_service`, `move_services` | Llevar uno o varios servicios (hasta 100 por llamada) a una pestaña o sección |
| `set_service_tags` | Poner las etiquetas de un servicio (función 4) |
| `set_maintenance` | Mantenimiento de un servicio o de todos, en minutos; 0 lo termina (función 9) |
| `create_group`, `update_group` | Crear una pestaña o una sección dentro de una; cambiar nombre, color, estilo de mosaico o comprobación |
| `move_group` | Meter un grupo en una pestaña como sección, sacarlo como pestaña propia, o cambiar el orden |
| `set_layout`, `remove_layout` | Guardar el diseño libre de una pestaña (sustituye el documento entero) o quitarlo |
| `get_login_accounts` | Las cuentas de acceso (función 27): el correo de cada una y los servicios que la usan |
| `set_login_accounts` | Sustituir la lista de cuentas. Las que conservan su `id` conservan sus servicios; las que faltan se quitan |
| `assign_login_account` | Decir con qué cuenta se entra en unos servicios (hasta 100 por llamada) o en todos los de una pestaña o sección; sin cuenta, se la quita |
| `list_widget_types` | Los tipos de widget que se pueden añadir desde aquí: con qué clase de integración lee cada uno, cada cuánto y qué ajustes tiene (los que salen cuando no se da ninguno) |
| `add_widget` | Añadir un widget al tablero por defecto: tipo, título, integración (por ID, nombre o clase; si solo hay una que sirva, la coge sola), pestaña o sección, ajustes, tamaño y cada cuánto lee (función 30) |
| `update_widget` | Cambiar un widget: título, ajustes (las claves que se dan sustituyen a las guardadas y el resto se queda), integración, grupo, tamaño, ritmo de lectura, o apagarlo. El widget se nombra por ID, por título o, si es el único, por tipo |
| `refresh_widget` | Que un widget lea sus datos ahora, sin esperar a su turno |
| `delete_service`, `delete_group`, `delete_widget` | Borrar. **Apagadas** salvo que se pidan (abajo) |

Cómo está hecho y qué garantiza:

- **Mismas reglas que la web.** Las herramientas de servicios, grupos, diseño y cuentas no tocan la base de datos: hacen las peticiones que haría la página contra la API REST del propio servidor (dentro del proceso, sin red) y con el token de quien llama. Los permisos, la propiedad de cada cosa, la validación y el bloqueo por fichero de configuración son los de la API, en un solo sitio. Un token no puede hacer por MCP nada que no pueda hacer con `curl`, con una excepción: los widgets.
- **Los widgets son la excepción, y es a propósito.** La API del autor cierra los widgets a los tokens, porque un widget hace que el servidor llame a otros sitios, a veces con credenciales guardadas. Eso sigue igual: con `curl` y un token no se puede crear ni cambiar un widget. Lo que se abre es solo el MCP: sus herramientas de widgets llaman al mismo servicio que usa la página (misma validación, misma comprobación de que el widget, su grupo y su integración son del usuario, mismo bloqueo por fichero de configuración), con dos límites propios:
  - Hace falta un token con `mcp` **y** `write:services`.
  - Actúan siempre como un usuario que no es administrador, sea de quien sea el token. Los tipos que solo un administrador puede montar (botón de acción, API personalizada, contenedores Docker y estadísticas del sistema, que son los que ejecutan cosas o llaman a direcciones arbitrarias) no aparecen en `list_widget_types` y se crean y configuran desde la web.
- **Las integraciones no se crean por MCP.** Llevan una credencial, y una credencial no debe pasar por una conversación. Un widget que lee por una integración necesita que ya exista; si no, la herramienta lo dice y la añade el usuario en Ajustes → Integraciones.
- **Permisos del token** (Ajustes → API Tokens): `mcp` para entrar; `read:services` para `get_structure` y `get_layout`; `write:services` para todo lo que cambia algo (incluye la lectura). Con solo `mcp` siguen funcionando las herramientas del autor.
- **Borrar es opcional.** `delete_service`, `delete_group` y `delete_widget` solo existen si el contenedor arranca con `MCP_ALLOW_DELETE=true`, y aun así piden repetir el nombre exacto en `confirm`. Sin esa variable, se borra desde la web.
- **Rastro.** Cada escritura deja una línea en el registro del contenedor: `MCP write: user=… PUT /services/… -> 200`, o `MCP write: user=… add_widget type=trakt -> <id>` para los widgets. Se ve con `docker logs nimbus-beta 2>&1 | grep "MCP write"`.
- **Secretos.** Como en el resto del MCP, las direcciones se enseñan sin su parte de consulta ni credenciales (`?token=…`, `usuario:clave@`). Por eso `update_service` solo debe recibir `url` cuando la dirección cambia de verdad: lo dicen sus instrucciones.

Límites:

- Las herramientas que cambian algo trabajan sobre el tablero por defecto. `get_structure` lee cualquiera que el usuario pueda ver (`board`).
- Un widget nuevo cae al final de su pestaña. En una pestaña con diseño libre hay que darle celda y tamaño después con `set_layout`.
- Con `write:services` y `mcp`, un token puede ahora montar widgets que lean por las integraciones del usuario. Quien tenga ese token podía ya reorganizar el panel entero; ahora también puede, por ejemplo, añadir un panel de Proxmox. Si eso es demasiado para un token, se le quita `mcp` o `write:services`: no hay un permiso aparte para los widgets.
- No hay herramienta para el tipo de comprobación (HTTP, TCP, DNS), el repositorio de versiones ni el orden de las tarjetas dentro de un grupo.
- No hay deshacer. Un movimiento se deshace con otro; un borrado, no.
- `MCP_ALLOW_DELETE` vale para todos los tokens con `write:services` del servidor.

#### Conectar Claude

1. En `https://nimbus.home.arpa`, **Ajustes → API Tokens**: crear un token con `mcp` y `write:services` (o `mcp` y `read:services` para uno que solo mire). Se enseña una vez.
2. El certificado es de la CA propia y Node no usa el almacén de Windows, así que el cliente necesita la raíz en un fichero PEM (por ejemplo `C:\certs\home-root.pem`).

**Claude Desktop** (Ajustes → Desarrollador → Editar configuración), con Node.js 18 o posterior instalado:

```json
{
  "mcpServers": {
    "nimbus": {
      "command": "npx",
      "args": [
        "-y",
        "mcp-remote",
        "https://nimbus.home.arpa/mcp",
        "--transport",
        "http-only",
        "--header",
        "Authorization:${NIMBUS_AUTH}"
      ],
      "env": {
        "NIMBUS_AUTH": "Bearer nimbus_tu_token",
        "NODE_EXTRA_CA_CERTS": "C:\\certs\\home-root.pem"
      }
    }
  }
}
```

Si ya hay otros servidores en `mcpServers`, se añade `nimbus` junto a ellos. Después hay que cerrar Claude Desktop del todo y volver a abrirlo.

**Claude Code:**

```bash
claude mcp add --transport http nimbus https://nimbus.home.arpa/mcp \
  --header "Authorization: Bearer nimbus_tu_token"
```

con `NODE_EXTRA_CA_CERTS` apuntando a la raíz en el entorno desde el que se lanza.

Comprobación sin Claude, desde un equipo que confíe en la CA:

```bash
curl -s https://nimbus.home.arpa/mcp \
  -H "Authorization: Bearer nimbus_tu_token" \
  -H "Content-Type: application/json" \
  -H "Accept: application/json, text/event-stream" \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_structure","arguments":{"no_tiles":true}}}'
```

Los conectores que se añaden desde claude.ai (web y móvil) llaman desde los servidores de Anthropic, no desde el equipo: no llegan a un nombre `home.arpa`. Para eso haría falta publicar `/mcp` en internet, que no es el planteamiento de este panel.

Para borrar por MCP, en `/opt/stacks/nimbus/compose.yaml`, bajo `environment:` del servicio, `MCP_ALLOW_DELETE: "true"`, y `docker compose up -d`.

### 21. Estilos de mosaico

Además de «Tarjetas» y «Chips», cada grupo (pestaña, sección o división) puede dibujar sus servicios de doce maneras más. Se elige al editar el grupo. Los widgets del grupo siguen siendo tarjetas, debajo de los servicios, igual que con los chips.

| Estilo | Qué muestra | Para qué |
|---|---|---|
| Compacta | Media altura: icono, nombre y una línea. Ancho de una o dos columnas | Marcadores |
| Lista | Una fila por servicio, con la descripción al lado | Divisiones largas |
| Ficha | La descripción entera, las etiquetas y el dominio | Herramientas que hay que recordar para qué sirven |
| Banner | Una fila a todo el ancho | Los pocos servicios que más importan |
| Destacado | El primero en grande y el resto pequeños a su lado | Un servicio principal y varios secundarios |
| Con acciones | Botones: abrir, copiar dirección, comprobar ahora y pausar 1 h | Servicios que se administran a diario |
| Iconos | El icono con el nombre debajo | Lanzador |
| Dock | Solo iconos en una barra; el nombre sale al pasar el ratón | Accesos rápidos |
| Píldoras | Solo el nombre, sobre el color del grupo | Muchos enlaces conocidos |
| Semáforo | Punto de estado y nombre, muy denso | Ver qué está caído |
| Monitor | Las últimas 24 horas de cada servicio (una barra por hora) y su latencia | Servicios con comprobación |
| Tabla | Nombre, dirección, etiquetas y estado, ordenable por columnas | Repasar listas largas |

Detalles:

- **Modo edición:** en todos los estilos cada servicio tiene su asa para arrastrar y su lápiz. El tamaño (1x1, 2x1, 2x2) solo existe en «Tarjetas»; «Compacta» conserva el ancho, con un botón 1x/2x.
- **Con acciones:** «Comprobar ahora» y «Pausar 1 h» solo salen en servicios con comprobación y nunca en un tablero ajeno ni en modo quiosco.
- **Monitor:** pide el historial de cada servicio al mostrarse (una petición por servicio, guardada un minuto). Pensado para grupos de servicios, no para cientos de marcadores.
- **Tabla:** el orden por columnas es solo de pantalla; no cambia el orden del panel. En modo edición no se ordena.
- **Vista de lista global:** el estilo del grupo manda sobre la vista «lista» de todo el panel, como ya hacían los chips.
- La migración `900006` amplía la restricción de `groups.tile_style`. Volver a la imagen del autor con grupos en un estilo nuevo exige pasarlos antes a «Tarjetas» (la migración inversa lo hace).

Las columnas de cada estilo siguen el ancho que tienen sus mosaicos, no el de la pantalla (consultas de contenedor de CSS sobre el envoltorio que dibuja `StyledTiles`). A página completa se ven como siempre; dentro de una sección estrecha de un diseño libre (función 22) pasan a menos columnas en vez de apretarse.

### 22. Diseño libre de una pestaña

En la vista de pestañas, cada pestaña puede tener un diseño propio. Se activa en modo edición desde el menú «Esta pestaña» de la barra de edición (función 25) con «Diseño libre», y se quita en el mismo menú con «Quitar diseño» (la pestaña vuelve a la rejilla de siempre; las tarjetas no cambian). Una pestaña sin diseño se ve y se edita exactamente como antes.

Con diseño, la página de la pestaña es una rejilla de 6, 8 o 12 columnas. Sus **secciones** son el grupo de la pestaña y los grupos que tiene dentro (función 3). Cada sección ocupa las columnas que se le den y se coloca al lado de las demás; dentro, cada tarjeta tiene su celda.

| Qué | Cómo |
|---|---|
| Ancho de una sección | Tirar de la barrita de su borde derecho (columna a columna), o el botón del rótulo, que salta entre ¼, ⅓, ½, ⅔, ¾ y todo |
| Orden de las secciones | Arrastrar el asa del rótulo sobre otra sección, o las flechas del teclado con el asa enfocada |
| Sección libre u ordenada | Botón «Libre»/«Ordenada». Ordenada: las tarjetas se recolocan solas, sin huecos. Libre: cada una se queda donde se suelta y empuja hacia abajo a las que pisa |
| Compactar | En una sección libre, sube las tarjetas hasta que chocan con otra |
| Mover una tarjeta | Arrastrar su asa a cualquier celda, de su sección o de otra. Soltarla en otra sección la cambia de grupo: vale cualquier punto de la sección (también su rótulo, una sección plegada o una con otro estilo de mosaico), su píldora en la barra de pestañas, u otra pestaña. Mientras se arrastra, una etiqueta junto al puntero dice a dónde va |
| Menú de la tarjeta | El botón ⋯, el botón derecho del ratón o `Intro` con la tarjeta enfocada: «Editar…», tamaños (pequeña, ancha, grande, toda la fila, u «Otro…» para la cuadrícula), «Mover a» (las secciones de la pestaña y, debajo, las demás pestañas con las suyas), «Fijar aquí» y «Eliminar». El doble clic sobre la tarjeta la edita |
| Tamaño de una tarjeta | Tirar de su esquina inferior derecha, o la etiqueta azul, que abre una cuadrícula para elegirlo. Cualquier ancho hasta el de su sección y hasta 12 filas |
| Fijar | «Fijar aquí» en el menú de la tarjeta, o `F` (secciones libres): las demás tarjetas la rodean en vez de empujarla. La fijada lleva un candado, que al pulsarlo la suelta |
| Plegar una sección | La flecha del rótulo, también fuera del modo edición. En un tablero propio se recuerda |
| Deshacer y rehacer | Botones de la barra de edición, `Ctrl+Z` y `Ctrl+Mayús+Z`. Hasta 50 pasos, mientras la pestaña siga abierta. Incluye los cambios de grupo: una tarjeta enviada a otra pestaña vuelve a su celda |
| Teclado | Con una tarjeta enfocada: flechas la mueven, `Mayús`+flechas cambian su tamaño, `F` la fija, `Intro` abre su menú |
| Plantillas | Menú «Esta pestaña». Reparten los anchos de todas las secciones: principal y lateral, dos mitades, tres columnas, todo apilado |
| Altura de fila | Menú «Esta pestaña». Compacta (¾), normal o amplia (1¼) respecto a la fila de la rejilla estándar |
| Columnas | Menú «Esta pestaña». 6, 8 o 12. Al cambiarlas todo conserva su proporción; con 12, una tarjeta de 2 columnas es la pequeña de siempre |
| Notas | «+ Añadir» → «Nota» crea una tarjeta de texto (500 caracteres, 50 por pestaña). Se escribe en modo edición; vacía, solo se ve ahí |
| Sección nueva | «+ Añadir» → «Sección en…» crea un grupo dentro del de la pestaña, tenga o no diseño |
| Editar una sección | El lápiz de su rótulo abre el formulario del grupo: nombre, color y estilo de mosaico |
| Widgets como secciones | Casilla del menú «Esta pestaña». Cada widget de la pestaña sale de su grupo y pasa a ser una sección propia, con su rótulo, su ancho (empieza en un tercio) y su sitio. Su altura se cambia tirando de la esquina |

Detalles:

- **Qué se guarda y dónde.** Un documento JSON por pestaña en la tabla `group_layouts` (migración `900007`): columnas, altura de fila, orden y ancho de las secciones, celda de cada tarjeta y las notas. El servidor solo comprueba que el grupo es del usuario y que el documento es un objeto JSON de 256 KB como mucho; lo que lleva dentro lo entiende la página (`frontend/lib/layout.ts`). Los cambios se guardan medio segundo después del último.
- **El tamaño de la tarjeta fuera del diseño no cambia.** `card_size` (1x1, 2x1, 2x2) sigue siendo el de la rejilla estándar y el punto de partida de una tarjeta nueva en el diseño. El contenido de la tarjeta usa el dibujo que mejor encaja en su celda: el pequeño por debajo de columna y media de las seis estándar, el grande a partir de dos filas.
- **A qué sección pertenece una tarjeta** sigue siendo su grupo. Si se mueve o se borra por otro lado, el diseño se ajusta solo: lo que ya no está pierde su celda y lo nuevo ocupa el primer hueco.
- **Pantallas estrechas** (menos de 640 px de ancho del panel): las secciones se apilan y las tarjetas se leen por filas, a una o dos columnas. No hay una segunda colocación que mantener; en esas pantallas el modo edición solo deja editar o borrar tarjetas.
- **Widgets como secciones.** El widget sigue perteneciendo a su grupo; solo cambia dónde se dibuja, así que al quitar la casilla vuelve a su sitio. En una sección de widget no cabe nada más: no se le sueltan tarjetas ni notas, y su tarjeta no se saca arrastrando.
- **Secciones con otro estilo de mosaico** (lista, chips, detalle…): empiezan en **«Fluida»**: el estilo coloca sus tarjetas solo, como en la rejilla de siempre, y cuenta sus columnas por el ancho de la sección (función 21). El botón de modo de su rótulo da la vuelta «Fluida» → «Ordenada» → «Libre» → «Fluida». En «Ordenada» y «Libre» cada tarjeta tiene su celda, como las de cualquier otra sección: se mueve, se redimensiona, se fija y se deshace igual, dibujada en su estilo. Las filas tienen la altura que pide el estilo (40 px un chip, 136 px una tarjeta de detalle y 172 px una de acciones, para que quepa el marco de su cuenta de acceso), no la de las tarjetas. Una tarjeta que cambia a una sección de otro estilo toma el tamaño propio de ese estilo. Al volver a «Fluida» se olvidan las celdas (se recuperan con deshacer). Los estilos que son una sola pieza —tabla, dock y destacada— solo tienen «Fluida». En «Fluida» las tarjetas reciben otras arrastradas (la tarjeta cambia de grupo y pierde su celda), se reordenan arrastrando dentro de la sección y se sueltan en otra sección del diseño o en la barra de pestañas.
- **Tableros compartidos:** quien mira un tablero ajeno ve su diseño (la lista de diseños sigue a `?board=`) y puede plegar secciones para sí, sin guardarlo.
- **Límites:** deshacer no cubre crear una sección ni borrar un widget, ni lo que se mueve desde una sección «Fluida» (esas tarjetas las arrastra el panel, no el diseño). Las notas solo viven en secciones de tarjetas. En una tarjeta baja (un chip, una fila de lista) los controles de edición ocupan sus lados y el nombre se recorta mientras se edita. En pantallas estrechas no hay arrastre: se mueve con «Mover a» del menú de la tarjeta, y ahí no hay deshacer. La vista de lista global y la vista por secciones no usan el diseño.
- Volver a la imagen del autor no rompe nada: la tabla se queda sin usar.

### 23. Organizador de pestañas y secciones

En modo edición cada grupo tiene su pestaña, también los que están dentro de otro, y con muchas divisiones la tira se hace larga. «Organizar pestañas y secciones…», en el menú «Panel» de la barra de edición, abre todas las pestañas con sus secciones en una sola pantalla, en dos vistas que hacen lo mismo:

- **Lista:** un árbol con filtro. En cada fila: nombre (se pulsa para cambiarlo), tarjetas que contiene, estilo de mosaico, pestaña a la que pertenece e «Ir».
- **Tablero:** una columna por pestaña y una ficha por sección.

| Qué | Cómo |
|---|---|
| Llevar una sección a otra pestaña | Arrastrarla sobre la pestaña (lista) o a su columna (tablero), o elegirla en el desplegable de su fila |
| Reordenar secciones | Arrastrar una sobre otra: se coloca delante |
| Reordenar pestañas | Arrastrar el asa de una sobre otra: ocupa su puesto, con sus secciones |
| Convertir una sección en pestaña | «Pestaña propia» en su desplegable, o soltarla en el hueco que aparece al final del tablero mientras se arrastra |
| Meter una pestaña dentro de otra | Su desplegable, solo si no tiene secciones dentro y no es el grupo por defecto (los grupos anidan un nivel) |
| Ir a un grupo | «Ir» cierra el organizador y abre su pestaña |
| Ver las tarjetas de una sección | Pulsar su recuento. «Tarjetas sueltas» son las de la pestaña que no están en ninguna sección; en la pestaña por defecto, también las que no tienen grupo |
| Enviar una tarjeta a otra sección | Arrastrarla sobre la sección o la pestaña de destino |
| Enviar varias a la vez | Marcar sus casillas, aunque sean de secciones distintas, y elegir destino en «Enviar a…», o arrastrar una de las marcadas: van todas |
| Buscar una tarjeta | El filtro busca también por nombre de tarjeta y abre la sección donde está |
| Crear una pestaña o una sección | «+ Pestaña» arriba; «+ Sección» en la fila o la columna de cada pestaña |

Detalles:

- No hay tablas ni rutas nuevas: usa las de grupos (`POST /groups`, `PUT /groups/:id`, `PUT /groups/reorder`), la de subgrupos y, para las tarjetas, las de servicios y widgets (una petición por tarjeta enviada). Cada movimiento se calcula en `frontend/lib/organizer.ts` como el orden nuevo de todos los grupos y, si cambia, el padre de uno.
- Los cambios se ven al momento; si el servidor rechaza uno, el panel vuelve a cargar lo que tiene el servidor.
- Los widgets que son sección propia (función 22) aparecen bajo su pestaña con la etiqueta «widget». Se ordenan desde el diseño de su pestaña, no desde aquí.
- El arrastre usa el del navegador, que no funciona con el dedo: en pantallas táctiles, la vista de lista y sus desplegables.

### 24. Barra de pestañas

Con muchas pestañas, la fila de siempre se corta y hay que desplazarla. En modo edición, el menú «Panel» de la barra de edición elige cómo se colocan:

| Opción | Qué hace |
|---|---|
| En varias filas (por defecto) | Las pestañas que no caben bajan de línea: siempre se ven todas |
| Barra lateral | Una lista a la izquierda de las tarjetas. En pantallas de menos de 1024 px se coloca arriba, en varias filas |
| Una fila | La del autor: una línea que se desplaza |

En las dos primeras:

- Cada pestaña lleva el color de su grupo, en negrita, y enseña cuántas tarjetas tiene (contando las de sus secciones).
- **En modo edición** la barra tiene dos niveles, para no mezclar grupos y secciones. Arriba, solo los grupos con pestaña propia. Las secciones del grupo abierto van aparte, en píldoras pequeñas de borde discontinuo: en una línea propia rotulada «Secciones de…», o colgando de su grupo en la barra lateral. Al elegir una sección, su grupo queda marcado como abierto. «Una fila» conserva una pestaña por grupo, todas iguales, como el autor. La elección se guarda en el navegador (`localStorage`), así que cada equipo puede tener la suya. Las pestañas se siguen reordenando y recibiendo tarjetas arrastradas igual que antes.

### 25. Barra de edición

Las funciones 22 a 24 se fueron sumando al modo edición cada una con sus botones: los del autor en la cabecera, una fila suelta encima de las pestañas, la barra del diseño libre y un lápiz y una papelera en cada pestaña. En la vista de pestañas, el modo edición tiene ahora una sola barra, encima de las pestañas, con tres menús según sobre qué actúan:

| Menú | Qué hay |
|---|---|
| «+ Añadir» | Servicio, widget, nota (solo en una pestaña con diseño libre), sección dentro de la pestaña abierta y pestaña nueva |
| «Esta pestaña» | El diseño libre de la pestaña: activarlo o, si lo tiene, plantilla, altura de fila, columnas, widgets como secciones y quitarlo. Debajo, el grupo: nombre, color y estilo de mosaico, y eliminarlo (el grupo por defecto no se elimina) |
| «Panel» | Lo que afecta a todas las pestañas: el organizador (función 23) y la colocación de la barra de pestañas (función 24) |

A su derecha, «Deshacer» y «Rehacer», y al final el botón de ayuda («?») y «Listo», siempre en el mismo sitio.

- Con una sección abierta, el segundo menú se llama «Esta sección» y edita o elimina el grupo de la sección. El diseño libre es de la pestaña: ahí el menú lo dice y no lo ofrece.
- Las pestañas ya no llevan lápiz ni papelera, ni el «+» al final de la tira: se editan desde «Esta pestaña» y se crean desde «+ Añadir». Se siguen reordenando y recibiendo tarjetas arrastradas.
- «Deshacer» y «Rehacer» son los del diseño libre (hasta 50 pasos). En una pestaña sin diseño están apagados: no hay nada que deshacer.
- Los menús se cierran al elegir, con `Esc` o al pulsar fuera. Los ajustes del diseño y la colocación de las pestañas dejan el menú abierto, para probar varios seguidos.
- **Ayuda:** la primera vez, bajo la barra aparecen cuatro pistas de cómo se mueve, se cambia de tamaño y se edita una tarjeta, distintas según la pestaña tenga diseño libre o no. «Entendido» las cierra y el navegador lo recuerda (`localStorage`); «?» las vuelve a mostrar.
- Los controles del diseño los sigue dibujando el propio diseño (`LayoutBoard`), dentro de los huecos que le deja la barra (`components/personal/EditBar.tsx`); no hay datos ni rutas nuevas.
- **Con fondo de pantalla y tarjetas desenfocadas** (Ajustes → Apariencia): cada tarjeta es entonces una capa propia y lo que va después en la página se dibuja encima de lo anterior. La barra va levantada sobre el resto (`z-30`) para que sus menús se abran por encima de la ayuda, las pestañas y las tarjetas. Los rótulos de sección y los mosaicos que van directamente sobre la página (iconos, estado, píldoras) llevan la superficie de tarjeta cuando hay fondo, como los del autor.
- **Dónde no cambia nada:** sin pestañas (agrupación desactivada o vista por secciones) y en un tablero ajeno compartido se conserva la cabecera del autor («Añadir widget», «Añadir servicio», «Listo»). En la vista de lista con pestañas la barra está, sin la parte del diseño.

### 26. Fondo con el color del grupo

Detrás de la pestaña abierta, la página lleva un degradado en diagonal hecho con el color de su grupo: una sombra profunda de ese color, el color, un color que combina con él y un final claro. Al cambiar de pestaña, los colores se funden de uno a otro en medio segundo.

- **Dónde se elige:** modo edición → «Panel» → «Fondo». Viene activado, con contraste. Es una elección de este navegador (`localStorage`, clave `nimbus-group-backdrop`), como la barra de pestañas.

| Opción | El color que acompaña al del grupo |
|---|---|
| Color del grupo, con contraste | Uno lejano en la rueda de color (135°): del violeta al ámbar, del azul al naranja, del rojo al azul. Los colores fríos acaban en uno cálido y los cálidos en uno frío; nunca rojo con verde. |
| Color del grupo, con un vecino | Uno cercano (50°): del rojo al ámbar, del azul al púrpura. |
| Solo el color del grupo | Ninguno: del tono oscuro al claro del mismo color. |
| Ninguno | Sin degradado: el fondo de pantalla de Ajustes → Apariencia, si lo hay. |

- **Qué color manda:** el del grupo de la pestaña, también mientras se mira una de sus secciones. Un grupo gris da un degradado gris. Sin pestañas (agrupación desactivada o vista por secciones) no hay degradado.
- **Tema claro y oscuro:** cada uno tiene sus cuatro colores, oscuros bajo el tema oscuro y pálidos bajo el claro, para que el texto de las tarjetas se siga leyendo. Se calculan en OKLCH (`frontend/lib/group-backdrop.ts`), donde dos colores con la misma luminosidad se ven igual de claros sea cual sea su tono.
- **Tarjetas:** si son opacas, pasan a verse translúcidas (60 %) y con desenfoque (12 px) mientras hay degradado, o no se vería. Si ya se había elegido una opacidad menor del 100 % en Ajustes → Apariencia, se respeta la elegida. Los rótulos y mosaicos que van directamente sobre la página llevan la superficie de tarjeta, igual que con un fondo de pantalla.
- **Con fondo de pantalla:** el degradado ocupa su lugar en el panel; en el resto de páginas (ajustes, métricas) sigue el fondo de pantalla.
- **Cómo está hecho:** `components/personal/GroupBackdrop.tsx` solo pone los ocho colores y el atributo `data-group-backdrop` en `<html>`, y los quita al salir del panel; `styles/globals.css` dibuja el degradado en la capa del fondo de pantalla. No hay datos ni rutas nuevas, y el contexto de tema del autor no se toca.
- **Límites:** al cargar la página el degradado aparece cuando el panel ya tiene sus grupos, no antes. No se guarda en el servidor: en otro navegador hay que elegirlo otra vez. No hay degradado por sección ni se puede escoger un segundo color a mano.

### 27. Cuentas de acceso

Para quien entra en cada servicio con un correo distinto: el panel dice con cuál. Cada cuenta es **un correo y un color**, sin etiqueta. **No se guarda ninguna contraseña, ni cómo se entra**: para eso está el gestor de contraseñas.

- **El índice:** modo edición → «Panel» → «Cuentas de acceso…». Se añaden, se cambian y se quitan los correos; al lado de cada uno, cuántos servicios lo usan. El mismo correo no puede estar dos veces. Al quitar una cuenta, sus servicios se quedan sin ninguna. Hasta 50.
- **Servicio a servicio:** en el formulario de cada servicio o marcador (el lápiz de su tarjeta, o al crearlo) hay un desplegable «Cuenta de acceso» con los correos del índice. Se guarda al guardar el servicio. También está en la página del servicio, donde se guarda al elegir.
- **Un grupo entero:** en el diálogo del índice, «O dar una a un grupo entero» da una cuenta (o ninguna) a todos los servicios de una pestaña o sección; una pestaña incluye sus secciones. Por MCP, `assign_login_account` (función 20).
- **Dónde se ve:** en todos los estilos menos el dock. Donde cabe una línea de texto, un **marco** con el punto del color de la cuenta, el correo y, al final, el botón que lo copia; donde no cabe, **el botón solo**, con el correo como texto emergente.

| Estilo | Qué muestra |
|---|---|
| Tarjeta estándar (2x1) | El marco, en la línea de la descripción (la sustituye) |
| Tarjeta grande (2x2) | El marco con la palabra «Copiar», en el sitio de la dirección web |
| Detalle, destacada, banner, acciones | El marco con «Copiar» |
| Lista, compacta ancha | El marco, a la derecha, con el 45 % del ancho como mucho |
| Tarjeta pequeña (1x1), iconos | El botón solo, en la esquina superior izquierda |
| Chips, píldora, estado, monitor, compacta estrecha, tabla | El botón solo, junto al nombre o el estado |
| Dock | Nada: es solo el icono |

- **Copiar:** el marco y el botón están dentro del enlace de la tarjeta y no lo abren. Durante segundo y medio dicen «Copiado». Necesita HTTPS (o `localhost`): en una página HTTP el navegador no deja copiar y dice «No se pudo copiar». En modo edición el marco se ve pero no se pulsa, y el botón solo no se muestra, para no estorbar al mover.
- **Quién las ve:** solo su dueño. La ruta devuelve siempre las cuentas de quien pregunta, así que quien mira un tablero compartido, o el invitado de la red local (función 2), no recibe los correos del dueño. Un token de API con `read:services` sí las lee: son las del dueño del token.
- **Cómo se guardan:** un documento JSON por usuario en la tabla `login_accounts` (migración `900008`), que solo leen la página y las herramientas MCP: `{"v":1,"accounts":[{"id","email","color"}],"services":{"<id del servicio>":"<id de la cuenta>"}}`. Una cuenta puede llevar además `name`, de cuando tenían etiqueta o puesta por MCP: se conserva, pero el panel ni la pide ni la enseña. Lo lee con cuidado `frontend/lib/login-accounts.ts`: lo que no es una cuenta se descarta y un servicio que apunta a una cuenta que no existe se queda sin ella. Los servicios borrados se limpian del documento al guardar desde el diálogo.
- **Límites:** una cuenta por servicio. El documento se guarda entero: dos navegadores que cambian cuentas a la vez se pisan (gana el último). No se exporta con la copia de seguridad del panel del autor ni viaja en la importación. En los sitios estrechos un correo largo se recorta; entero se ve al pasar el ratón. Si al guardar un servicio falla el guardado de su cuenta, el servicio queda guardado y la cuenta no, sin aviso en el formulario.

### 28. Uso de Claude

Lo que una organización ha gastado en la **API de Claude**, sacado de la Admin API de Anthropic. Son dos piezas: la integración **Claude (Anthropic)**, que guarda la clave, y el widget **Uso de Claude**, que enseña el informe.

- **Qué hace falta:** una clave de administrador (`sk-ant-admin…`), que no es una clave de API normal. La crea en la consola de Claude un miembro con rol de administrador, y solo existe para cuentas con **organización**: una cuenta individual tiene que crear antes la organización en los ajustes de la consola. Una clave de API normal no sirve.
- **Qué no cubre:** los límites de sesión y de semana de los planes **Pro y Max** no tienen API; el widget solo ve el uso de la API de la organización. Claude Code usado con la suscripción tampoco aparece.
- **La integración:** Ajustes → Integraciones → «Claude (Anthropic)». URL `https://api.anthropic.com`, la clave en «API key». La clave se guarda cifrada en el servidor, como la de cualquier integración, y no vuelve al navegador. El cliente con el que se conecta solo deja hacer `GET`: con esa clave Nimbus no puede cambiar nada en Anthropic ni llamar a un modelo. En una tarjeta (enlazando la integración a un servicio, por ejemplo el marcador de la consola) da tres cifras: gasto de 30 días, gasto del último día y tokens.
- **El widget:** Añadir widget → «Uso de Claude», eligiendo la integración. Enseña el gasto del periodo, el del último día, la media diaria y los tokens; una barra por día; el reparto por modelo y por tipo de token (entrada, salida, lecturas y escrituras de caché); los tokens gastados con cada clave (solo el nombre de la clave, nunca la clave ni su pista); los límites por minuto (peticiones, tokens de entrada y de salida) de las familias de modelos que se han usado en el periodo, con un botón para ver todas; y Claude Code de los últimos 7 días (sesiones, líneas, commits, coste estimado). El periodo es de 7, 14 o 30 días, y las claves, los límites y Claude Code se pueden ocultar: cada uno que se oculta son peticiones que no se hacen.
- **Una vez al día:** Anthropic cierra el coste por día (UTC), así que el informe acaba siempre en la última medianoche UTC y no incluye el día en curso. El widget y la integración se actualizan **cada 24 horas** contadas desde la última lectura; lo leído se guarda en la base de datos y es lo que ve el panel entre una lectura y la siguiente. También se lee al arrancar el servidor, al editar el widget o la integración, y al pulsar «Actualizar widget» en modo edición. En la integración el intervalo se puede bajar hasta una hora; menos no deja.
- **Cuántas peticiones:** con todo a la vista, cada lectura del widget son 12 peticiones a Anthropic (organización, uso, coste, claves, límites y siete de Claude Code, una por día), todas a la vez. La integración, si alimenta una tarjeta, son 3 más.
- **Probar la conexión:** la prueba de la integración lee la organización y un día de cada informe (uso y coste), que es lo que luego necesita el widget: una clave que entra en la organización pero no puede leer los informes falla ya en la prueba. Un rechazo dice qué ruta lo dio, con qué código y lo que respondió Anthropic; si la clave no empieza por `sk-ant-admin`, avisa de que parece otra clase de clave.
- **Si algo falla:** el uso y el coste son el informe; si uno de los dos falla, el widget avisa del error y conserva lo último que leyó. No lo reintenta hasta la lectura siguiente, 24 horas después (y tras tres fallos seguidos, cada cinco días): para no esperar, «Actualizar widget». Las claves, los límites y Claude Code son extras: si uno falla, el resto se muestra y una línea al pie dice cuál no se pudo leer.
- **Tamaño:** se adapta al sitio que tenga. En una tarjeta pequeña se ven las cifras y lo demás se alcanza desplazando; con diseño libre (función 22) y «cada widget en su sección», a todo el ancho de la pestaña queda como un panel a dos columnas.
- **Límites:** usa las rutas `usage_report/messages` y `cost_report`, que Anthropic ya llama antiguas (hay otras nuevas, en beta, bajo `/analytics`). El coste se lee como **céntimos** en texto decimal, que es lo que dice la guía de Anthropic y lo que confirman las cifras reales. El límite de tokens de entrada de los modelos nuevos es el «cache aware» (`input_tokens_per_minute_cache_aware`, que no cuenta las lecturas de caché); la tabla enseña ese cuando no hay el otro. El uso de Priority Tier no entra en el coste. Los nombres de modelo se escriben a partir de su identificador (`claude-sonnet-5-5` → «Sonnet 5.5»). Quien ve un tablero compartido ve también el widget y sus cifras, como cualquier otro widget.

### 29. Railway de un vistazo

Un espacio (workspace) de Railway entero en un widget, leído de su API pública (GraphQL) a través de la integración **Railway**, que guarda el token. Solo envía consultas, nunca cambios, y no llama a los servicios: uno dormido sigue dormido.

- **Qué hace falta:** un **token de cuenta** de Railway, que se crea en la página de tokens de la cuenta eligiendo «No workspace». Con él la integración pregunta por los espacios de la cuenta y usa el primero; si hay varios, o si el token es de espacio, se pone su **Workspace ID** en la integración. Un token de proyecto no sirve.
- **La integración:** Ajustes → Integraciones → «Railway», URL `https://backboard.railway.com`, el token en «Token». Sin más opciones cubre todos los proyectos; con **Project ID** queda limitada a uno, como antes.
- **El widget:** Añadir widget → «Railway», eligiendo la integración. Enseña lo gastado en el periodo de facturación y la factura estimada a su cierre, cuántos servicios hay y cuántos tienen el último despliegue fallido o caído; el coste por recurso (CPU, memoria, red de salida, volúmenes, copias); y cada proyecto con su coste y sus servicios: estado del último despliegue, fecha y coste. Los proyectos van del más caro al más barato. El uso de proyectos ya borrados, que sigue contando en el periodo, sale en una línea aparte.
- **El estado:** es el del despliegue más reciente de cada servicio en sus entornos estables; los entornos efímeros (los de un PR) no cuentan. Activo, dormido, fallido, caído, compilando, desplegando, en cola, pendiente de aprobar, retirado, omitido o sin desplegar.
- **El coste:** «Gastado hasta hoy» es la cifra de Railway (`currentUsage`). El coste por proyecto, servicio y recurso se calcula aquí: el uso medido por los **precios de lista** de Railway, los mismos que lleva su CLI (20 $ por vCPU y mes, 10 $ por GB de memoria y mes, 0,05 $ por GB de salida, 0,15 $ por GB de volumen y mes). La factura estimada es la previsión de uso de Railway a esos precios, más lo que la cifra de Railway lleve de más sobre el uso medido (la cuota del plan). No resta créditos ni descuentos. Si Railway cambia precios, hay que cambiarlos en `integrations/railway.go`.
- **Sin coste:** en el widget se puede apagar «Coste del periodo», y son tres peticiones menos. Si el token no puede ver la facturación, el widget lo dice y enseña el resto.
- **Cada cuánto:** cada 15 minutos si no se elige otra cosa (función 30; 5 como mínimo). Una lectura del widget son cuatro peticiones con coste y una sin él, más una la primera vez para saber el espacio; la integración, si alimenta una tarjeta, dos más. El plan más pequeño de Railway deja cien peticiones por hora.
- **Límites:** hasta cien proyectos. Un servicio con varios entornos estables enseña solo su despliegue más reciente. La fecha es la de creación del despliegue.

### 30. Cada cuánto se actualiza un widget

El diálogo de un widget que el servidor lee (el tiempo, RSS, FRED, uso de Claude, Railway…) tiene un desplegable **«Actualizar cada»**: 1, 5 o 15 minutos, 1 o 6 horas, o una vez al día. Solo ofrece los ritmos que el tipo admite (el de Claude no baja de una hora; el de Railway, de cinco minutos) y, si el widget tiene otro puesto por la API, lo conserva en la lista. Sin tocarlo, un widget nuevo nace con el ritmo de su tipo y uno existente guarda el suyo: el diálogo solo envía el ritmo cuando se elige. Los widgets que no leen nada del servidor (nota, reloj, marcadores) no lo tienen.

Con un ritmo largo, lo que cambie entre lecturas no se ve hasta la siguiente: en Railway, un despliegue caído. «Actualizar widget», en el menú del widget en modo edición, fuerza una lectura.

### 31. Proxmox de un vistazo

Un nodo o un clúster de Proxmox en un widget. No trae integración nueva: usa la **Proxmox VE** del autor, que guarda el token, y lee lo mismo que ella (`/cluster/resources`, más la versión), pero conserva el detalle.

- **Qué hace falta:** un token de API de Proxmox con el rol **PVEAuditor** sobre `/` (solo lectura). En Proxmox: Datacenter → Permissions → API Tokens → Add; después, en Permissions → Add → API Token Permission, ruta `/`, ese token y el rol PVEAuditor. Con «Privilege Separation» marcado el token no hereda los permisos del usuario: sin ese segundo paso no ve nada.
- **La integración:** Ajustes → Integraciones → «Proxmox VE», URL `https://<host>:8006`, y en «Token» el texto `USUARIO@REINO!IDTOKEN=SECRETO`. Si el certificado de Proxmox es de una CA propia que el contenedor de Nimbus no conoce, la prueba falla con un error de certificado: o se le da la CA al contenedor, o se apaga «Verificar certificado TLS» en esa integración.
- **El widget:** Añadir widget → «Proxmox», eligiendo la integración. Enseña cuántas máquinas virtuales y contenedores hay en marcha; de cada nodo, CPU, memoria y disco raíz con su barra; cada máquina y contenedor con su ID, estado, CPU y memoria (lo que no está en marcha dice su estado en vez de ceros, y lo que tiene un bloqueo, como una copia en curso, lo lleva en una etiqueta); y cada almacenamiento con lo lleno que está. Las barras pasan a ámbar al 75 % y a rojo al 90 %. Las plantillas no se listan. Un almacenamiento compartido sale una vez, no una por nodo.
- **Opciones:** ocultar lo que está parado (los recuentos siguen contando todo) y ocultar el almacenamiento. La opción «Node» de la integración limita también el widget a ese nodo.
- **Cada cuánto:** cada minuto si no se elige otra cosa (función 30; 15 segundos como mínimo). Son dos peticiones al propio Proxmox.
- **Límites:** solo lee; para arrancar o parar máquinas está la función 18. La CPU de un invitado es la parte de sus propios núcleos que usa. El disco de las máquinas virtuales no se enseña: Proxmox no lo da en esa lista. Hasta 500 invitados y 100 almacenamientos.

### 32. Trakt de un vistazo

Un perfil **público** de Trakt en un widget: lo que ve cualquiera que abra la página del perfil, leído por la API de Trakt con el Client ID de una app y nada más. Nimbus no inicia sesión en Trakt, así que no guarda ningún token de usuario ni puede marcar nada como visto.

- **Qué hace falta:** una app de API de Trakt, que es gratis (trakt.tv → Settings → Your API Apps; Trakt pide tener una cuenta de GitHub verificada enlazada). De la app solo se usa el **Client ID**; el secreto no hace falta. Y el perfil en público (Settings → Privacy): con un perfil privado Trakt pide iniciar sesión y la integración lo dice tal cual.
- **La integración:** Ajustes → Integraciones → «Trakt». URL `https://api.trakt.tv`, el Client ID en «API key» y, en «Username», el nombre que sale en la dirección del perfil (`trakt.tv/users/NOMBRE`). El cliente solo deja hacer `GET`. En una tarjeta da dos cifras: pendientes y reproducciones.
- **El widget:** Añadir widget → «Trakt», eligiendo la integración. Enseña los **próximos episodios** (el siguiente de cada serie vista, por fecha, con día y hora en la zona del navegador), **lo último visto**, los **pendientes** (la watchlist, lo añadido más recientemente primero, con el total), los **totales** (episodios y películas vistos, contando reproducciones, y series) y las **tendencias** de Trakt (lo que más gente está viendo). Cada título enlaza a su página en Trakt.
- **Galería o listas:** por defecto cada título sale con su carátula, en filas como una galería: el episodio sobre la carátula y la fecha debajo. Apagando «Carátulas» en el widget son listas de texto, como al principio, y no se descarga ninguna imagen.
- **Opciones:** la longitud de las listas (de 3 a 15 filas; 6 si no se dice) qué partes se ven y si hay carátulas. Una parte oculta no se pide.
- **Cada cuánto:** cada hora si no se elige otra cosa (función 30; 15 minutos como mínimo). La primera lectura es una petición por serie vista, más una docena; después casi todas se ahorran, porque lo que Trakt dijo de cada serie se guarda en memoria medio día (o hasta que el episodio se emite, si es antes). Nunca más de seis peticiones a la vez, de las 500 cada cinco minutos que Trakt permite. Al reiniciar Nimbus esa memoria se pierde y la primera lectura vuelve a ser completa.
- **Límites:**
  - **Los próximos episodios salen de las series vistas**, no de las que solo están en pendientes: el calendario personal de Trakt, que incluye las dos, exige iniciar sesión. Sin él se pregunta serie por serie, a las 200 vistas más recientemente como mucho. Con muchas series la primera lectura puede no acabar a tiempo y decir que no pudo leer los próximos episodios; lo ya respondido queda guardado y la siguiente lectura termina el resto.
  - **Los totales cuentan reproducciones.** Un episodio visto dos veces cuenta dos, así que la cifra puede ser algo mayor que la de episodios distintos que enseña Trakt en el perfil.
  - **Las horas vistas son de Trakt VIP.** Las estadísticas de Trakt solo existen para cuentas VIP (al resto les responde ceros); con una cuenta VIP el widget añade el tiempo visto, y sin ella se queda en los recuentos, que salen del historial.
  - **Las carátulas son una copia propia.** Trakt no permite que otra web cargue sus imágenes directamente y pide que cada app guarde su copia, así que Nimbus descarga cada carátula una vez, la guarda en `uploads/trakt-posters` (el volumen de subidas) y la sirve él. Un título nuevo cuesta dos peticiones la primera vez que aparece y ninguna después. Si una carátula no existe o falla, el título sale con un marco vacío y no se vuelve a intentar hasta pasado medio día. Una carátula que ningún informe usa en 45 días se borra.
  - Los títulos salen como los tiene Trakt, normalmente en inglés.
  - Si una parte falla (por ejemplo, por el límite de peticiones) el widget enseña el resto y dice cuál no pudo leer; si fallan todas, da el error.
  - IMDb no tiene un panel equivalente: su API oficial es de pago y a un precio de empresa.

### Rutas nuevas de la API

| Ruta | Para qué |
|---|---|
| `GET /api/v1/services/checks`, `/tags`, `/releases` y `GET /api/v1/groups/parents`, `/layouts` | Listados para el panel. Con `?board=<id>` de un tablero compartido por otro, lo que hay en ese tablero. |
| `GET`/`PUT /api/v1/services/:id/checks` | Tipo, destino, intervalo y códigos |
| `PUT /api/v1/services/:id/maintenance`, `PUT /api/v1/services/maintenance` | Mantenimiento de uno o de todos (`{"minutes": 60}`; 0 lo termina) |
| `PUT /api/v1/services/:id/tags` | Etiquetas |
| `PUT /api/v1/services/:id/release`, `POST …/release/seen` | Repositorio seguido y «vista» |
| `PUT /api/v1/groups/:id/parent` | Subgrupo |
| `PUT`/`DELETE /api/v1/groups/:id/layout` | Guardar o quitar el diseño libre de una pestaña (el cuerpo del `PUT` es el documento) |
| `GET`/`PUT /api/v1/login-accounts` | Las cuentas de acceso de quien llama (el cuerpo del `PUT` es el documento entero) |
| `POST /api/v1/integrations/:id/actions/:action` | Ejecutar una acción (solo con sesión, no con token) |
| `GET /api/v1/trakt/posters/:fichero` | Una carátula de las que guarda el widget de Trakt. Pública, como los iconos: solo sirve ficheros con el nombre que el widget escribe (`movie-123.webp`, `show-45.jpg`) |
| `GET`/`POST /api/v1/guest/session` | Acceso de invitado |

### Qué está probado y qué no

Las pruebas automáticas (GitHub Actions, con PostgreSQL de verdad para las migraciones) cubren toda la lógica. **Las integraciones solo se han probado contra servidores simulados**, escritos a partir de la documentación de cada API: Technitium, NetAlertX, What's Up Docker, Plex, Railway, n8n, FRED, Raindrop y Proxmox pueden necesitar un ajuste al conectarlas con las instancias reales. Lo mismo vale para el acceso de invitado detrás de Caddy.

Del MCP (función 20), las pruebas automáticas recorren el camino entero con un cliente MCP real y un token: herramientas, permisos y las peticiones que salen hacia la API. La API de esas pruebas es una de mentira que responde como la real; **contra la API real, en un Nimbus en marcha, no está probado** hasta desplegarlo. La configuración de Claude Desktop y de Claude Code sigue la documentación de esas herramientas y tampoco está probada aquí. Las herramientas de widgets tienen pruebas con los tipos y la validación de verdad y un servicio simulado, y una prueba con un cliente MCP real. Ese paquete no compila en el entorno donde se escribe (le faltan dependencias), así que quien lo comprueba es el CI; **contra el panel real** se prueban al desplegar.

Del diseño libre (función 22), las pruebas automáticas cubren la aritmética, el guardado y el manejo con teclado y botones. Los gestos con el ratón (arrastrar, tirar de esquinas y bordes) dependen de medidas reales de pantalla: están probados a mano en Chrome con el componente y las tarjetas reales, no en GitHub Actions. Lo mismo la barra de edición (función 25): las pruebas automáticas cubren qué ofrece cada menú y qué hace; que los menús queden por encima de las pestañas y quepan en una pantalla de móvil está comprobado a mano en Chrome. Los arrastres entre secciones y hacia la barra de pestañas (los del diseño y los del panel) están comprobados en Chrome con el panel entero y un servidor simulado en memoria; las pruebas automáticas cubren a qué grupo va la tarjeta y el deshacer, no el gesto. Del widget de Trakt (función 32), las rutas, las cabeceras y los campos están tomados de los contratos que Trakt publica en su repositorio `trakt/trakt-api`; las pruebas automáticas van contra un servidor simulado con esas formas. **Contra la API real está probado desde el 8-12-2026** con un perfil público: historial, totales y tendencias responden como se esperaba, y las reproducciones de episodios y películas suman lo que Trakt da en el perfil. Esa primera lectura enseñó dos cosas que el simulado no decía y que están corregidas: Trakt da las series vistas de cien en cien, y con solo las veinte últimas se quedaban fuera series que sí tenían episodio programado. La lista de pendientes de ese perfil está vacía, así que el orden en que llega sigue sin comprobar con datos reales. Las carátulas están probadas contra un servidor simulado (descarga, tipos de imagen, tamaño máximo, servidores que no son de Trakt, caducidad) y la galería está mirada en Chrome con imágenes de ejemplo; **contra la API real, que Trakt devuelva la dirección de la carátula con `extended=images` y que su servidor de imágenes la entregue, no está probado** hasta desplegarlo. Cómo se ve en cada tamaño, en claro y en oscuro, está mirado en Chrome con datos de ejemplo. Del widget de Proxmox (función 31), los campos son los de `/cluster/resources`, que la integración del autor ya leía; las pruebas automáticas van contra un servidor simulado. **Contra un Proxmox real está probado desde el 8-12-2026** con un token con el rol PVEAuditor: Proxmox VE 9.2, un nodo, tres máquinas virtuales, ocho contenedores y cuatro almacenamientos. Del widget de Railway (función 29), las consultas son las que usa el CLI oficial de Railway para `railway usage` y los campos están comprobados contra el esquema GraphQL que ese CLI trae; las pruebas automáticas van contra un servidor simulado con esas formas. **Contra la API real está probado desde el 8-12-2026** con un token de cuenta: cuatro proyectos y dieciocho servicios, y la suma de los costes por proyecto y por recurso coincide con la cifra de Railway. Del uso de Claude (función 28), la integración está escrita a partir de la documentación de la Admin API y probada contra un servidor simulado que responde con sus formas. **Contra la API real está probada desde el 8-12-2026** con una clave de administrador: organización, uso, coste, claves y límites responden como se esperaba, y el coste cuadra con los tokens por el precio del modelo, así que la lectura en céntimos es correcta. Claude Code no devolvió datos (no hay uso con clave de API), de modo que esa parte sigue probada solo contra el simulado; cómo se ve el widget en cada tamaño, en claro y en oscuro, está mirado en Chrome con datos de ejemplo. De las cuentas de acceso (función 27), las pruebas automáticas cubren el documento, el guardado, el diálogo, las tarjetas y las herramientas MCP; que el botón de copiar no abra el servicio y que la fila quepa en la tarjeta de detalle está comprobado en Chrome con el panel entero y un servidor simulado. Del fondo con el color del grupo (función 26), las pruebas automáticas cubren los colores que se calculan y cuándo se ponen y se quitan; cómo se ve, el fundido entre pestañas y que el texto se lea, está mirado a mano en Chrome, en tema claro y oscuro.

## Desplegar

`docker-compose.personal.yml` levanta el Nimbus del homelab: proyecto `nimbus`, contenedores `nimbus` y `nimbus-db`, puerto 3000, detrás de Caddy en `https://nimbus.home.arpa`. Hasta el 17 de diciembre de 2026 corría como beta (proyecto `nimbus-beta`, puerto 3002) junto a la imagen oficial; el paso de una cosa a la otra está más abajo.

Las migraciones solo van hacia delante: antes de actualizar, copia de la base de datos.

Actualizar tras una compilación nueva (Shell del host de Proxmox):

```bash
pct exec 113 -- sh -c 'docker exec nimbus-db pg_dump -U nimbus -d nimbus -Fc > /root/nimbus-antes.dump'
pct exec 113 -- docker compose -f /opt/stacks/nimbus/compose.yaml pull
pct exec 113 -- docker compose -f /opt/stacks/nimbus/compose.yaml up -d
```

Qué hay que copiar para no perder nada: la base de datos **y** el volumen `nimbus_uploads_data`. En ese volumen están los iconos, las carátulas y, si no se definen en el `.env`, las claves `JWT_SECRET` y `ENCRYPTION_KEY` (`.secrets/generated.env`); sin la segunda no se recuperan las credenciales de las integraciones.

### De beta a instancia única (17-12-2026)

Los datos del beta se copian a volúmenes nuevos con el nombre definitivo. Los del beta no se tocan hasta el final, así que volver atrás es parar un stack y arrancar el otro. Un comando cada vez, en la Shell del host:

```bash
# 0. Red de seguridad: instantánea del LXC y copia de las dos bases de datos
pct snapshot 113 antes-nimbus-unico
pct exec 113 -- sh -c 'docker exec nimbus-beta-db pg_dump -U nimbus -d nimbus -Fc > /root/nimbus-beta.dump'
pct exec 113 -- sh -c 'docker exec nimbus-db pg_dump -U nimbus -d nimbus -Fc > /root/nimbus-antiguo.dump'

# 1. Parar los dos. Del antiguo se borran también los volúmenes (-v): sus nombres
#    son los que va a usar el nuevo
pct exec 113 -- docker compose -f /opt/stacks/nimbus-beta/compose.yaml down
pct exec 113 -- docker compose -f /opt/stacks/nimbus/docker-compose.yml down -v
pct exec 113 -- mv /opt/stacks/nimbus /opt/stacks/nimbus-antiguo

# 2. Comprobar que solo quedan los volúmenes del beta. Si sale alguno que empiece
#    por "nimbus_", parar aquí: es del antiguo y el nuevo lo heredaría
pct exec 113 -- sh -c 'docker volume ls -q | grep -i nimbus'

# 3. Carpeta nueva con el compose de esta rama y el .env del beta
curl -fsSL https://raw.githubusercontent.com/IsmaTron/Nimbus/personal/docker-compose.personal.yml -o /root/nimbus-compose.yaml
pct exec 113 -- mkdir -p /opt/stacks/nimbus
pct push 113 /root/nimbus-compose.yaml /opt/stacks/nimbus/compose.yaml
pct exec 113 -- sh -c 'if [ -f /opt/stacks/nimbus-beta/.env ]; then cp -a /opt/stacks/nimbus-beta/.env /opt/stacks/nimbus/.env && sed -i "s#nimbus-beta.home.arpa#nimbus.home.arpa#g" /opt/stacks/nimbus/.env; fi'

# 4. Crear contenedores y volúmenes sin arrancar, y copiar los datos del beta.
#    La copia de la base de datos se niega si el volumen de destino no está vacío
pct exec 113 -- docker compose -f /opt/stacks/nimbus/compose.yaml create
pct exec 113 -- docker run --rm -v nimbus-beta_postgres_data:/from:ro -v nimbus_postgres_data:/to alpine sh -c '[ -z "$(ls -A /to)" ] && cp -a /from/. /to/ && echo copiado || echo "DESTINO NO VACIO: no se ha copiado nada"'
pct exec 113 -- docker run --rm -v nimbus-beta_uploads_data:/from:ro -v nimbus_uploads_data:/to alpine sh -c 'cp -a /from/. /to/ && echo copiado'

# 5. Arrancar y mirar
pct exec 113 -- docker compose -f /opt/stacks/nimbus/compose.yaml up -d
pct exec 113 -- docker compose -f /opt/stacks/nimbus/compose.yaml ps
```

`nimbus.home.arpa` ya apuntaba en Caddy a `192.168.1.23:3000`, así que no hay que tocar ese bloque. Comprobar en `https://nimbus.home.arpa`: inicio de sesión, pestañas, paneles (Claude, Railway, Proxmox, Trakt) y carátulas.

Volver atrás, si algo falla:

```bash
pct exec 113 -- docker compose -f /opt/stacks/nimbus/compose.yaml down
pct exec 113 -- docker compose -f /opt/stacks/nimbus-beta/compose.yaml up -d
```

Con eso el beta vuelve a `https://nimbus-beta.home.arpa` tal como estaba. El Nimbus antiguo solo vuelve con `pct rollback 113 antes-nimbus-unico`, que deshace también lo demás hecho en el LXC desde la instantánea.

Después, cuando funcione:

- **Caddy:** quitar el bloque `nimbus-beta.home.arpa` de `/root/Caddyfile`, `pct push`, `caddy validate` y `systemctl reload caddy`.
- **DNS:** borrar el registro `nimbus-beta` en Technitium.
- **Cliente MCP:** cambiar la dirección a `https://nimbus.home.arpa/mcp`. El token sigue valiendo.
- **Avisos:** al crear el beta se apagaron sus webhooks; volver a encenderlos en Ajustes si se usaban.
- **Navegadores y móvil:** hay que iniciar sesión otra vez (la sesión va ligada al nombre) y reinstalar la aplicación desde la dirección nueva.
- **Tailscale:** `nimbus.home.arpa` no lleva `sin_tailscale`. Lo que antes era un panel de enlaces ahora tiene integraciones y acciones; el acceso de invitado ya excluye lo que entra por Tailscale (`LAN_GUEST_EXCLUDE`).

Limpieza, unos días más tarde:

```bash
pct exec 113 -- docker volume rm nimbus-beta_postgres_data nimbus-beta_uploads_data
pct exec 113 -- rm -rf /opt/stacks/nimbus-beta /opt/stacks/nimbus-antiguo /root/nimbus-beta.dump /root/nimbus-antiguo.dump
pct delsnapshot 113 antes-nimbus-unico
```

## Traer los cambios del autor

Antes de fusionar, mirar si el autor cambió la firma de algo que usa el código propio: Git fusiona esos ficheros sin avisar y el fallo solo sale al compilar. En la 2.1.1 pasó con `ServiceRepository.Update`, que usa `move_service` del MCP (`mcpserver.ServiceWriter`). Las pruebas nuevas del autor sobre la vista de pestañas pueden tropezar con lo que la barra de edición añade a la pantalla.

```bash
git remote add upstream https://github.com/Turbootzz/Nimbus.git   # solo la primera vez
git fetch upstream
git checkout personal
git merge upstream/develop      # o upstream/main cuando publique la versión
git push
```
