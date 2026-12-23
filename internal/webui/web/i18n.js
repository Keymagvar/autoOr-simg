// Client-side translations for the page's own static chrome (labels,
// buttons, headings, hints, confirm dialogs, status text, and the
// templates used to render the Scenery block's per-region rows).
//
// Deliberately NOT translated: the Log block (raw structured log lines
// from the Go backend — translating slog output would misrepresent what
// was actually logged), server-generated error strings broadcast over the
// WebSocket (e.g. "mount failed: ..." — real Go error text, not UI copy),
// and scenery region display names (sourced from GitHub release metadata,
// not something this page authors). Translating those would need a
// server-side i18n system of its own; this is a client-only UI-chrome
// translation layer, matching the scope of what was actually asked for.
//
// Each entry is a function(params) so every key — static or templated —
// is called the same way via t(key, params); static entries just ignore
// params.

const SUPPORTED_LANGS = ['en', 'es', 'ru', 'pt', 'el', 'ar', 'zh', 'fr', 'it', 'de'];

// RTL_LANGS drives the one html[dir] flip Arabic needs — applyStaticTranslations
// sets it on every render so load, switch, and reload all stay correct.
// Everything else here is plain translated text in an otherwise-LTR layout
// (labels, numbers, path strings); this is deliberately not a full RTL
// layout pass (mirrored icons/flex order/etc.), just correct text direction.
const RTL_LANGS = ['ar'];

const I18N = {
  en: {
    'status.live_running': () => 'live mode running',
    'confirm.stop_text': () => 'Stop live mode? Squares already built stay in X-Plane; nothing new is built until you press Run.',
    'setup.cache_hint': () => 'Downloaded imagery, reused when a texture is built again. Use a fast local drive.',
    'plugin.offer': () => "The X-Plane plugin isn't installed. This test version logs the order in which X-Plane loads a flight.",
    'plugin.install': () => 'Install',
    'plugin.update': () => 'Update',
    'plugin.remove': () => 'Remove',
    'plugin.later': () => 'Not now',
    'plugin.never': () => "Don't ask again",
    'plugin.missing': () => 'X-Plane plugin not installed',
    'plugin.outdated': () => 'X-Plane plugin update available',
    'plugin.restart': (p) => `Plugin ${p.v} installed: restart X-Plane`,
    'plugin.waiting': () => 'Plugin installed, starts with X-Plane',
    'plugin.inactive': () => 'Plugin installed but not active: restart X-Plane, or enable it in Plugin Admin',
    'plugin.connected': (p) => `Plugin connected (${p.v})`,
    'plugin.removed_running': () => 'Plugin removed, active until X-Plane closes',
    'plugin.unsupported': () => 'No X-Plane plugin for this system yet',
    'plugin.confirm_remove': () => 'Remove the plugin from X-Plane?',
    'flight.heading': () => 'Flight',
    'flight.xp_waiting': () => 'waiting for X-Plane (UDP 49000)',
    'flight.xp_connected': () => 'X-Plane connected',
    'flight.xp_lost': (p) => `X-Plane silent for ${p.s} s`,
    'flight.xp_stopped': () => 'live mode stopped',
    'flight.position': () => 'Position',
    'flight.square': () => 'Square',
    'flight.alt': () => 'Altitude (MSL)',
    'flight.agl': () => 'Height above ground',
    'flight.gs': () => 'Ground speed',
    'flight.track': () => 'Track',
    'flight.squares_heading': () => 'Squares (1°)',
    'flight.other': () => 'no source / failed',
    'flight.textures_heading': () => 'Textures (4096 px)',
    'flight.tex_done': () => 'built / needed',
    'flight.tex_active': () => 'building now',
    'flight.tex_queue': () => 'waiting',
    'flight.tex_near': (p) => `sharp, zoom ${p.z} (${p.m} m/px)`,
    'flight.tex_far': (p) => `low detail, past ${p.km} km`,
    'flight.inset': (p) => `${p.km} km around you`,
    'flight.tex_session': () => 'built this session',
    'flight.tex_session_val': (p) => `${p.n} (${p.d} incomplete, retrying)`,
    'flight.tex_neutral': () => 'grey placeholders',
    'flight.map_empty': () => 'No position yet. Start X-Plane, or press Run.',
    'flight.tip_textures': (p) => `textures ${p.b}/${p.n}`,
    'flight.tip_build': (p) => `mesh built in ${p.s} s`,
    'state.queued': () => 'queued',
    'state.building': () => 'building mesh',
    'state.ready': () => 'ready',
    'state.none': () => 'no source DSF',
    'state.failed': () => 'failed',
    'state.window': () => 'X-Plane loaded area',
    'flight.reload': () => 'Reload scenery in X-Plane',
    'flight.reload_last': (p) => `last reload ${p.time}`,
    'live.auto_reload_label': () => "Reload X-Plane's scenery once when it connected before its area was built",
    'state.route': () => 'flight plan (pre-built)',
    'flight.tip_route': () => 'pre-built for the flight plan (corridor only)',
    'route.label': () => 'Flight plan',
    'route.load': () => 'Load',
    'route.upload': () => 'Upload .fms',
    'route.clear': () => 'Clear',
    'route.none_saved': () => 'no plans saved in X-Plane yet',
    'route.none_loaded': () => 'No flight plan loaded: building around the aircraft, front and sides before the back.',
    'route.info': (p) => `${p.name}: ${p.wp} waypoints, ${p.km} km. Building ${p.sq} squares along it, low detail in a 12 km corridor, sharpened as you fly.`,
    'route.too_big': () => 'that file is too large to be a flight plan',
    'live.heading': () => 'Imagery & generator',
    'live.maptype_label': () => 'Imagery provider',
    'live.maptype_default': () => '(default: BI)',
    'live.zoom_label': () => 'Texture zoom',
    'live.zoom_hint': () => '(16 ≈ 2.4 m per pixel, one 4096 px texture ≈ 10 km; each level up is 4x the downloads and disk)',
    'live.airport_zoom_label': () => 'Airport zoom',
    'live.airport_zoom_hint': () => '(sharper imagery within about 1 km of the runways)',
    'live.airport_zoom_same': () => 'Same as texture zoom',
    'live.textures_label': () => 'Textures',
    'live.textures_full': () => 'Download imagery',
    'live.textures_neutral': () => 'Grey placeholders only (mesh test)',
    'live.ring_label': () => 'Squares built beyond X-Plane\'s area',
    'live.ring_hint': () => '(X-Plane keeps about 4x3 squares loaded; this many more on every side are prepared ahead, plus about 10 minutes along the track)',
    'live.square_workers_label': () => 'Squares built at once',
    'live.texture_workers_label': () => 'Textures built at once',
    'live.fetch_threads_label': () => 'Download threads',
    'live.fetch_threads_hint': () => '(one shared pool of parallel imagery requests)',
    'live.auto_start_label': () => 'Start live mode when the app starts',
    'live.apply_hint': () => 'Saved changes apply the next time live mode starts (Stop, then Run).',
    'stats.packs': () => 'Scenery pack',
    'stats.packs_hint': () => 'Listed at the end of <code>scenery_packs.ini</code>. The first time the packs are created, restart X-Plane once.',

    'guide.content': () => `
<h3>What it does</h3>
<p>autoOr-simg follows your aircraft in X-Plane 12 and builds photo scenery around it as you fly. For each 1° square near the aircraft it takes X-Plane's own Global Scenery mesh, cuts it into 4096 px photo textures, and writes real scenery files into two packs in <code>Custom Scenery</code>: <code>z_xp_live</code> (ground and textures) and <code>y_xp_live_overlays</code> (roads, buildings, forests). No mounting, no prebuilt downloads.</p>
<h3>First run</h3>
<ol>
<li>Set the X-Plane folder in Setup (or press Find X-Plane…) and Save.</li>
<li>Press Run. The packs are created and added to the end of <code>scenery_packs.ini</code>.</li>
<li>Start (or restart) X-Plane once so it lists the new packs.</li>
</ol>
<h3>Flying</h3>
<p>The app asks X-Plane for the aircraft position over UDP on port 49000 by itself; nothing needs to be set in X-Plane's Data Output. The Flight map shows the aircraft, the area X-Plane has loaded (blue box), and every square being built: grey queued, amber building, green ready. Ready squares fill from the bottom as their photo textures arrive; until a texture arrives, X-Plane shows it grey. Squares far behind you are removed.</p>
<h3>Settings</h3>
<p>Texture zoom 16 is about 2.4 m per pixel; every step up is four times the downloads and disk. "Grey placeholders only" builds the mesh without downloading, for testing. Saved changes apply the next time live mode starts (Stop, then Run).</p>
`,
    'status.connecting': () => 'connecting…',
    'status.connected': () => 'connected',
    'status.disconnected': () => 'disconnected — retrying…',
    'status.stopped': () => 'stopped',
    'status.saved': () => 'Saved',
    'status.error': (p) => `Error: ${p.msg}`,
    'status.cache_cleaned': (p) => `Cache cleaned: ${p.n} file(s), ${p.mb} MB freed`,

    'btn.run': () => 'Run',
    'btn.stop': () => 'Stop',
    'btn.shutdown': () => 'Shutdown',
    'btn.restart': () => 'Restart',

    'setup.heading': () => 'Setup',
    'setup.xplane_label': () => 'X-Plane install dir',
    'setup.xplane_hint': () => 'The folder that directly contains <code>Custom Scenery</code>.',
    'setup.cache_label': () => 'Image cache dir',
    'setup.browse': () => 'Browse…',
    'setup.detect_xplane': () => 'Find X-Plane…',
    'setup.detect_xplane_none': () => 'No X-Plane install found automatically — use Browse… instead.',
    'setup.detect_xplane_found': (p) => `Found: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `Found ${p.n} X-Plane installs — pick one.`,
    'setup.detect_xplane_error': (p) => `Couldn't search for X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'Cache size (GB)',
    'setup.clean_cache': () => 'Clean Cache',
    'setup.auto_open_label': () => 'Open browser automatically on startup',
    'setup.save': () => 'Save',
    'setup.save_tooltip': () => 'It saves all configurations',


    'stats.heading': () => 'Stats',
    'stats.process_memory': () => 'Process memory',
    'stats.cache_use': () => 'Image cache',
    'stats.scenery_use': () => 'Scenery textures',
    'stats.free': () => 'Free disk',
    'stats.free_val': (p) => `${p.free} (minimum ${p.min})`,
    'stats.freed': () => 'Freed this session',
    'stats.paused': (p) => `Paused: ${p.why}. Free some space; building resumes by itself.`,
    'stats.horizon': (p) => `Scenery budget full: only textures within ${p.km} km of the aircraft are built.`,
    'live.scenery_budget_label': () => 'Scenery budget (GB)',
    'live.scenery_budget_hint': () => '(photo textures written into the packs; farthest ones are freed first)',
    'live.min_free_label': () => 'Keep free on disk (GB)',
    'live.min_free_hint': () => '(below this, all downloads and building pause)',


    'log.heading': () => 'Log',

    'confirm.yes': () => 'Yes',
    'confirm.cancel': () => 'Cancel',
    'confirm.shutdown_text': () => 'Shut down autoOr-simg completely? This stops mounts and exits the program.',
    'confirm.restart_text': () => 'Restart autoOr-simg now? This stops mounts, then starts a fresh instance immediately.',

    'dirbrowser.up': () => '↑ Up',
    'dirbrowser.select': () => 'Select this folder',
    'dirbrowser.cancel': () => 'Cancel',

    'theme.light': () => 'Light',
    'theme.dark': () => 'Dark',
    'attribution.text': () => 'autoOr-simg is an unofficial Go reimplementation of <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">kubilus1’s AutoOrtho</a> — our thanks to the original project and its author.',

    'guide.tooltip': () => 'Usage Guide',
    'guide.title': () => 'Usage Guide',

    'settings.tooltip': () => 'Settings',
    'settings.heading': () => 'Settings',
    'settings.close': () => 'Close',
    'settings.language_label': () => 'Language',
    'settings.theme_label': () => 'Theme',
    'settings.demo_mode_label': () => 'Demonstration mode',
    'settings.demo_mode_hint': () => 'Redacts your username in the X-Plane/scenery/cache/download path fields and in the Log block — for screenshots and screen recordings. Only changes what is displayed, not the real saved values. Only affects this browser tab, not saved config.',
    'settings.demo_mode_enable': () => 'Enable demonstration mode',
    'settings.background_label': () => 'Background',
    'settings.background_hint': () => 'Pick a photo to show faintly behind the page — panels stay solid, so everything stays readable.',
    'settings.choose_background': () => 'Choose image…',
    'settings.remove_background': () => 'Remove background',
    'settings.opacity_label': () => 'Opacity',
    'settings.background_too_large': () => "Couldn't save that image (too large for browser storage) — try a smaller photo.",
    'settings.mascot_label': () => 'Natalia',
    'settings.mascot_hint': () => 'A little lady in the corner who watches your cursor. Click her for a tip.',
    'settings.mascot_outfit': () => 'Outfit',
    'mascot.outfit_jetfighter': () => 'Jetfighter',
    'mascot.outfit_acrobatic': () => 'Acrobatic',
    'mascot.outfit_airliner': () => 'Airliner',
    'mascot.outfit_agricultural': () => 'Agricultural',
  },

  es: {
    'status.live_running': () => 'modo en vivo activo',
    'confirm.stop_text': () => '¿Detener el modo en vivo? Los cuadros ya generados siguen en X-Plane; no se genera nada nuevo hasta pulsar Ejecutar.',
    'setup.cache_hint': () => 'Imágenes descargadas, reutilizadas al volver a generar una textura. Usa una unidad local rápida.',
    'plugin.offer': () => 'El plugin de X-Plane no está instalado. Esta versión de prueba registra el orden en que X-Plane carga un vuelo.',
    'plugin.install': () => 'Instalar',
    'plugin.update': () => 'Actualizar',
    'plugin.remove': () => 'Quitar',
    'plugin.later': () => 'Ahora no',
    'plugin.never': () => 'No volver a preguntar',
    'plugin.missing': () => 'Plugin de X-Plane no instalado',
    'plugin.outdated': () => 'Hay una actualización del plugin de X-Plane',
    'plugin.restart': (p) => `Plugin ${p.v} instalado: reinicia X-Plane`,
    'plugin.waiting': () => 'Plugin instalado, arranca con X-Plane',
    'plugin.inactive': () => 'Plugin instalado pero inactivo: reinicia X-Plane o actívalo en Plugin Admin',
    'plugin.connected': (p) => `Plugin conectado (${p.v})`,
    'plugin.removed_running': () => 'Plugin quitado, activo hasta cerrar X-Plane',
    'plugin.unsupported': () => 'Aún no hay plugin de X-Plane para este sistema',
    'plugin.confirm_remove': () => '¿Quitar el plugin de X-Plane?',
    'flight.heading': () => 'Vuelo',
    'flight.xp_waiting': () => 'esperando a X-Plane (UDP 49000)',
    'flight.xp_connected': () => 'X-Plane conectado',
    'flight.xp_lost': (p) => `X-Plane sin datos hace ${p.s} s`,
    'flight.xp_stopped': () => 'modo en vivo detenido',
    'flight.position': () => 'Posición',
    'flight.square': () => 'Cuadro',
    'flight.alt': () => 'Altitud (MSL)',
    'flight.agl': () => 'Altura sobre el terreno',
    'flight.gs': () => 'Velocidad sobre el suelo',
    'flight.track': () => 'Rumbo',
    'flight.squares_heading': () => 'Cuadros (1°)',
    'flight.other': () => 'sin fuente / fallidos',
    'flight.textures_heading': () => 'Texturas (4096 px)',
    'flight.tex_done': () => 'generadas / necesarias',
    'flight.tex_active': () => 'generando ahora',
    'flight.tex_queue': () => 'en espera',
    'flight.tex_near': (p) => `nítidas, zoom ${p.z} (${p.m} m/px)`,
    'flight.tex_far': (p) => `baja res., tras ${p.km} km`,
    'flight.inset': (p) => `${p.km} km a tu alrededor`,
    'flight.tex_session': () => 'generadas en esta sesión',
    'flight.tex_session_val': (p) => `${p.n} (${p.d} incompletas, reintentando)`,
    'flight.tex_neutral': () => 'marcadores grises',
    'flight.map_empty': () => 'Aún sin posición. Inicia X-Plane o pulsa Ejecutar.',
    'flight.tip_textures': (p) => `texturas ${p.b}/${p.n}`,
    'flight.tip_build': (p) => `malla generada en ${p.s} s`,
    'state.queued': () => 'en cola',
    'state.building': () => 'generando malla',
    'state.ready': () => 'listo',
    'state.none': () => 'sin DSF de origen',
    'state.failed': () => 'fallido',
    'state.window': () => 'zona cargada por X-Plane',
    'flight.reload': () => 'Recargar escenario en X-Plane',
    'flight.reload_last': (p) => `última recarga ${p.time}`,
    'live.auto_reload_label': () => 'Recargar el escenario de X-Plane una vez si se conectó antes de que su zona estuviera construida',
    'state.route': () => 'plan de vuelo (preconstruido)',
    'flight.tip_route': () => 'preconstruido para el plan de vuelo (solo el corredor)',
    'route.label': () => 'Plan de vuelo',
    'route.load': () => 'Cargar',
    'route.upload': () => 'Subir .fms',
    'route.clear': () => 'Quitar',
    'route.none_saved': () => 'aún no hay planes guardados en X-Plane',
    'route.none_loaded': () => 'Sin plan de vuelo: se construye alrededor del avión, el frente y los lados antes que atrás.',
    'route.info': (p) => `${p.name}: ${p.wp} puntos, ${p.km} km. Construyendo ${p.sq} cuadros a lo largo, baja resolución en un corredor de 12 km, se afina al volar.`,
    'route.too_big': () => 'ese archivo es demasiado grande para ser un plan de vuelo',
    'live.heading': () => 'Imágenes y generador',
    'live.maptype_label': () => 'Proveedor de imágenes',
    'live.maptype_default': () => '(por defecto: BI)',
    'live.zoom_label': () => 'Zoom de textura',
    'live.zoom_hint': () => '(16 ≈ 2,4 m por píxel, una textura de 4096 px ≈ 10 km; cada nivel más es 4 veces más descarga y disco)',
    'live.airport_zoom_label': () => 'Zoom en aeropuertos',
    'live.airport_zoom_hint': () => '(imágenes más nítidas a 1 km aprox. de las pistas)',
    'live.airport_zoom_same': () => 'Igual que el zoom de textura',
    'live.textures_label': () => 'Texturas',
    'live.textures_full': () => 'Descargar imágenes',
    'live.textures_neutral': () => 'Solo marcadores grises (prueba de malla)',
    'live.ring_label': () => 'Cuadros generados fuera de la zona de X-Plane',
    'live.ring_hint': () => '(X-Plane mantiene unos 4x3 cuadros cargados; se preparan estos más por cada lado, además de unos 10 minutos en la dirección de vuelo)',
    'live.square_workers_label': () => 'Cuadros generados a la vez',
    'live.texture_workers_label': () => 'Texturas generadas a la vez',
    'live.fetch_threads_label': () => 'Hilos de descarga',
    'live.fetch_threads_hint': () => '(un único grupo compartido de peticiones de imagen en paralelo)',
    'live.auto_start_label': () => 'Iniciar el modo en vivo al abrir la aplicación',
    'live.apply_hint': () => 'Los cambios guardados se aplican la próxima vez que arranca el modo en vivo (Detener y luego Ejecutar).',
    'stats.packs': () => 'Paquete de escenario',
    'stats.packs_hint': () => 'Se añaden al final de <code>scenery_packs.ini</code>. La primera vez que se crean los paquetes, reinicia X-Plane una vez.',

    'guide.content': () => `
<h3>Qué hace</h3>
<p>autoOr-simg sigue a tu avión en X-Plane 12 y genera escenario fotográfico a su alrededor mientras vuelas. Para cada cuadro de 1° cercano toma la malla de Global Scenery de X-Plane, la corta en texturas fotográficas de 4096 px y escribe archivos de escenario reales en dos paquetes dentro de <code>Custom Scenery</code>: <code>z_xp_live</code> (terreno y texturas) y <code>y_xp_live_overlays</code> (carreteras, edificios, bosques). Sin montajes ni descargas previas.</p>
<h3>Primer uso</h3>
<ol>
<li>Indica la carpeta de X-Plane en Configuración (o pulsa Buscar X-Plane…) y Guarda.</li>
<li>Pulsa Ejecutar. Los paquetes se crean y se añaden al final de <code>scenery_packs.ini</code>.</li>
<li>Inicia (o reinicia) X-Plane una vez para que los liste.</li>
</ol>
<h3>En vuelo</h3>
<p>La aplicación pide la posición a X-Plane por UDP en el puerto 49000 por sí sola; no hace falta configurar Data Output. El mapa de Vuelo muestra el avión, la zona que X-Plane tiene cargada (recuadro azul) y cada cuadro en construcción: gris en cola, ámbar construyendo, verde listo. Los cuadros listos se llenan desde abajo a medida que llegan sus texturas; mientras tanto X-Plane las muestra grises. Los cuadros muy atrás se eliminan.</p>
<h3>Ajustes</h3>
<p>El zoom 16 equivale a unos 2,4 m por píxel; cada nivel más es cuatro veces más descarga y disco. "Solo marcadores grises" genera la malla sin descargar, para pruebas. Los cambios guardados se aplican la próxima vez que arranca el modo en vivo (Detener y luego Ejecutar).</p>
`,
    'status.connecting': () => 'conectando…',
    'status.connected': () => 'conectado',
    'status.disconnected': () => 'desconectado — reintentando…',
    'status.stopped': () => 'detenido',
    'status.saved': () => 'Guardado',
    'status.error': (p) => `Error: ${p.msg}`,
    'status.cache_cleaned': (p) => `Caché limpiada: ${p.n} archivo(s), ${p.mb} MB liberados`,

    'btn.run': () => 'Iniciar',
    'btn.stop': () => 'Detener',
    'btn.shutdown': () => 'Apagar',
    'btn.restart': () => 'Reiniciar',

    'setup.heading': () => 'Configuración',
    'setup.xplane_label': () => 'Directorio de instalación de X-Plane',
    'setup.xplane_hint': () => 'La carpeta que contiene directamente <code>Custom Scenery</code>.',
    'setup.cache_label': () => 'Directorio de caché de imágenes',
    'setup.browse': () => 'Examinar…',
    'setup.detect_xplane': () => 'Buscar X-Plane…',
    'setup.detect_xplane_none': () => 'No se encontró ninguna instalación de X-Plane automáticamente — usa Examinar… en su lugar.',
    'setup.detect_xplane_found': (p) => `Encontrado: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `Se encontraron ${p.n} instalaciones de X-Plane — elige una.`,
    'setup.detect_xplane_error': (p) => `No se pudo buscar X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'Tamaño de caché (GB)',
    'setup.clean_cache': () => 'Limpiar caché',
    'setup.auto_open_label': () => 'Abrir el navegador automáticamente al iniciar',
    'setup.save': () => 'Guardar',
    'setup.save_tooltip': () => 'Guarda toda la configuración',


    'stats.heading': () => 'Estadísticas',
    'stats.process_memory': () => 'Memoria del proceso',
    'stats.cache_use': () => 'Caché de imágenes',
    'stats.scenery_use': () => 'Texturas del escenario',
    'stats.free': () => 'Disco libre',
    'stats.free_val': (p) => `${p.free} (mínimo ${p.min})`,
    'stats.freed': () => 'Liberado en esta sesión',
    'stats.paused': (p) => `En pausa: ${p.why}. Libera espacio; la construcción se reanuda sola.`,
    'stats.horizon': (p) => `Presupuesto del escenario lleno: solo se construyen texturas a menos de ${p.km} km del avión.`,
    'live.scenery_budget_label': () => 'Presupuesto del escenario (GB)',
    'live.scenery_budget_hint': () => '(texturas fotográficas escritas en los paquetes; se liberan primero las más lejanas)',
    'live.min_free_label': () => 'Dejar libre en disco (GB)',
    'live.min_free_hint': () => '(por debajo de esto, se pausan todas las descargas y la construcción)',


    'log.heading': () => 'Registro',

    'confirm.yes': () => 'Sí',
    'confirm.cancel': () => 'Cancelar',
    'confirm.shutdown_text': () => '¿Apagar autoOr-simg por completo? Esto detiene los montajes y cierra el programa.',
    'confirm.restart_text': () => '¿Reiniciar autoOr-simg ahora? Esto detiene los montajes y luego inicia una instancia nueva de inmediato.',

    'dirbrowser.up': () => '↑ Subir',
    'dirbrowser.select': () => 'Seleccionar esta carpeta',
    'dirbrowser.cancel': () => 'Cancelar',

    'theme.light': () => 'Claro',
    'theme.dark': () => 'Oscuro',
    'attribution.text': () => 'autoOr-simg es una reimplementación no oficial en Go de <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho, de kubilus1</a> — gracias al proyecto original y a su autor.',

    'settings.tooltip': () => 'Configuración',
    'settings.heading': () => 'Configuración',
    'settings.close': () => 'Cerrar',
    'settings.language_label': () => 'Idioma',
    'settings.theme_label': () => 'Tema',
    'settings.demo_mode_label': () => 'Modo demostración',
    'settings.demo_mode_hint': () => 'Oculta tu nombre de usuario en los campos de ruta de X-Plane/escenario/caché/descargas y en el bloque de Log — para capturas y grabaciones de pantalla. Solo cambia lo que se muestra, no los valores reales guardados. Solo afecta esta pestaña del navegador, no se guarda en la configuración.',
    'settings.demo_mode_enable': () => 'Activar modo demostración',
    'settings.background_label': () => 'Fondo',
    'settings.background_hint': () => 'Elige una foto para mostrarla tenuemente detrás de la página — los paneles siguen siendo sólidos, así que todo sigue siendo legible.',
    'settings.choose_background': () => 'Elegir imagen…',
    'settings.remove_background': () => 'Quitar fondo',
    'settings.opacity_label': () => 'Opacidad',
    'settings.background_too_large': () => 'No se pudo guardar esa imagen (demasiado grande para el almacenamiento del navegador) — prueba con una foto más pequeña.',
    'settings.mascot_label': () => 'Natalia',
    'settings.mascot_hint': () => 'Una pequeña dama en la esquina que sigue tu cursor con la mirada. Haz clic en ella para un consejo.',
    'settings.mascot_outfit': () => 'Vestuario',
    'mascot.outfit_jetfighter': () => 'Caza',
    'mascot.outfit_acrobatic': () => 'Acrobático',
    'mascot.outfit_airliner': () => 'Aerolínea',
    'mascot.outfit_agricultural': () => 'Agrícola',
  },

  ru: {
    'status.connecting': () => 'подключение…',
    'status.connected': () => 'подключено',
    'status.disconnected': () => 'соединение потеряно — повтор…',
    'status.stopped': () => 'остановлено',
    'status.saved': () => 'Сохранено',
    'status.error': (p) => `Ошибка: ${p.msg}`,
    'status.cache_cleaned': (p) => `Кэш очищен: файлов — ${p.n}, освобождено ${p.mb} МБ`,

    'btn.run': () => 'Запустить',
    'btn.stop': () => 'Остановить',
    'btn.shutdown': () => 'Выключить',
    'btn.restart': () => 'Перезапустить',

    'setup.heading': () => 'Настройка',
    'setup.xplane_label': () => 'Папка установки X-Plane',
    'setup.xplane_hint': () => 'Корневая папка X-Plane — та, что содержит <code>Custom Scenery</code> напрямую, а не сама эта папка. Пример: <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'Папка кэша изображений',
    'setup.browse': () => 'Обзор…',
    'setup.detect_xplane': () => 'Найти X-Plane…',
    'setup.detect_xplane_none': () => 'Не удалось автоматически найти установку X-Plane — используйте «Обзор…».',
    'setup.detect_xplane_found': (p) => `Найдено: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `Найдено ${p.n} ${ruInstallWord(p.n)} X-Plane — выберите одну.`,
    'setup.detect_xplane_error': (p) => `Не удалось найти X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'Размер кэша (ГБ)',
    'setup.clean_cache': () => 'Очистить кэш',
    'setup.auto_open_label': () => 'Открывать браузер автоматически при запуске',
    'setup.save': () => 'Сохранить',
    'setup.save_tooltip': () => 'Сохраняет все настройки',


    'stats.heading': () => 'Статистика',
    'stats.process_memory': () => 'Память процесса',


    'log.heading': () => 'Журнал',

    'confirm.yes': () => 'Да',
    'confirm.cancel': () => 'Отмена',
    'confirm.shutdown_text': () => 'Полностью выключить autoOr-simg? Это остановит все подключения и завершит программу.',
    'confirm.restart_text': () => 'Перезапустить autoOr-simg сейчас? Это остановит подключения, а затем немедленно запустит новый экземпляр.',

    'dirbrowser.up': () => '↑ Вверх',
    'dirbrowser.select': () => 'Выбрать эту папку',
    'dirbrowser.cancel': () => 'Отмена',

    'theme.light': () => 'Светлая',
    'theme.dark': () => 'Тёмная',
    'attribution.text': () => 'autoOr-simg — неофициальная Go-реализация <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho авторства kubilus1</a> — спасибо оригинальному проекту и его автору.',

    'settings.tooltip': () => 'Настройки',
    'settings.heading': () => 'Настройки',
    'settings.close': () => 'Закрыть',
    'settings.language_label': () => 'Язык',
    'settings.theme_label': () => 'Тема',
    'settings.demo_mode_label': () => 'Демонстрационный режим',
    'settings.demo_mode_hint': () => 'Скрывает ваше имя пользователя в полях пути X-Plane/сценарии/кэш/загрузки и в блоке журнала — для скриншотов и записи экрана. Меняет только отображение, а не реальные сохранённые значения. Влияет только на эту вкладку браузера, не сохраняется в конфигурации.',
    'settings.demo_mode_enable': () => 'Включить демонстрационный режим',
    'settings.background_label': () => 'Фон',
    'settings.background_hint': () => 'Выберите фото, которое будет слабо видно позади страницы — панели остаются сплошными, так что всё по-прежнему читается.',
    'settings.choose_background': () => 'Выбрать изображение…',
    'settings.remove_background': () => 'Убрать фон',
    'settings.opacity_label': () => 'Непрозрачность',
    'settings.background_too_large': () => 'Не удалось сохранить это изображение (слишком большое для хранилища браузера) — попробуйте фото поменьше.',
    'settings.mascot_label': () => 'Наталья',
    'settings.mascot_hint': () => 'Маленькая леди в углу, которая следит глазами за курсором. Нажмите на неё, чтобы получить совет.',
    'settings.mascot_outfit': () => 'Костюм',
    'mascot.outfit_jetfighter': () => 'Истребитель',
    'mascot.outfit_acrobatic': () => 'Пилотажник',
    'mascot.outfit_airliner': () => 'Авиалайнер',
    'mascot.outfit_agricultural': () => 'Агропилот',
  },

  pt: {
    'status.connecting': () => 'conectando…',
    'status.connected': () => 'conectado',
    'status.disconnected': () => 'desconectado — tentando novamente…',
    'status.stopped': () => 'parado',
    'status.saved': () => 'Salvo',
    'status.error': (p) => `Erro: ${p.msg}`,
    'status.cache_cleaned': (p) => `Cache limpo: ${p.n} arquivo(s), ${p.mb} MB liberados`,

    'btn.run': () => 'Iniciar',
    'btn.stop': () => 'Parar',
    'btn.shutdown': () => 'Desligar',
    'btn.restart': () => 'Reiniciar',

    'setup.heading': () => 'Configuração',
    'setup.xplane_label': () => 'Diretório de instalação do X-Plane',
    'setup.xplane_hint': () => 'A pasta raiz do X-Plane — a que contém diretamente <code>Custom Scenery</code>, não essa pasta em si. Exemplo: <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'Diretório de cache de imagens',
    'setup.browse': () => 'Procurar…',
    'setup.detect_xplane': () => 'Localizar X-Plane…',
    'setup.detect_xplane_none': () => 'Nenhuma instalação do X-Plane encontrada automaticamente — use Procurar… em vez disso.',
    'setup.detect_xplane_found': (p) => `Encontrado: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `Encontradas ${p.n} instalações do X-Plane — escolha uma.`,
    'setup.detect_xplane_error': (p) => `Não foi possível procurar o X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'Tamanho do cache (GB)',
    'setup.clean_cache': () => 'Limpar cache',
    'setup.auto_open_label': () => 'Abrir o navegador automaticamente ao iniciar',
    'setup.save': () => 'Salvar',
    'setup.save_tooltip': () => 'Salva todas as configurações',


    'stats.heading': () => 'Estatísticas',
    'stats.process_memory': () => 'Memória do processo',


    'log.heading': () => 'Registro',

    'confirm.yes': () => 'Sim',
    'confirm.cancel': () => 'Cancelar',
    'confirm.shutdown_text': () => 'Desligar o autoOr-simg completamente? Isso para as montagens e encerra o programa.',
    'confirm.restart_text': () => 'Reiniciar o autoOr-simg agora? Isso para as montagens e inicia uma nova instância imediatamente.',

    'dirbrowser.up': () => '↑ Subir',
    'dirbrowser.select': () => 'Selecionar esta pasta',
    'dirbrowser.cancel': () => 'Cancelar',

    'theme.light': () => 'Claro',
    'theme.dark': () => 'Escuro',
    'attribution.text': () => 'autoOr-simg é uma reimplementação não oficial em Go do <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho, de kubilus1</a> — nosso agradecimento ao projeto original e ao seu autor.',

    'settings.tooltip': () => 'Configurações',
    'settings.heading': () => 'Configurações',
    'settings.close': () => 'Fechar',
    'settings.language_label': () => 'Idioma',
    'settings.theme_label': () => 'Tema',
    'settings.demo_mode_label': () => 'Modo de demonstração',
    'settings.demo_mode_hint': () => 'Oculta seu nome de usuário nos campos de caminho do X-Plane/cenário/cache/downloads e no bloco de Log — para capturas e gravações de tela. Altera apenas o que é exibido, não os valores reais salvos. Afeta apenas esta aba do navegador, não é salvo na configuração.',
    'settings.demo_mode_enable': () => 'Ativar modo de demonstração',
    'settings.background_label': () => 'Plano de fundo',
    'settings.background_hint': () => 'Escolha uma foto para aparecer de forma sutil atrás da página — os painéis continuam sólidos, então tudo continua legível.',
    'settings.choose_background': () => 'Escolher imagem…',
    'settings.remove_background': () => 'Remover plano de fundo',
    'settings.opacity_label': () => 'Opacidade',
    'settings.background_too_large': () => 'Não foi possível salvar essa imagem (grande demais para o armazenamento do navegador) — tente uma foto menor.',
    'settings.mascot_label': () => 'Natalia',
    'settings.mascot_hint': () => 'Uma pequena dama no canto que acompanha seu cursor com o olhar. Clique nela para uma dica.',
    'settings.mascot_outfit': () => 'Roupa',
    'mascot.outfit_jetfighter': () => 'Caça',
    'mascot.outfit_acrobatic': () => 'Acrobático',
    'mascot.outfit_airliner': () => 'Comercial',
    'mascot.outfit_agricultural': () => 'Agrícola',
  },

  el: {
    'status.connecting': () => 'σύνδεση…',
    'status.connected': () => 'συνδέθηκε',
    'status.disconnected': () => 'αποσυνδέθηκε — νέα προσπάθεια…',
    'status.stopped': () => 'διακόπηκε',
    'status.saved': () => 'Αποθηκεύτηκε',
    'status.error': (p) => `Σφάλμα: ${p.msg}`,
    'status.cache_cleaned': (p) => `Η προσωρινή μνήμη καθαρίστηκε: ${p.n} αρχείο(α), ${p.mb} MB ελευθερώθηκαν`,

    'btn.run': () => 'Εκτέλεση',
    'btn.stop': () => 'Διακοπή',
    'btn.shutdown': () => 'Τερματισμός',
    'btn.restart': () => 'Επανεκκίνηση',

    'setup.heading': () => 'Ρύθμιση',
    'setup.xplane_label': () => 'Φάκελος εγκατάστασης X-Plane',
    'setup.xplane_hint': () => 'Ο ριζικός φάκελος του X-Plane — αυτός που περιέχει απευθείας τον φάκελο <code>Custom Scenery</code>, όχι αυτόν τον φάκελο. Παράδειγμα: <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'Φάκελος προσωρινής μνήμης εικόνων',
    'setup.browse': () => 'Περιήγηση…',
    'setup.detect_xplane': () => 'Εύρεση X-Plane…',
    'setup.detect_xplane_none': () => 'Δεν βρέθηκε αυτόματα εγκατάσταση X-Plane — χρησιμοποιήστε την Περιήγηση… αντ’ αυτού.',
    'setup.detect_xplane_found': (p) => `Βρέθηκε: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `Βρέθηκαν ${p.n} εγκαταστάσεις X-Plane — επιλέξτε μία.`,
    'setup.detect_xplane_error': (p) => `Δεν ήταν δυνατή η αναζήτηση για X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'Μέγεθος προσωρινής μνήμης (GB)',
    'setup.clean_cache': () => 'Εκκαθάριση προσωρινής μνήμης',
    'setup.auto_open_label': () => 'Αυτόματο άνοιγμα του προγράμματος περιήγησης κατά την εκκίνηση',
    'setup.save': () => 'Αποθήκευση',
    'setup.save_tooltip': () => 'Αποθηκεύει όλες τις ρυθμίσεις',


    'stats.heading': () => 'Στατιστικά',
    'stats.process_memory': () => 'Μνήμη διεργασίας',


    'log.heading': () => 'Αρχείο καταγραφής',

    'confirm.yes': () => 'Ναι',
    'confirm.cancel': () => 'Ακύρωση',
    'confirm.shutdown_text': () => 'Πλήρης τερματισμός του autoOr-simg; Αυτό σταματά τις προσαρτήσεις και κλείνει το πρόγραμμα.',
    'confirm.restart_text': () => 'Επανεκκίνηση του autoOr-simg τώρα; Αυτό σταματά τις προσαρτήσεις και ξεκινά αμέσως μια νέα διεργασία.',

    'dirbrowser.up': () => '↑ Πάνω',
    'dirbrowser.select': () => 'Επιλογή αυτού του φακέλου',
    'dirbrowser.cancel': () => 'Ακύρωση',

    'theme.light': () => 'Φωτεινό',
    'theme.dark': () => 'Σκοτεινό',
    'attribution.text': () => 'Το autoOr-simg είναι μια ανεπίσημη υλοποίηση σε Go του <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho του kubilus1</a> — ευχαριστούμε το αρχικό έργο και τον δημιουργό του.',

    'settings.tooltip': () => 'Ρυθμίσεις',
    'settings.heading': () => 'Ρυθμίσεις',
    'settings.close': () => 'Κλείσιμο',
    'settings.language_label': () => 'Γλώσσα',
    'settings.theme_label': () => 'Θέμα',
    'settings.demo_mode_label': () => 'Λειτουργία επίδειξης',
    'settings.demo_mode_hint': () => 'Αποκρύπτει το όνομα χρήστη σας στα πεδία διαδρομής X-Plane/σκηνικών/προσωρινής μνήμης/λήψεων και στο τμήμα καταγραφής — για στιγμιότυπα και εγγραφές οθόνης. Αλλάζει μόνο ό,τι εμφανίζεται, όχι τις πραγματικές αποθηκευμένες τιμές. Επηρεάζει μόνο αυτήν την καρτέλα του προγράμματος περιήγησης, δεν αποθηκεύεται στις ρυθμίσεις.',
    'settings.demo_mode_enable': () => 'Ενεργοποίηση λειτουργίας επίδειξης',
    'settings.background_label': () => 'Φόντο',
    'settings.background_hint': () => 'Επιλέξτε μια φωτογραφία να εμφανίζεται αχνά πίσω από τη σελίδα — τα πλαίσια παραμένουν συμπαγή, οπότε όλα παραμένουν ευανάγνωστα.',
    'settings.choose_background': () => 'Επιλογή εικόνας…',
    'settings.remove_background': () => 'Αφαίρεση φόντου',
    'settings.opacity_label': () => 'Αδιαφάνεια',
    'settings.background_too_large': () => 'Δεν ήταν δυνατή η αποθήκευση αυτής της εικόνας (πολύ μεγάλη για τον χώρο αποθήκευσης του προγράμματος περιήγησης) — δοκιμάστε μια μικρότερη φωτογραφία.',
    'settings.mascot_label': () => 'Νατάλια',
    'settings.mascot_hint': () => 'Μια μικρή κυρία στη γωνία που παρακολουθεί τον κέρσορά σας. Κάντε κλικ πάνω της για μια συμβουλή.',
    'settings.mascot_outfit': () => 'Στολή',
    'mascot.outfit_jetfighter': () => 'Μαχητικό',
    'mascot.outfit_acrobatic': () => 'Ακροβατικό',
    'mascot.outfit_airliner': () => 'Επιβατικό',
    'mascot.outfit_agricultural': () => 'Αγροτικό',
  },

  ar: {
    'status.connecting': () => 'جارٍ الاتصال…',
    'status.connected': () => 'متصل',
    'status.disconnected': () => 'انقطع الاتصال — إعادة المحاولة…',
    'status.stopped': () => 'متوقف',
    'status.saved': () => 'تم الحفظ',
    'status.error': (p) => `خطأ: ${p.msg}`,
    'status.cache_cleaned': (p) => `تم تنظيف ذاكرة التخزين المؤقت: ${p.n} ملف(ات)، تم تحرير ${p.mb} ميجابايت`,

    'btn.run': () => 'تشغيل',
    'btn.stop': () => 'إيقاف',
    'btn.shutdown': () => 'إغلاق',
    'btn.restart': () => 'إعادة التشغيل',

    'setup.heading': () => 'الإعداد',
    'setup.xplane_label': () => 'مجلد تثبيت X-Plane',
    'setup.xplane_hint': () => 'المجلد الجذر لـ X-Plane نفسه — الذي يحتوي مباشرة على <code>Custom Scenery</code>، وليس ذلك المجلد. مثال: <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'مجلد ذاكرة التخزين المؤقت للصور',
    'setup.browse': () => 'استعراض…',
    'setup.detect_xplane': () => 'البحث عن X-Plane…',
    'setup.detect_xplane_none': () => 'لم يتم العثور على تثبيت X-Plane تلقائيًا — استخدم استعراض… بدلاً من ذلك.',
    'setup.detect_xplane_found': (p) => `تم العثور عليه: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `تم العثور على ${p.n} من تثبيتات X-Plane — اختر واحدًا.`,
    'setup.detect_xplane_error': (p) => `تعذر البحث عن X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'حجم ذاكرة التخزين المؤقت (جيجابايت)',
    'setup.clean_cache': () => 'تنظيف ذاكرة التخزين المؤقت',
    'setup.auto_open_label': () => 'فتح المتصفح تلقائيًا عند بدء التشغيل',
    'setup.save': () => 'حفظ',
    'setup.save_tooltip': () => 'يحفظ جميع الإعدادات',


    'stats.heading': () => 'الإحصائيات',
    'stats.process_memory': () => 'ذاكرة العملية',


    'log.heading': () => 'السجل',

    'confirm.yes': () => 'نعم',
    'confirm.cancel': () => 'إلغاء',
    'confirm.shutdown_text': () => 'إغلاق autoOr-simg تمامًا؟ هذا سيوقف التثبيتات وينهي البرنامج.',
    'confirm.restart_text': () => 'إعادة تشغيل autoOr-simg الآن؟ هذا سيوقف التثبيتات ثم يبدأ نسخة جديدة فورًا.',

    'dirbrowser.up': () => '↑ أعلى',
    'dirbrowser.select': () => 'اختيار هذا المجلد',
    'dirbrowser.cancel': () => 'إلغاء',

    'theme.light': () => 'فاتح',
    'theme.dark': () => 'داكن',
    'attribution.text': () => 'autoOr-simg هو تنفيذ غير رسمي بلغة Go لـ <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho الخاص بـ kubilus1</a> — شكرنا للمشروع الأصلي ومؤلفه.',

    'settings.tooltip': () => 'الإعدادات',
    'settings.heading': () => 'الإعدادات',
    'settings.close': () => 'إغلاق',
    'settings.language_label': () => 'اللغة',
    'settings.theme_label': () => 'السمة',
    'settings.demo_mode_label': () => 'وضع العرض التوضيحي',
    'settings.demo_mode_hint': () => 'يخفي اسم المستخدم الخاص بك في حقول مسارات X-Plane/المشاهد/ذاكرة التخزين المؤقت/التنزيلات وفي كتلة السجل — لقطات الشاشة وتسجيلاتها. يغيّر فقط ما يُعرض، وليس القيم الفعلية المحفوظة. يؤثر فقط على علامة تبويب المتصفح هذه، ولا يُحفظ في الإعدادات.',
    'settings.demo_mode_enable': () => 'تفعيل وضع العرض التوضيحي',
    'settings.background_label': () => 'الخلفية',
    'settings.background_hint': () => 'اختر صورة لعرضها بخفوت خلف الصفحة — تبقى اللوحات صلبة، لذا يظل كل شيء قابلاً للقراءة.',
    'settings.choose_background': () => 'اختيار صورة…',
    'settings.remove_background': () => 'إزالة الخلفية',
    'settings.opacity_label': () => 'الشفافية',
    'settings.background_too_large': () => 'تعذر حفظ هذه الصورة (كبيرة جدًا لتخزين المتصفح) — جرّب صورة أصغر.',
    'settings.mascot_label': () => 'ناتاليا',
    'settings.mascot_hint': () => 'سيدة صغيرة في الزاوية تراقب مؤشرك. اضغط عليها للحصول على نصيحة.',
    'settings.mascot_outfit': () => 'الزي',
    'mascot.outfit_jetfighter': () => 'مقاتلة',
    'mascot.outfit_acrobatic': () => 'استعراضية',
    'mascot.outfit_airliner': () => 'طائرة ركاب',
    'mascot.outfit_agricultural': () => 'طائرة زراعية',
  },

  zh: {
    'status.connecting': () => '连接中…',
    'status.connected': () => '已连接',
    'status.disconnected': () => '连接已断开 — 正在重试…',
    'status.stopped': () => '已停止',
    'status.saved': () => '已保存',
    'status.error': (p) => `错误：${p.msg}`,
    'status.cache_cleaned': (p) => `缓存已清理：${p.n} 个文件，释放 ${p.mb} MB`,

    'btn.run': () => '运行',
    'btn.stop': () => '停止',
    'btn.shutdown': () => '关闭',
    'btn.restart': () => '重启',

    'setup.heading': () => '设置',
    'setup.xplane_label': () => 'X-Plane 安装目录',
    'setup.xplane_hint': () => 'X-Plane 的根目录本身 — 即直接包含 <code>Custom Scenery</code> 的那个目录，而不是该文件夹本身。示例：<code>.../Steam/steamapps/common/X-Plane 12</code>。',
    'setup.cache_label': () => '图像缓存目录',
    'setup.browse': () => '浏览…',
    'setup.detect_xplane': () => '查找 X-Plane…',
    'setup.detect_xplane_none': () => '未能自动找到 X-Plane 安装 — 请改用"浏览…"。',
    'setup.detect_xplane_found': (p) => `已找到：${p.path}`,
    'setup.detect_xplane_multiple': (p) => `找到 ${p.n} 个 X-Plane 安装 — 请选择一个。`,
    'setup.detect_xplane_error': (p) => `无法搜索 X-Plane：${p.error}`,
    'setup.cache_size_label': () => '缓存大小（GB）',
    'setup.clean_cache': () => '清理缓存',
    'setup.auto_open_label': () => '启动时自动打开浏览器',
    'setup.save': () => '保存',
    'setup.save_tooltip': () => '保存所有配置',


    'stats.heading': () => '统计信息',
    'stats.process_memory': () => '进程内存',


    'log.heading': () => '日志',

    'confirm.yes': () => '是',
    'confirm.cancel': () => '取消',
    'confirm.shutdown_text': () => '完全关闭 autoOr-simg？这将停止所有挂载点并退出程序。',
    'confirm.restart_text': () => '立即重启 autoOr-simg？这将停止所有挂载点，然后立即启动一个全新的实例。',

    'dirbrowser.up': () => '↑ 上一级',
    'dirbrowser.select': () => '选择此文件夹',
    'dirbrowser.cancel': () => '取消',

    'theme.light': () => '浅色',
    'theme.dark': () => '深色',
    'attribution.text': () => 'autoOr-simg 是 <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">kubilus1 的 AutoOrtho</a> 的非官方 Go 语言实现 — 感谢原项目及其作者。',

    'settings.tooltip': () => '设置',
    'settings.heading': () => '设置',
    'settings.close': () => '关闭',
    'settings.language_label': () => '语言',
    'settings.theme_label': () => '主题',
    'settings.demo_mode_label': () => '演示模式',
    'settings.demo_mode_hint': () => '在 X-Plane/场景/缓存/下载路径字段以及日志区域中隐藏你的用户名 — 便于截图和录屏。只改变显示内容，不改变实际保存的值。仅影响当前浏览器标签页，不会保存到配置中。',
    'settings.demo_mode_enable': () => '启用演示模式',
    'settings.background_label': () => '背景',
    'settings.background_hint': () => '选择一张图片，淡淡地显示在页面背后 — 各面板仍保持不透明，因此一切内容都保持可读。',
    'settings.choose_background': () => '选择图片…',
    'settings.remove_background': () => '移除背景',
    'settings.opacity_label': () => '不透明度',
    'settings.background_too_large': () => '无法保存该图片（对浏览器存储来说太大） — 请尝试更小的图片。',
    'settings.mascot_label': () => '娜塔莉亚',
    'settings.mascot_hint': () => '角落里的一个小姑娘，会盯着你的光标看。点击她可以获得小提示。',
    'settings.mascot_outfit': () => '装扮',
    'mascot.outfit_jetfighter': () => '战斗机',
    'mascot.outfit_acrobatic': () => '特技机',
    'mascot.outfit_airliner': () => '客机',
    'mascot.outfit_agricultural': () => '农业机',
  },

  fr: {
    'status.connecting': () => 'connexion…',
    'status.connected': () => 'connecté',
    'status.disconnected': () => 'déconnecté — nouvelle tentative…',
    'status.stopped': () => 'arrêté',
    'status.saved': () => 'Enregistré',
    'status.error': (p) => `Erreur : ${p.msg}`,
    'status.cache_cleaned': (p) => `Cache nettoyé : ${p.n} fichier(s), ${p.mb} Mo libérés`,

    'btn.run': () => 'Démarrer',
    'btn.stop': () => 'Arrêter',
    'btn.shutdown': () => 'Éteindre',
    'btn.restart': () => 'Redémarrer',

    'setup.heading': () => 'Configuration',
    'setup.xplane_label': () => 'Dossier d’installation de X-Plane',
    'setup.xplane_hint': () => 'Le dossier racine de X-Plane lui-même — celui qui contient directement <code>Custom Scenery</code>, pas ce dossier-là. Exemple : <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'Dossier de cache d’images',
    'setup.browse': () => 'Parcourir…',
    'setup.detect_xplane': () => 'Rechercher X-Plane…',
    'setup.detect_xplane_none': () => 'Aucune installation de X-Plane trouvée automatiquement — utilisez Parcourir… à la place.',
    'setup.detect_xplane_found': (p) => `Trouvé : ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `${p.n} installations de X-Plane trouvées — choisissez-en une.`,
    'setup.detect_xplane_error': (p) => `Impossible de rechercher X-Plane : ${p.error}`,
    'setup.cache_size_label': () => 'Taille du cache (Go)',
    'setup.clean_cache': () => 'Nettoyer le cache',
    'setup.auto_open_label': () => 'Ouvrir le navigateur automatiquement au démarrage',
    'setup.save': () => 'Enregistrer',
    'setup.save_tooltip': () => 'Enregistre tous les paramètres',


    'stats.heading': () => 'Statistiques',
    'stats.process_memory': () => 'Mémoire du processus',


    'log.heading': () => 'Journal',

    'confirm.yes': () => 'Oui',
    'confirm.cancel': () => 'Annuler',
    'confirm.shutdown_text': () => 'Éteindre complètement autoOr-simg ? Cela arrête les montages et quitte le programme.',
    'confirm.restart_text': () => 'Redémarrer autoOr-simg maintenant ? Cela arrête les montages puis démarre immédiatement une nouvelle instance.',

    'dirbrowser.up': () => '↑ Parent',
    'dirbrowser.select': () => 'Sélectionner ce dossier',
    'dirbrowser.cancel': () => 'Annuler',

    'theme.light': () => 'Clair',
    'theme.dark': () => 'Sombre',
    'attribution.text': () => 'autoOr-simg est une réimplémentation non officielle en Go de <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho de kubilus1</a> — merci au projet original et à son auteur.',

    'settings.tooltip': () => 'Paramètres',
    'settings.heading': () => 'Paramètres',
    'settings.close': () => 'Fermer',
    'settings.language_label': () => 'Langue',
    'settings.theme_label': () => 'Thème',
    'settings.demo_mode_label': () => 'Mode démonstration',
    'settings.demo_mode_hint': () => 'Masque votre nom d’utilisateur dans les champs de chemin X-Plane/scènes/cache/téléchargements et dans le bloc Journal — pour les captures et enregistrements d’écran. Ne change que ce qui est affiché, pas les valeurs réellement enregistrées. N’affecte que cet onglet du navigateur, pas la configuration enregistrée.',
    'settings.demo_mode_enable': () => 'Activer le mode démonstration',
    'settings.background_label': () => 'Arrière-plan',
    'settings.background_hint': () => 'Choisissez une photo à afficher discrètement derrière la page — les panneaux restent opaques, donc tout reste lisible.',
    'settings.choose_background': () => 'Choisir une image…',
    'settings.remove_background': () => 'Retirer l’arrière-plan',
    'settings.opacity_label': () => 'Opacité',
    'settings.background_too_large': () => 'Impossible d’enregistrer cette image (trop grande pour le stockage du navigateur) — essayez une photo plus petite.',
    'settings.mascot_label': () => 'Natalia',
    'settings.mascot_hint': () => 'Une petite demoiselle dans le coin qui suit votre curseur du regard. Cliquez sur elle pour une astuce.',
    'settings.mascot_outfit': () => 'Tenue',
    'mascot.outfit_jetfighter': () => 'Chasseur',
    'mascot.outfit_acrobatic': () => 'Voltige',
    'mascot.outfit_airliner': () => 'Avion de ligne',
    'mascot.outfit_agricultural': () => 'Agricole',
  },

  it: {
    'status.connecting': () => 'connessione…',
    'status.connected': () => 'connesso',
    'status.disconnected': () => 'disconnesso — nuovo tentativo…',
    'status.stopped': () => 'fermato',
    'status.saved': () => 'Salvato',
    'status.error': (p) => `Errore: ${p.msg}`,
    'status.cache_cleaned': (p) => `Cache ripulita: ${p.n} file, ${p.mb} MB liberati`,

    'btn.run': () => 'Avvia',
    'btn.stop': () => 'Ferma',
    'btn.shutdown': () => 'Spegni',
    'btn.restart': () => 'Riavvia',

    'setup.heading': () => 'Impostazione',
    'setup.xplane_label': () => 'Cartella di installazione di X-Plane',
    'setup.xplane_hint': () => 'La cartella radice di X-Plane stessa — quella che contiene direttamente <code>Custom Scenery</code>, non quella cartella. Esempio: <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'Cartella cache immagini',
    'setup.browse': () => 'Sfoglia…',
    'setup.detect_xplane': () => 'Trova X-Plane…',
    'setup.detect_xplane_none': () => 'Nessuna installazione di X-Plane trovata automaticamente — usa Sfoglia… invece.',
    'setup.detect_xplane_found': (p) => `Trovato: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `Trovate ${p.n} installazioni di X-Plane — scegline una.`,
    'setup.detect_xplane_error': (p) => `Impossibile cercare X-Plane: ${p.error}`,
    'setup.cache_size_label': () => 'Dimensione cache (GB)',
    'setup.clean_cache': () => 'Pulisci cache',
    'setup.auto_open_label': () => 'Apri il browser automaticamente all’avvio',
    'setup.save': () => 'Salva',
    'setup.save_tooltip': () => 'Salva tutte le configurazioni',


    'stats.heading': () => 'Statistiche',
    'stats.process_memory': () => 'Memoria del processo',


    'log.heading': () => 'Registro',

    'confirm.yes': () => 'Sì',
    'confirm.cancel': () => 'Annulla',
    'confirm.shutdown_text': () => 'Spegnere completamente autoOr-simg? Questo ferma i montaggi ed esce dal programma.',
    'confirm.restart_text': () => 'Riavviare autoOr-simg ora? Questo ferma i montaggi e poi avvia subito una nuova istanza.',

    'dirbrowser.up': () => '↑ Su',
    'dirbrowser.select': () => 'Seleziona questa cartella',
    'dirbrowser.cancel': () => 'Annulla',

    'theme.light': () => 'Chiaro',
    'theme.dark': () => 'Scuro',
    'attribution.text': () => 'autoOr-simg è una reimplementazione non ufficiale in Go di <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">AutoOrtho di kubilus1</a> — i nostri ringraziamenti al progetto originale e al suo autore.',

    'settings.tooltip': () => 'Impostazioni',
    'settings.heading': () => 'Impostazioni',
    'settings.close': () => 'Chiudi',
    'settings.language_label': () => 'Lingua',
    'settings.theme_label': () => 'Tema',
    'settings.demo_mode_label': () => 'Modalità dimostrazione',
    'settings.demo_mode_hint': () => 'Nasconde il tuo nome utente nei campi dei percorsi X-Plane/scenari/cache/download e nel blocco Registro — per screenshot e registrazioni schermo. Cambia solo ciò che viene mostrato, non i valori realmente salvati. Influisce solo su questa scheda del browser, non viene salvato nella configurazione.',
    'settings.demo_mode_enable': () => 'Attiva modalità dimostrazione',
    'settings.background_label': () => 'Sfondo',
    'settings.background_hint': () => 'Scegli una foto da mostrare tenuemente dietro la pagina — i pannelli restano solidi, quindi tutto resta leggibile.',
    'settings.choose_background': () => 'Scegli immagine…',
    'settings.remove_background': () => 'Rimuovi sfondo',
    'settings.opacity_label': () => 'Opacità',
    'settings.background_too_large': () => 'Impossibile salvare questa immagine (troppo grande per l’archiviazione del browser) — prova una foto più piccola.',
    'settings.mascot_label': () => 'Natalia',
    'settings.mascot_hint': () => 'Una piccola signorina nell’angolo che segue il tuo cursore con lo sguardo. Cliccaci sopra per un consiglio.',
    'settings.mascot_outfit': () => 'Abito',
    'mascot.outfit_jetfighter': () => 'Caccia',
    'mascot.outfit_acrobatic': () => 'Acrobatico',
    'mascot.outfit_airliner': () => 'Aereo di linea',
    'mascot.outfit_agricultural': () => 'Agricolo',
  },

  de: {
    'status.connecting': () => 'Verbindung wird hergestellt…',
    'status.connected': () => 'verbunden',
    'status.disconnected': () => 'Verbindung getrennt — erneuter Versuch…',
    'status.stopped': () => 'gestoppt',
    'status.saved': () => 'Gespeichert',
    'status.error': (p) => `Fehler: ${p.msg}`,
    'status.cache_cleaned': (p) => `Cache geleert: ${p.n} Datei(en), ${p.mb} MB freigegeben`,

    'btn.run': () => 'Starten',
    'btn.stop': () => 'Stoppen',
    'btn.shutdown': () => 'Beenden',
    'btn.restart': () => 'Neustart',

    'setup.heading': () => 'Einrichtung',
    'setup.xplane_label': () => 'X-Plane-Installationsordner',
    'setup.xplane_hint': () => 'Der X-Plane-Stammordner selbst — der, der direkt <code>Custom Scenery</code> enthält, nicht dieser Ordner. Beispiel: <code>.../Steam/steamapps/common/X-Plane 12</code>.',
    'setup.cache_label': () => 'Bildcache-Ordner',
    'setup.browse': () => 'Durchsuchen…',
    'setup.detect_xplane': () => 'X-Plane suchen…',
    'setup.detect_xplane_none': () => 'Keine X-Plane-Installation automatisch gefunden — verwende stattdessen Durchsuchen….',
    'setup.detect_xplane_found': (p) => `Gefunden: ${p.path}`,
    'setup.detect_xplane_multiple': (p) => `${p.n} X-Plane-Installationen gefunden — wähle eine aus.`,
    'setup.detect_xplane_error': (p) => `X-Plane konnte nicht gesucht werden: ${p.error}`,
    'setup.cache_size_label': () => 'Cache-Größe (GB)',
    'setup.clean_cache': () => 'Cache leeren',
    'setup.auto_open_label': () => 'Browser beim Start automatisch öffnen',
    'setup.save': () => 'Speichern',
    'setup.save_tooltip': () => 'Speichert alle Einstellungen',


    'stats.heading': () => 'Statistiken',
    'stats.process_memory': () => 'Prozessspeicher',


    'log.heading': () => 'Protokoll',

    'confirm.yes': () => 'Ja',
    'confirm.cancel': () => 'Abbrechen',
    'confirm.shutdown_text': () => 'autoOr-simg vollständig beenden? Dies stoppt die Einhängungen und beendet das Programm.',
    'confirm.restart_text': () => 'autoOr-simg jetzt neu starten? Dies stoppt die Einhängungen und startet sofort eine neue Instanz.',

    'dirbrowser.up': () => '↑ Nach oben',
    'dirbrowser.select': () => 'Diesen Ordner auswählen',
    'dirbrowser.cancel': () => 'Abbrechen',

    'theme.light': () => 'Hell',
    'theme.dark': () => 'Dunkel',
    'attribution.text': () => 'autoOr-simg ist eine inoffizielle Go-Neuimplementierung von <a href="https://github.com/kubilus1/autoortho" target="_blank" rel="noopener">kubilus1s AutoOrtho</a> — unser Dank gilt dem ursprünglichen Projekt und seinem Autor.',

    'settings.tooltip': () => 'Einstellungen',
    'settings.heading': () => 'Einstellungen',
    'settings.close': () => 'Schließen',
    'settings.language_label': () => 'Sprache',
    'settings.theme_label': () => 'Design',
    'settings.demo_mode_label': () => 'Vorführmodus',
    'settings.demo_mode_hint': () => 'Verbirgt deinen Benutzernamen in den Pfadfeldern für X-Plane/Szenerie/Cache/Downloads sowie im Protokollblock — für Screenshots und Bildschirmaufnahmen. Ändert nur die Anzeige, nicht die tatsächlich gespeicherten Werte. Betrifft nur diesen Browser-Tab, wird nicht in der Konfiguration gespeichert.',
    'settings.demo_mode_enable': () => 'Vorführmodus aktivieren',
    'settings.background_label': () => 'Hintergrund',
    'settings.background_hint': () => 'Wähle ein Foto, das dezent hinter der Seite angezeigt wird — die Panels bleiben deckend, sodass alles lesbar bleibt.',
    'settings.choose_background': () => 'Bild wählen…',
    'settings.remove_background': () => 'Hintergrund entfernen',
    'settings.opacity_label': () => 'Deckkraft',
    'settings.background_too_large': () => 'Dieses Bild konnte nicht gespeichert werden (zu groß für den Browser-Speicher) — versuche ein kleineres Foto.',
    'settings.mascot_label': () => 'Natalia',
    'settings.mascot_hint': () => 'Ein kleines Mädchen in der Ecke, das deinem Cursor mit den Augen folgt. Klick sie an für einen Tipp.',
    'settings.mascot_outfit': () => 'Outfit',
    'mascot.outfit_jetfighter': () => 'Jäger',
    'mascot.outfit_acrobatic': () => 'Kunstflieger',
    'mascot.outfit_airliner': () => 'Linienflugzeug',
    'mascot.outfit_agricultural': () => 'Agrarflieger',
  },
};

// ruMountWord picks the right plural form of "подключение" (connection,
// used here for "mount") — Russian needs three forms (1, 2-4, 5+ with the
// usual 11-14 exception), not the two forms English/Spanish get by with.
function ruPluralWord(n, one, few, many) {
  const mod10 = n % 10;
  const mod100 = n % 100;
  if (mod10 === 1 && mod100 !== 11) return one;
  if (mod10 >= 2 && mod10 <= 4 && (mod100 < 10 || mod100 >= 20)) return few;
  return many;
}

function ruMountWord(n) {
  return ruPluralWord(n, 'подключение', 'подключения', 'подключений');
}

function ruInstallWord(n) {
  return ruPluralWord(n, 'установка', 'установки', 'установок');
}

const LANG_STORAGE_KEY = 'autoortho_lang';

function detectDefaultLang() {
  const nav = ((navigator.language || 'en').split('-')[0] || 'en').toLowerCase();
  return SUPPORTED_LANGS.includes(nav) ? nav : 'en';
}

function loadStoredLang() {
  try {
    const stored = localStorage.getItem(LANG_STORAGE_KEY);
    if (stored && SUPPORTED_LANGS.includes(stored)) return stored;
  } catch (e) {
    // localStorage unavailable (private browsing, blocked site data) —
    // fall through to browser-language detection for this load.
  }
  return detectDefaultLang();
}

let currentLang = loadStoredLang();

function t(key, params) {
  const dict = I18N[currentLang] || I18N.en;
  const fn = dict[key] || I18N.en[key];
  if (!fn) return key;
  return fn(params || {});
}

// setLanguage persists the choice and re-renders everything — both the
// static data-i18n/data-i18n-html chrome and (via the caller's onChange)
// any dynamically-built content (region rows, status text) that embeds
// translated strings.
function setLanguage(lang, onChange) {
  currentLang = SUPPORTED_LANGS.includes(lang) ? lang : 'en';
  try {
    localStorage.setItem(LANG_STORAGE_KEY, currentLang);
  } catch (e) {
    // Non-fatal — the choice just won't survive a reload this session.
  }
  applyStaticTranslations();
  if (typeof onChange === 'function') onChange();
}

// applyStaticTranslations walks every element carrying data-i18n (plain
// text content) or data-i18n-html (the four Setup-block hints, which
// embed <code> tags around literal paths that must survive translation
// unescaped) and fills in the current language's string.
function applyStaticTranslations() {
  document.documentElement.dir = RTL_LANGS.includes(currentLang) ? 'rtl' : 'ltr';
  document.querySelectorAll('[data-i18n]').forEach((el) => {
    el.textContent = t(el.dataset.i18n);
  });
  document.querySelectorAll('[data-i18n-html]').forEach((el) => {
    el.innerHTML = t(el.dataset.i18nHtml);
  });
  document.querySelectorAll('[data-i18n-title]').forEach((el) => {
    el.title = t(el.dataset.i18nTitle);
  });
  document.querySelectorAll('.lang-btn').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.lang === currentLang);
  });
  document.querySelectorAll('.theme-btn').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.theme === currentTheme);
  });
}

// --- Light/dark theme -------------------------------------------------
// Same detect-then-persist-the-explicit-choice pattern as the language
// switcher above: honor the OS/browser's prefers-color-scheme on first
// load, then remember whatever the user actually clicks.

const THEME_STORAGE_KEY = 'autoortho_theme';

function detectDefaultTheme() {
  return window.matchMedia && window.matchMedia('(prefers-color-scheme: light)').matches
    ? 'light'
    : 'dark';
}

function loadStoredTheme() {
  try {
    const stored = localStorage.getItem(THEME_STORAGE_KEY);
    if (stored === 'light' || stored === 'dark') return stored;
  } catch (e) {
    // localStorage unavailable — fall through to OS-preference detection.
  }
  return detectDefaultTheme();
}

let currentTheme = loadStoredTheme();

// applyTheme sets data-theme on <html> — style.css's light-mode variable
// overrides are scoped to :root[data-theme="light"], mirroring exactly how
// Claude Artifacts' own theme convention works, just hand-applied here
// instead of host-driven.
function applyTheme() {
  document.documentElement.dataset.theme = currentTheme;
  document.querySelectorAll('.theme-btn').forEach((btn) => {
    btn.classList.toggle('active', btn.dataset.theme === currentTheme);
  });
}

function setTheme(theme) {
  currentTheme = theme === 'light' ? 'light' : 'dark';
  try {
    localStorage.setItem(THEME_STORAGE_KEY, currentTheme);
  } catch (e) {
    // Non-fatal — the choice just won't survive a reload this session.
  }
  applyTheme();
}
