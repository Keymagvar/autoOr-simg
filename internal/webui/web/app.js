// DESIGN.md §3: the server is the single source of truth. Every control
// below sends a command over the one WebSocket and waits for the server's
// broadcast to actually update what's on screen — nothing here flips its
// own label/state on click.

let ws;
const PAGE_BUILD = document.querySelector('meta[name="page-build"]').content;
let state = null;

function send(action, data) {
  if (ws && ws.readyState === WebSocket.OPEN) {
    ws.send(JSON.stringify({ action, data, build: PAGE_BUILD }));
  }
}

function connect() {
  const proto = location.protocol === 'https:' ? 'wss' : 'ws';
  ws = new WebSocket(`${proto}://${location.host}/ws`);

  ws.onopen = () => setStatusText(t('status.connected'));
  ws.onclose = () => {
    setStatusText(t('status.disconnected'));
    setTimeout(connect, 2000);
  };
  ws.onerror = () => {};

  ws.onmessage = (evt) => {
    const msg = JSON.parse(evt.data);
    switch (msg.type) {
      case 'snapshot':
        if (reloadIfUpdated(msg.data.build)) return;
        state = msg.data;
        renderAll();
        showUpdated();
        send('route_list');
        break;
      case 'flight_plans':
        renderPlanList(msg.data);
        break;
      case 'route_changed':
        send('route_list');
        break;
      case 'run_state_changed':
        state.running = msg.data.running;
        state.live = msg.data.live;
        renderRunState();
        renderLive();
        break;
      case 'tick':
        state.running = msg.data.running;
        state.live = msg.data.live;
        state.stats = msg.data.stats;
        renderRunState();
        renderLive();
        renderStats();
        break;
      case 'log_line':
        appendLog(msg.data);
        break;
      case 'config_saved':
        state.config = msg.data;
        renderConfig();
        flashSaveStatus(t('status.saved'));
        break;
      case 'trimmed':
        flashSaveStatus(t('status.trimmed', { mb: (msg.data.bytes_freed / 1048576).toFixed(0) }));
        break;
      case 'error':
        flashSaveStatus(t('status.error', { msg: msg.data }), true);
        break;
    }
  };
}

// The app was updated while this tab stayed open: load its new page. Once
// per build, so that a page some cache keeps serving cannot loop.
function reloadIfUpdated(build) {
  if (build === PAGE_BUILD || sessionStorage.getItem('reloaded-for') === build) return false;
  sessionStorage.setItem('reloaded-for', build);
  const unsaved = document.getElementById('btn-save').classList.contains('save-dirty');
  sessionStorage.setItem('page-updated', unsaved ? 'unsaved' : 'clean');
  location.reload();
  return true;
}

function showUpdated() {
  const how = sessionStorage.getItem('page-updated');
  if (!how) return;
  sessionStorage.removeItem('page-updated');
  flashSaveStatus(t(how === 'unsaved' ? 'status.page_updated_unsaved' : 'status.page_updated'));
}

function setStatusText(text) {
  document.getElementById('status-text').textContent = text;
}

function renderAll() {
  renderRunState();
  renderConfig();
  renderStats();
  renderLive();
  renderLogs();
}

function renderRunState() {
  const dot = document.getElementById('status-dot');
  const text = document.getElementById('status-text');
  dot.classList.toggle('on', !!state.running);
  text.textContent = state.running ? t('status.live_running') : t('status.stopped');
  document.getElementById('btn-run').disabled = !!state.running;
  document.getElementById('btn-stop').disabled = !state.running;
}

// Texture zoom choices: 15 is soft but light, 16 the default, 17+ heavy
// (each level is 4x the downloads and disk of the one below).
const TEXTURE_ZOOMS = [14, 15, 16, 17, 18];
// Sharper zoom around airports; 0 = same as everywhere else.
const AIRPORT_ZOOMS = [0, 17, 18, 19];
// Zoom of towns with automatic detail; 0 = same as the countryside.
const TOWN_ZOOMS = [0, 16, 17, 18];

function syncTownZoom() {
  document.getElementById('cfg-town_zoom').disabled = !document.getElementById('cfg-auto_detail').checked;
}

const PROVIDER_NAMES = {
  ARC: 'ArcGIS (Esri)', BI: 'Bing', EOX: 'Sentinel-2 cloudless (10 m)', FIREFLY: 'Esri Firefly',
  GO2: 'Google', NAIP: 'NAIP (USA)', USGS: 'USGS (USA)',
};

function populateSelect(selectId, values, value, labelFn) {
  const sel = document.getElementById(selectId);
  sel.innerHTML = '';
  const all = values.includes(value) ? values : [...values, value];
  for (const v of all) {
    const o = document.createElement('option');
    o.value = String(v);
    o.textContent = labelFn ? labelFn(v) : String(v);
    if (v === value) o.selected = true;
    sel.appendChild(o);
  }
}

// Metres per pixel at the aircraft's latitude (equator before X-Plane connects).
function zoomLabel(z) {
  const p = state && state.live && state.live.position;
  const lat = p ? p.lat : 0;
  const mpp = 156543.03 * Math.cos(lat * Math.PI / 180) / Math.pow(2, z);
  return `${z}  (~${mpp.toFixed(1)} m/px)`;
}

function renderConfig() {
  const c = state.config;
  detectedUsername = detectUsername(c);
  setPathInputValue('cfg-xplane_path', c.xplane_path);
  setPathInputValue('cfg-cache_dir', c.cache_dir);
  document.getElementById('cfg-auto_open_ui').checked = !!c.auto_open_ui;

  const maptypes = c.maptypes || [];
  populateSelect('cfg-maptype_override', ['', ...maptypes], c.maptype_override || '',
    (m) => (m ? (PROVIDER_NAMES[m] ? `${m} - ${PROVIDER_NAMES[m]}` : m) : t('live.maptype_default')));
  populateSelect('cfg-texture_zoom', TEXTURE_ZOOMS, c.texture_zoom, zoomLabel);
  populateSelect('cfg-airport_zoom', AIRPORT_ZOOMS, c.airport_zoom,
    (z) => (z ? zoomLabel(z) : t('live.airport_zoom_same')));
  populateSelect('cfg-town_zoom', TOWN_ZOOMS, c.town_zoom,
    (z) => (z ? zoomLabel(z) : t('live.airport_zoom_same')));
  document.getElementById('cfg-auto_detail').checked = !!c.auto_detail;
  syncTownZoom();
  setVal('cfg-textures', c.textures);
  setVal('cfg-ring', c.ring);
  setVal('cfg-square_workers', c.square_workers);
  setVal('cfg-texture_workers', c.texture_workers);
  setVal('cfg-fetch_threads', c.fetch_threads);
  document.getElementById('cfg-auto_start').checked = !!c.auto_start;
  document.getElementById('cfg-auto_reload').checked = !!c.auto_reload;
  setVal('cfg-disk_limit_gb', c.disk_limit_gb);
  setVal('cfg-min_free_gb', c.min_free_gb);
  for (const k of PHOTO_COLOURS) setVal(`cfg-photo_${k}`, c[`photo_${k}`] || 0);
  updateColorPreview();

  // Values above came from the server, not the user: nothing to save yet.
  markSaveDirty(false);
}

// --- Save button dirty/clean indicator ------------------------------------
// Green (#btn-save.save-clean) means the form matches what's on disk;
// yellow (#btn-save.save-dirty) means a control changed since the last save.
function markSaveDirty(dirty) {
  const btn = document.getElementById('btn-save');
  btn.classList.toggle('save-dirty', dirty);
  btn.classList.toggle('save-clean', !dirty);
}

function setupSaveDirtyTracking() {
  document.querySelectorAll('[id^="cfg-"]').forEach((el) => {
    el.addEventListener('input', () => markSaveDirty(true));
    el.addEventListener('change', () => markSaveDirty(true));
  });
}

function setVal(id, v) {
  const el = document.getElementById(id);
  if (document.activeElement !== el) el.value = v;
}

function renderStats() {
  const s = state.stats || {};
  document.getElementById('stat-rss').textContent = s.process_rss_bytes
    ? `${(s.process_rss_bytes / (1 << 20)).toFixed(0)} MB / ${(s.total_system_mem_bytes / (1 << 20)).toFixed(0)} MB`
    : '-';
  const pack = (state.live && state.live.pack_dir) || '';
  document.getElementById('stat-pack').textContent = pack ? redactUsername(pack) : '-';
  renderDisk();
}

function fmtGB(b) {
  return `${(b / (1 << 30)).toFixed(1)} GB`;
}

// --- Photo colours --------------------------------------------------------

const PHOTO_COLOURS = ['brightness', 'contrast', 'saturation', 'warmth'];
let colorSample = 0;
let colorShown = '';
let colorBusy = false;

// The server applies the sliders with the code that builds the textures. One
// request at a time; the newest slider positions follow when it is done.
function updateColorPreview() {
  const v = PHOTO_COLOURS.map((k) => document.getElementById(`cfg-photo_${k}`).value);
  PHOTO_COLOURS.forEach((k, i) => {
    document.getElementById(`val-photo_${k}`).textContent = v[i] > 0 ? `+${v[i]}` : v[i];
  });
  const before = `/api/color-preview?n=${colorSample}`;
  const after = `${before}&b=${v[0]}&c=${v[1]}&s=${v[2]}&w=${v[3]}`;
  if (colorBusy || colorShown === after) return;
  colorBusy = true;
  const img = document.getElementById('color-after');
  const orig = document.getElementById('color-before');
  const done = (ok) => {
    colorBusy = false;
    colorShown = after;
    document.getElementById('color-none').classList.toggle('hidden', ok);
    document.querySelector('.color-preview').classList.toggle('hidden', !ok);
    if (ok) {
      updateColorPreview();
    } else { // the first photos may come in meanwhile
      setTimeout(() => { colorShown = ''; updateColorPreview(); }, 15000);
    }
  };
  img.onload = () => {
    if (orig.dataset.src !== before) {
      orig.dataset.src = before;
      orig.src = before;
    }
    done(true);
  };
  img.onerror = () => done(false);
  img.src = after;
}

function setupColorPreview() {
  for (const k of PHOTO_COLOURS) {
    document.getElementById(`cfg-photo_${k}`).addEventListener('input', updateColorPreview);
  }
  document.getElementById('btn-color-next').onclick = () => { colorSample++; updateColorPreview(); };
  document.getElementById('btn-color-reset').onclick = () => {
    for (const k of PHOTO_COLOURS) document.getElementById(`cfg-photo_${k}`).value = 0;
    markSaveDirty(true);
    updateColorPreview();
  };
}

function renderDisk() {
  const d = (state.live && state.live.running && state.live.disk) || null;
  const set = (id, v) => { document.getElementById(id).textContent = v; };
  const note = (id, text) => {
    set(id, text);
    document.getElementById(id).classList.toggle('hidden', !text);
  };
  const bar = document.getElementById('disk-bar-fill');
  if (!d || !d.limit) {
    for (const id of ['stat-disk', 'stat-cache', 'stat-scenery', 'stat-free', 'stat-freed']) set(id, '-');
    bar.style.width = '0%';
    for (const id of ['disk-paused', 'disk-tight', 'disk-horizon']) note(id, '');
    return;
  }
  const used = d.cache_bytes + d.scenery_bytes;
  const pct = Math.min(100, 100 * used / d.limit);
  set('stat-disk', `${fmtGB(used)} / ${fmtGB(d.limit)}`);
  bar.style.width = `${pct.toFixed(1)}%`;
  bar.classList.toggle('warn', pct >= 95);
  set('stat-cache', fmtGB(d.cache_bytes));
  set('stat-scenery', fmtGB(d.scenery_bytes));
  set('stat-free', t('stats.free_val', { free: fmtGB(d.free_bytes), min: fmtGB(d.min_free) }));
  set('stat-freed', t('stats.freed_val', {
    total: fmtGB(d.cache_freed + d.scenery_freed), n: d.shrunk,
  }));
  note('disk-paused', d.paused ? t('stats.paused', { why: d.paused }) : '');
  note('disk-tight', d.tight ? t('stats.tight') : '');
  note('disk-horizon', d.horizon_km ? t('stats.horizon', { km: Math.round(d.horizon_km) }) : '');
}

// --- Flight block ---------------------------------------------------------

function squareName(lat, lon) {
  const f = (v, w) => (v < 0 ? '-' : '+') + String(Math.abs(v)).padStart(w, '0');
  return f(lat, 2) + f(lon, 3);
}

function fmtNum(v, digits) {
  return Number(v).toLocaleString(undefined, { maximumFractionDigits: digits, minimumFractionDigits: digits });
}

function renderLive() {
  const lv = state.live || { squares: [], textures: {} };
  const p = lv.position;

  const lamp = document.getElementById('xp-lamp');
  lamp.classList.toggle('on', !!lv.xplane_connected);
  let status;
  if (!lv.running) status = t('flight.xp_stopped');
  else if (lv.xplane_connected) status = t('flight.xp_connected');
  else if (p) status = t('flight.xp_lost', { s: Math.round(p.age_sec) });
  else status = t('flight.xp_waiting');
  document.getElementById('xp-status').textContent = status;

  const set = (id, v) => { document.getElementById(id).textContent = v; };
  if (p) {
    set('ro-pos', `${fmtNum(p.lat, 4)}, ${fmtNum(p.lon, 4)}`);
    set('ro-square', squareName(Math.floor(p.lat), Math.floor(p.lon)));
    set('ro-alt', `${fmtNum(p.alt_ft, 0)} ft`);
    set('ro-agl', `${fmtNum(p.agl_ft, 0)} ft`);
    set('ro-gs', `${fmtNum(p.gs_kt, 0)} kt`);
    set('ro-trk', `${String(Math.round(((p.track_deg % 360) + 360) % 360)).padStart(3, '0')}°`);
  } else {
    for (const id of ['ro-pos', 'ro-square', 'ro-alt', 'ro-agl', 'ro-gs', 'ro-trk']) set(id, '-');
  }

  const counts = { queued: 0, building: 0, ready: 0, none: 0, failed: 0 };
  for (const sq of lv.squares || []) counts[sq.state] = (counts[sq.state] || 0) + 1;
  set('ro-sq-ready', counts.ready);
  set('ro-sq-building', counts.building);
  set('ro-sq-queued', counts.queued);
  set('ro-sq-other', `${counts.none} / ${counts.failed}`);

  const tx = lv.textures || {};
  // Each texture once (the squares' own counts repeat shared ones).
  const near = tx.cells || [];
  const needed = near.length + (tx.far_needed || 0);
  const built = near.filter((c) => c[5] > 0).length + (tx.far_built || 0);
  if (tx.mode === 'neutral') {
    set('ro-tex-done', t('flight.tex_neutral'));
    document.getElementById('tex-bar-fill').style.width = '0';
  } else {
    set('ro-tex-done', needed ? `${built} / ${needed}` : '-');
    document.getElementById('tex-bar-fill').style.width = needed ? `${(100 * built / needed).toFixed(1)}%` : '0';
  }
  set('ro-tex-busy', tx.building ?? '-');
  set('ro-tex-queued', tx.queued ?? '-');
  renderQuality(tx, p);
  const pending = document.getElementById('color-pending');
  pending.textContent = tx.recolor ? t('color.pending', { n: tx.recolor }) : '';
  pending.classList.toggle('hidden', !tx.recolor);
  document.getElementById('row-height-zoom').classList.toggle('hidden', !tx.height_zoom);
  set('ro-height-zoom', tx.height_zoom || '-');
  set('ro-tex-session', tx.degraded_session
    ? t('flight.tex_session_val', { n: tx.built_session || 0, d: tx.degraded_session })
    : String(tx.built_session ?? '-'));

  renderPlugin(lv);
  renderRoute(lv.route);
  document.getElementById('btn-reload').disabled = !lv.xplane_connected;
  document.getElementById('reload-info').textContent = lv.last_reload
    ? t('flight.reload_last', { time: new Date(lv.last_reload * 1000).toLocaleTimeString() })
    : '';
  const note = document.getElementById('reload-note');
  note.textContent = lv.reload_note ? t(`flight.reload_${lv.reload_note}`) : '';
  note.classList.toggle('hidden', !lv.reload_note);
  const gpu = lv.gpu || {};
  gpuLow = !!gpu.low;
  const gb = (b) => (b / 2 ** 30).toFixed(1);
  set('ro-gpu', gpu.total_bytes ? t('flight.gpu_val', { used: gb(gpu.used_bytes), total: gb(gpu.total_bytes) }) : '-');

  const err = document.getElementById('live-error');
  err.textContent = lv.error || '';
  err.classList.toggle('hidden', !lv.error);

  drawMap();
}

// Full-detail colours by zoom, so the bars and the inset map read alike.
function zoomColor(z) {
  if (z >= 18) return cssVar('--accent');
  return z === 17 ? '#3fc9a0' : cssVar('--ok');
}

const FAR_COLOR = '#8a9a5b';

// One bar per quality: each zoom near the aircraft, then low detail
// farther away.
function renderQuality(tx, p) {
  const box = document.getElementById('tex-quality');
  const rows = [];
  if (tx.mode !== 'neutral') {
    const lat = p ? p.lat : 0;
    for (const z of tx.near || []) {
      const m = 156543.03 * Math.cos(lat * Math.PI / 180) / Math.pow(2, z.zoom);
      rows.push([t('flight.tex_near', { z: z.zoom, m: fmtNum(m, 1) }), z.full, z.needed, zoomColor(z.zoom)]);
    }
    if (tx.far_needed) rows.push([t(tx.auto ? 'flight.tex_far_auto' : 'flight.tex_far', { km: tx.near_km }), tx.far_built, tx.far_needed, FAR_COLOR]);
  }
  if (tx.mode !== 'neutral' && tx.route_needed) {
    rows.push([t('flight.tex_route'), tx.route_built || 0, tx.route_needed, ROUTE_COLOR]);
  }
  while (box.children.length > rows.length) box.lastChild.remove();
  while (box.children.length < rows.length) {
    const d = document.createElement('div');
    d.className = 'tex-q';
    d.innerHTML = '<div class="stat-row"><span></span><span></span></div><div class="tex-bar"><div></div></div>';
    box.appendChild(d);
  }
  rows.forEach(([label, have, need, color], i) => {
    const d = box.children[i];
    const [name, val] = d.querySelectorAll('span');
    name.textContent = label;
    val.textContent = `${have} / ${need}`;
    const fill = d.querySelector('.tex-bar div');
    fill.style.width = `${(100 * have / need).toFixed(1)}%`;
    fill.style.background = color;
  });
}

// Inset: the textures near the aircraft one by one. Outline: waiting;
// faint: low detail; solid: full detail, coloured by zoom.
function drawInset(ctx, lv, W, H, freeW) {
  const tx = lv.textures || {}, p = lv.position;
  if (!p || tx.mode === 'neutral' || !(tx.cells || []).length) return;
  const size = Math.round(Math.max(Math.min(H * 0.62, freeW - 16), W * 0.2));
  const x0 = 8, y0 = 8, head = 18;
  ctx.save();
  ctx.fillStyle = cssVar('--panel');
  ctx.strokeStyle = cssVar('--border');
  ctx.lineWidth = 1;
  ctx.fillRect(x0, y0, size, size + head);
  ctx.strokeRect(x0 + 0.5, y0 + 0.5, size, size + head);
  ctx.fillStyle = cssVar('--text');
  ctx.textAlign = 'left';
  ctx.textBaseline = 'middle';
  ctx.fillText(t('flight.inset', { km: tx.near_km }), x0 + 6, y0 + head / 2 + 1, size - 12);
  ctx.beginPath();
  ctx.rect(x0, y0 + head, size, size);
  ctx.clip();
  const mx = x0 + size / 2, my = y0 + head + size / 2;
  const kmPx = size / 2 / (tx.near_km * 1.25);
  const ky = 111.2 * kmPx, kx = ky * Math.cos(p.lat * Math.PI / 180);
  for (const [w, s, e, n, zoom, q] of tx.cells) {
    const a = mx + (w - p.lon) * kx, b = my - (n - p.lat) * ky;
    const cw = (e - w) * kx, ch = (n - s) * ky;
    const col = q ? zoomColor(zoom) : cssVar('--muted');
    if (q) {
      ctx.globalAlpha = q === 2 ? 0.75 : 0.2;
      ctx.fillStyle = col;
      ctx.fillRect(a, b, cw, ch);
    }
    ctx.globalAlpha = q === 2 ? 1 : 0.6;
    ctx.strokeStyle = q === 2 ? cssVar('--panel') : col;
    ctx.strokeRect(a + 0.5, b + 0.5, cw - 1, ch - 1);
  }
  ctx.globalAlpha = 1;
  ctx.strokeStyle = cssVar('--muted');
  ctx.setLineDash([3, 3]);
  ctx.beginPath();
  ctx.arc(mx, my, tx.near_km * kmPx, 0, 2 * Math.PI);
  ctx.stroke();
  ctx.setLineDash([]);
  drawAircraft(ctx, mx, my, p, lv.xplane_connected);
  ctx.restore();
}

// Aircraft: a chevron pointing along the track.
function drawAircraft(ctx, x, y, p, connected) {
  ctx.save();
  ctx.translate(x, y);
  ctx.rotate((p.track_deg || 0) * Math.PI / 180);
  ctx.beginPath();
  ctx.moveTo(0, -11); ctx.lineTo(7, 8); ctx.lineTo(0, 4); ctx.lineTo(-7, 8); ctx.closePath();
  // white: the inset's sharpest textures have the accent colour
  ctx.fillStyle = connected ? '#ffffff' : cssVar('--muted');
  ctx.strokeStyle = '#10151f';
  ctx.lineWidth = 1.5;
  ctx.fill();
  ctx.stroke();
  ctx.restore();
}

// The map is an equirectangular view centred on the aircraft (or on the
// tracked squares before X-Plane connects), longitude scaled by cos(lat)
// so squares keep their real proportions.
const map = { cx: null, cy: null, degPx: 52, hit: [] };

function cssVar(name) {
  return getComputedStyle(document.documentElement).getPropertyValue(name).trim();
}

const ROUTE_COLOR = '#d66bd6';

function drawMap() {
  const canvas = document.getElementById('live-map');
  if (!canvas || !state) return;
  const dpr = window.devicePixelRatio || 1;
  const cssW = canvas.clientWidth || 900;
  const cssH = Math.round(cssW * 520 / 900);
  if (canvas.width !== Math.round(cssW * dpr)) {
    canvas.width = Math.round(cssW * dpr);
    canvas.height = Math.round(cssH * dpr);
  }
  const ctx = canvas.getContext('2d');
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  const W = cssW, H = cssH;
  ctx.clearRect(0, 0, W, H);

  const lv = state.live || { squares: [] };
  const sqs = lv.squares || [];
  const p = lv.position;
  if (p) {
    map.cx = p.lon; map.cy = p.lat;
  } else if (sqs.length) {
    map.cx = sqs.reduce((a, s) => a + s.lon + 0.5, 0) / sqs.length;
    map.cy = sqs.reduce((a, s) => a + s.lat + 0.5, 0) / sqs.length;
  }
  const muted = cssVar('--muted'), border = cssVar('--border'), text = cssVar('--text');
  if (map.cx === null) {
    ctx.fillStyle = muted;
    ctx.font = '13px sans-serif';
    ctx.textAlign = 'center';
    ctx.fillText(t('flight.map_empty'), W / 2, H / 2);
    map.hit = [];
    return;
  }
  // Fit about 11 x 6.5 squares.
  const kx = Math.cos(map.cy * Math.PI / 180);
  const degPx = Math.min(W / (11 * kx), H / 6.5);
  const X = (lon) => W / 2 + (lon - map.cx) * degPx * kx;
  const Y = (lat) => H / 2 - (lat - map.cy) * degPx;

  // Graticule.
  const lon0 = Math.floor(map.cx - W / (2 * degPx * kx)) - 1, lon1 = Math.ceil(map.cx + W / (2 * degPx * kx)) + 1;
  const lat0 = Math.floor(map.cy - H / (2 * degPx)) - 1, lat1 = Math.ceil(map.cy + H / (2 * degPx)) + 1;
  ctx.strokeStyle = border;
  ctx.lineWidth = 1;
  ctx.beginPath();
  for (let lo = lon0; lo <= lon1; lo++) { ctx.moveTo(Math.round(X(lo)) + 0.5, 0); ctx.lineTo(Math.round(X(lo)) + 0.5, H); }
  for (let la = lat0; la <= lat1; la++) { ctx.moveTo(0, Math.round(Y(la)) + 0.5); ctx.lineTo(W, Math.round(Y(la)) + 0.5); }
  ctx.stroke();

  const colors = {
    queued: '#5b6b82', building: cssVar('--warn'), ready: cssVar('--ok'), failed: cssVar('--bad'),
  };
  map.hit = [];
  ctx.font = `${Math.max(9, Math.min(12, degPx / 6))}px "B612 Mono", ui-monospace, monospace`;
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  for (const s of sqs) {
    const x0 = X(s.lon), x1 = X(s.lon + 1), y0 = Y(s.lat + 1), y1 = Y(s.lat);
    const w = x1 - x0, h = y1 - y0;
    if (x1 < 0 || x0 > W || y1 < 0 || y0 > H) continue;
    map.hit.push({ s, x0, y0, x1, y1 });
    if (s.state === 'none') {
      ctx.setLineDash([4, 3]);
      ctx.strokeStyle = muted;
      ctx.strokeRect(x0 + 2.5, y0 + 2.5, w - 5, h - 5);
      ctx.setLineDash([]);
      continue;
    }
    const col = colors[s.state] || muted;
    ctx.globalAlpha = s.state === 'ready' ? 0.28 : 0.45;
    ctx.fillStyle = col;
    ctx.fillRect(x0 + 2, y0 + 2, w - 4, h - 4);
    ctx.globalAlpha = 1;
    // Ready squares fill from the bottom as their textures are built.
    if (s.state === 'ready' && s.textures > 0 && lv.textures && lv.textures.mode !== 'neutral') {
      const f = s.textures_built / s.textures;
      ctx.globalAlpha = 0.6;
      ctx.fillRect(x0 + 2, y1 - 2 - (h - 4) * f, w - 4, (h - 4) * f);
      ctx.globalAlpha = 1;
    }
    ctx.strokeStyle = s.route ? ROUTE_COLOR : col;
    ctx.lineWidth = 1.5;
    if (s.route) ctx.setLineDash([5, 3]);
    ctx.strokeRect(x0 + 2, y0 + 2, w - 4, h - 4);
    ctx.setLineDash([]);
    if (degPx > 40) {
      ctx.fillStyle = text;
      ctx.fillText(squareName(s.lat, s.lon), (x0 + x1) / 2, (y0 + y1) / 2 - 7);
      if (s.textures > 0 && lv.textures && lv.textures.mode !== 'neutral') {
        ctx.fillStyle = muted;
        ctx.fillText(`${s.textures_built}/${s.textures}`, (x0 + x1) / 2, (y0 + y1) / 2 + 8);
      }
    }
  }

  if (lv.route && lv.route.points.length > 1) {
    ctx.strokeStyle = ROUTE_COLOR;
    ctx.lineWidth = 2.5;
    ctx.lineJoin = 'round';
    ctx.beginPath();
    lv.route.points.forEach(([la, lo], i) => (i ? ctx.lineTo(X(lo), Y(la)) : ctx.moveTo(X(lo), Y(la))));
    ctx.stroke();
    ctx.fillStyle = ROUTE_COLOR;
    for (const [la, lo] of lv.route.points) {
      ctx.beginPath();
      ctx.arc(X(lo), Y(la), 3, 0, 2 * Math.PI);
      ctx.fill();
    }
  }

  if (p) {
    // X-Plane's loaded area: 4 columns around the nearest whole longitude,
    // 3 rows around the aircraft's row (same rule as internal/live.Window).
    const c0 = Math.round(p.lon) - 2, r0 = Math.floor(p.lat) - 1;
    ctx.strokeStyle = cssVar('--accent');
    ctx.lineWidth = 2;
    ctx.strokeRect(X(c0), Y(r0 + 3), X(c0 + 4) - X(c0), Y(r0) - Y(r0 + 3));

    drawAircraft(ctx, X(p.lon), Y(p.lat), p, lv.xplane_connected);
  }
  const left = Math.min(W, ...map.hit.map((q) => q.x0));
  drawInset(ctx, lv, W, H, left);
}

// --- Flight plan ------------------------------------------------------------

function renderPlanList(d) {
  const sel = document.getElementById('route-select');
  const keep = sel.value;
  sel.innerHTML = '';
  const files = d.files || [];
  if (!files.length) {
    const o = document.createElement('option');
    o.value = '';
    o.textContent = t('route.none_saved');
    sel.appendChild(o);
    sel.title = d.dir ? redactUsername(d.dir) : '';
  }
  for (const f of files) {
    const o = document.createElement('option');
    o.value = f.name;
    o.textContent = `${f.name}  (${new Date(f.modified * 1000).toLocaleString()})`;
    sel.appendChild(o);
  }
  if (files.some((f) => f.name === keep)) sel.value = keep;
  document.getElementById('btn-route-load').disabled = !files.length;
}

function renderRoute(r) {
  const info = document.getElementById('route-info');
  info.textContent = r
    ? t('route.info', { name: r.name, wp: r.points.length, km: Math.round(r.length_km), sq: r.squares })
    : t('route.none_loaded');
  document.getElementById('btn-route-clear').disabled = !r;
}

const PLUGIN_NEVER_KEY = 'autoortho.plugin_never_ask';
let pluginLater = false; // "Not now": until the page is opened again

function pluginNever() {
  try { return localStorage.getItem(PLUGIN_NEVER_KEY) === '1'; } catch { return false; }
}

function renderPlugin(lv) {
  const p = lv.plugin || {};
  const here = p.state === 'installed' || p.state === 'outdated';
  let text = '';
  if (p.state === 'unsupported') text = t('plugin.unsupported');
  else if (p.state === 'missing') text = p.connected ? t('plugin.removed_running') : t('plugin.missing');
  else if (p.state === 'outdated') text = t('plugin.outdated');
  else if (p.state === 'installed') {
    if (p.connected) text = p.running_version === p.version ? t('plugin.connected', { v: p.version }) : t('plugin.restart', { v: p.version });
    else text = lv.xplane_connected ? t('plugin.inactive') : t('plugin.waiting');
  }
  document.querySelector('.plugin-row').classList.toggle('hidden', !text);
  document.getElementById('plugin-status').textContent = text;
  document.getElementById('plugin-lamp').classList.toggle('on', p.state === 'installed' && !!p.connected && p.running_version === p.version);
  const inst = document.getElementById('btn-plugin-install');
  inst.classList.toggle('hidden', p.state !== 'missing' && p.state !== 'outdated');
  inst.textContent = t(p.state === 'outdated' ? 'plugin.update' : 'plugin.install');
  document.getElementById('btn-plugin-remove').classList.toggle('hidden', !here);
  document.getElementById('plugin-banner').classList.toggle('hidden', p.state !== 'missing' || pluginLater || pluginNever());
}

function setupPlugin() {
  const on = (id, fn) => { document.getElementById(id).onclick = fn; };
  on('btn-plugin-install', () => send('plugin_install'));
  on('btn-plugin-offer-install', () => send('plugin_install'));
  on('btn-plugin-remove', () => confirmAction(t('plugin.confirm_remove'), () => {
    pluginLater = true; // removed on purpose: don't offer it right back
    send('plugin_remove');
  }));
  on('btn-plugin-later', () => { pluginLater = true; renderPlugin(state.live || {}); });
  on('btn-plugin-never', () => {
    pluginLater = true;
    try { localStorage.setItem(PLUGIN_NEVER_KEY, '1'); } catch { /* asks again next time */ }
    renderPlugin(state.live || {});
  });
}

// Too little free video memory for a scenery reload; set on every render.
let gpuLow = false;

function setupReload() {
  document.getElementById('btn-reload').addEventListener('click', () => {
    if (!gpuLow || window.confirm(t('flight.reload_confirm'))) send('reload_scenery');
  });
}

function setupRoute() {
  const sel = document.getElementById('route-select');
  sel.addEventListener('focus', () => send('route_list'));
  document.getElementById('btn-route-load').addEventListener('click', () => {
    if (sel.value) send('route_load', { name: sel.value });
  });
  document.getElementById('btn-route-clear').addEventListener('click', () => send('route_clear'));
  document.getElementById('route-file').addEventListener('change', (ev) => {
    const f = ev.target.files[0];
    ev.target.value = '';
    if (!f) return;
    if (f.size > 1 << 20) {
      flashSaveStatus(t('status.error', { msg: t('route.too_big') }), true);
      return;
    }
    f.text().then((content) => send('route_load', { name: f.name, content }));
  });
}

function setupMap() {
  const canvas = document.getElementById('live-map');
  const tip = document.getElementById('map-tooltip');
  canvas.addEventListener('mousemove', (ev) => {
    const r = canvas.getBoundingClientRect();
    const x = ev.clientX - r.left, y = ev.clientY - r.top;
    const h = map.hit.find((q) => x >= q.x0 && x < q.x1 && y >= q.y0 && y < q.y1);
    if (!h) { tip.classList.add('hidden'); return; }
    const s = h.s;
    const lines = [`${squareName(s.lat, s.lon)}  ${t('state.' + s.state)}`];
    if (s.textures) lines.push(t('flight.tip_textures', { b: s.textures_built, n: s.textures }));
    if (s.build_ms) lines.push(t('flight.tip_build', { s: (s.build_ms / 1000).toFixed(1) }));
    if (s.route) lines.push(t('flight.tip_route'));
    if (s.error) lines.push(s.error);
    tip.textContent = lines.join('\n');
    tip.style.left = `${Math.min(x + 14, r.width - 200)}px`;
    tip.style.top = `${y + 14}px`;
    tip.classList.remove('hidden');
  });
  canvas.addEventListener('mouseleave', () => tip.classList.add('hidden'));
  window.addEventListener('resize', drawMap);
}

// rawLogLines tracks every line ever shown (initial snapshot + each live
// log_line message) in its original, unredacted form — so toggling demo
// mode can re-render the whole visible history through redactUsername
// without losing anything appended since the last full renderLogs() call,
// which only state.logs (the initial snapshot) would do.
let rawLogLines = [];

function renderLogs() {
  rawLogLines = state.logs || [];
  const pre = document.getElementById('log');
  pre.textContent = rawLogLines.map(redactUsername).join('\n');
  pre.scrollTop = pre.scrollHeight;
}

function appendLog(line) {
  rawLogLines.push(line);
  const pre = document.getElementById('log');
  pre.textContent += (pre.textContent ? '\n' : '') + redactUsername(line);
  pre.scrollTop = pre.scrollHeight;
}

// rerenderLogsFromBuffer redraws the Log block from rawLogLines (not
// state.logs) — used when demo mode is toggled, so already-streamed lines
// since the last full renderLogs() aren't lost.
function rerenderLogsFromBuffer() {
  const pre = document.getElementById('log');
  pre.textContent = rawLogLines.map(redactUsername).join('\n');
  pre.scrollTop = pre.scrollHeight;
}

function flashSaveStatus(text, isError) {
  const el = document.getElementById('save-status');
  el.textContent = text;
  el.style.color = isError ? 'var(--error-text)' : '';
  setTimeout(() => { if (el.textContent === text) el.textContent = ''; }, 4000);
}

function confirmAction(text, onYes) {
  const overlay = document.getElementById('confirm-overlay');
  document.getElementById('confirm-text').textContent = text;
  overlay.classList.remove('hidden');
  const yes = document.getElementById('confirm-yes');
  const no = document.getElementById('confirm-no');
  const cleanup = () => {
    overlay.classList.add('hidden');
    yes.onclick = null;
    no.onclick = null;
  };
  yes.onclick = () => { cleanup(); onYes(); };
  no.onclick = cleanup;
}

// --- Directory browser ------------------------------------------------
// A plain REST round trip against the server's own filesystem, not a
// WebSocket command: picking a folder is a local, read-only UI action,
// not server state DESIGN.md §3 needs to broadcast to other tabs. This
// only works because the web UI is loopback-bound (§10) — the server and
// the browser hitting it are the same machine.

let dirBrowserTargetId = null;

function openDirBrowser(targetInputId) {
  dirBrowserTargetId = targetInputId;
  const startPath = pathFieldValue(targetInputId).trim();
  document.getElementById('dirbrowser-up').disabled = false;
  document.getElementById('dirbrowser-overlay').classList.remove('hidden');
  loadDirBrowser(startPath);
}

function closeDirBrowser() {
  document.getElementById('dirbrowser-overlay').classList.add('hidden');
  dirBrowserTargetId = null;
}

function loadDirBrowser(path) {
  const url = '/api/browse' + (path ? '?path=' + encodeURIComponent(path) : '');
  fetch(url)
    .then(async (resp) => {
      const body = await resp.json();
      if (!resp.ok) throw new Error(body.error || `HTTP ${resp.status}`);
      return body;
    })
    .then(renderDirBrowser)
    .catch((err) => showDirBrowserError(err.message));
}

function showDirBrowserError(message) {
  const el = document.getElementById('dirbrowser-error');
  el.textContent = message;
  el.classList.remove('hidden');
}

function renderDirBrowser(data) {
  document.getElementById('dirbrowser-error').classList.add('hidden');
  document.getElementById('dirbrowser-path').value = data.path;

  const upBtn = document.getElementById('dirbrowser-up');
  upBtn.disabled = !data.parent;
  upBtn.onclick = data.parent ? () => loadDirBrowser(data.parent) : null;

  renderDirBrowserList(data.entries, (entry) => loadDirBrowser(entry.path));
}

function renderDirBrowserList(entries, onPick) {
  const list = document.getElementById('dirbrowser-list');
  list.innerHTML = '';
  for (const entry of entries) {
    const li = document.createElement('li');
    li.textContent = entry.name;
    li.onclick = () => onPick(entry);
    list.appendChild(li);
  }
}

// commitBrowsedPath is the one place a folder chosen through either picker
// (the native OS dialog or the in-page fallback browser) actually lands in
// a path field — shared so both flows get the same X-Plane-dir autofill.
function commitBrowsedPath(targetInputId, chosen) {
  setPathInputValue(targetInputId, chosen);
}

// tryNativeBrowse asks the backend to pop a real OS folder-picker dialog
// (see native_picker.go) — the in-page browser below only runs as a
// fallback, for a machine with none of zenity/kdialog/powershell/osascript
// available (GET /api/browse/native then answers 501).
function tryNativeBrowse(targetInputId) {
  const startPath = pathFieldValue(targetInputId).trim();
  const url = '/api/browse/native' + (startPath ? '?path=' + encodeURIComponent(startPath) : '');
  fetch(url)
    .then(async (resp) => {
      if (resp.status === 501) {
        openDirBrowser(targetInputId);
        return;
      }
      const body = await resp.json();
      if (!resp.ok) throw new Error(body.error || `HTTP ${resp.status}`);
      if (body.path) commitBrowsedPath(targetInputId, body.path);
    })
    .catch(() => openDirBrowser(targetInputId));
}

function setupDirBrowser() {
  document.querySelectorAll('.browse-btn').forEach((btn) => {
    btn.onclick = () => tryNativeBrowse(btn.dataset.target);
  });
  document.getElementById('dirbrowser-cancel').onclick = closeDirBrowser;
  document.getElementById('dirbrowser-select').onclick = () => {
    const chosen = document.getElementById('dirbrowser-path').value;
    if (dirBrowserTargetId) commitBrowsedPath(dirBrowserTargetId, chosen);
    closeDirBrowser();
  };
}

function showDetectXplaneStatus(key, params) {
  const el = document.getElementById('detect-xplane-status');
  el.textContent = t(key, params);
  el.classList.remove('hidden');
}

function setupDetectXplane() {
  const btn = document.getElementById('btn-detect-xplane');
  const xplaneInput = document.getElementById('cfg-xplane_path');


  btn.onclick = () => {
    document.getElementById('detect-xplane-status').classList.add('hidden');
    btn.disabled = true;
    fetch('/api/detect-xplane')
      .then(async (resp) => {
        const body = await resp.json();
        if (!resp.ok) throw new Error(body.error || `HTTP ${resp.status}`);
        return body.candidates || [];
      })
      .then((candidates) => {
        if (candidates.length === 0) {
          showDetectXplaneStatus('setup.detect_xplane_none');
        } else if (candidates.length === 1) {
          setPathInputValue('cfg-xplane_path', candidates[0].path);
          showDetectXplaneStatus('setup.detect_xplane_found', { path: candidates[0].path });
        } else {
          showDetectXplaneStatus('setup.detect_xplane_multiple', { n: candidates.length });
          // More than one X-Plane install found — rather than making the
          // user pick from yet another custom list widget, drop them
          // straight into the folder picker (native dialog, or the
          // fallback browser) already positioned at the first match so
          // they can confirm it or navigate to whichever one they meant.
          setPathInputValue('cfg-xplane_path', candidates[0].path);
          tryNativeBrowse('cfg-xplane_path');
        }
      })
      .catch((err) => showDetectXplaneStatus('setup.detect_xplane_error', { error: err.message }))
      .finally(() => { btn.disabled = false; });
  };
}

function setupLanguageSwitcher() {
  document.querySelectorAll('.lang-btn').forEach((btn) => {
    btn.onclick = () => setLanguage(btn.dataset.lang, () => {
      // Re-render everything built dynamically with t() — the static
      // data-i18n/data-i18n-html chrome is already handled by setLanguage
      // itself, but region rows, the maptype dropdown, and the status
      // line are all generated JS, not markup, so they need a real
      // re-render to pick up the new language.
      if (state) renderAll();
      renderMascotOutfits();
    });
  });
  applyStaticTranslations();
}

function setupThemeSwitcher() {
  document.querySelectorAll('.theme-btn').forEach((btn) => {
    btn.onclick = () => setTheme(btn.dataset.theme);
  });
  applyTheme();
}

// --- Demonstration mode --------------------------------------------------
// A purely client-side, per-viewer toggle — same category as theme/
// background/mascot (not saved config, not sent to the backend): redacts
// the OS username — not the whole value — in the 4 X-Plane/scenery/cache/
// download path fields, and out of the Log block (the backend streams raw
// log lines verbatim — internal/logging's own convention — so a real path
// like /home/<user>/... appears there unmodified). Exists so a screenshot
// or screen recording of this page doesn't leak either, without hiding
// the rest of the path (still useful context in a screenshot) and without
// ever changing what's actually configured — see setPathInputValue's doc
// comment for how the real value and the possibly-redacted display stay
// in sync.
const DEMO_MODE_STORAGE_KEY = 'ao_demo_mode';

// pathFieldIds lists every <input> whose value is a real local filesystem
// path containing the OS username — the set demonstration mode redacts.
const pathFieldIds = ['cfg-xplane_path', 'cfg-cache_dir'];

function loadStoredDemoMode() {
  try {
    return localStorage.getItem(DEMO_MODE_STORAGE_KEY) === '1';
  } catch (e) {
    return false;
  }
}

let demoMode = loadStoredDemoMode();

// detectedUsername is extracted once per renderConfig call from whichever
// configured path first matches a known home-directory pattern — Linux
// (/home/<user>/), macOS (/Users/<user>/), or Windows (\Users\<user>\).
// null if none of the 4 path fields are set yet or none match.
let detectedUsername = null;

function detectUsername(cfg) {
  const candidates = [cfg.xplane_path, cfg.cache_dir];
  const patterns = [/\/home\/([^/]+)\//, /\/Users\/([^/]+)\//, /[Uu]sers\\([^\\]+)\\/];
  for (const path of candidates) {
    if (!path) continue;
    for (const re of patterns) {
      const m = re.exec(path);
      if (m) return m[1];
    }
  }
  return null;
}

// redactUsername is applied to every Log line when demoMode is on — a plain
// substring replace (not RegExp), so an unusual username containing regex
// metacharacters can't break it or silently fail to match.
function redactUsername(line) {
  if (!demoMode || !detectedUsername) return line;
  return line.split(detectedUsername).join('****');
}

// setPathInputValue is the one place any of the 4 path <input>s ever gets
// its value set — renderConfig (fresh state from the server), the
// directory browser's "Select this folder", "Find X-Plane…", and
// autofillFromXplanePath all go through this instead of touching .value
// directly. It stashes the real value in a data attribute (the actual
// source of truth, read back by the Save button's payload regardless of
// demo mode) and sets the visible .value to either that real value or its
// redacted form, depending on the current demoMode — so toggling demo mode
// on/off at any time, even after the value has changed underneath, always
// shows the right thing without ever touching what's really configured.
// Mirrors setVal's "don't clobber an in-progress edit" guard.
function setPathInputValue(id, value) {
  const el = document.getElementById(id);
  if (document.activeElement === el) return;
  el.dataset.realValue = value;
  el.value = redactUsername(value);
}

// pathFieldValue reads the real (never redacted) value of one of the 4
// path fields — what the Save button's payload must use regardless of
// whether demo mode currently has that field showing a masked display.
function pathFieldValue(id) {
  const el = document.getElementById(id);
  return el.dataset.realValue !== undefined ? el.dataset.realValue : el.value;
}

function applyDemoMode() {
  for (const id of pathFieldIds) {
    const el = document.getElementById(id);
    el.readOnly = demoMode; // typing over a masked display would save garbage; Browse/Find X-Plane still work (they go through setPathInputValue, not keystrokes)
    setPathInputValue(id, pathFieldValue(id)); // re-derive the display (masked or real) for the current demoMode
  }
  const toggle = document.getElementById('demo-mode-toggle');
  if (toggle) toggle.checked = demoMode;
  rerenderLogsFromBuffer(); // re-run redaction (or remove it) without losing lines appended since the last full renderLogs()
}

function setDemoMode(on) {
  demoMode = !!on;
  try {
    localStorage.setItem(DEMO_MODE_STORAGE_KEY, demoMode ? '1' : '0');
  } catch (e) {
    // Non-fatal — the choice just won't survive a reload this session.
  }
  applyDemoMode();
}

function setupDemoModeToggle() {
  const toggle = document.getElementById('demo-mode-toggle');
  toggle.onchange = () => setDemoMode(toggle.checked);
  applyDemoMode();
}

// --- Settings panel -----------------------------------------------------
// A single gear icon in the header opens an overlay holding the language
// and theme switchers (moved here from the header itself) plus the
// background-image picker below. Same hidden-class overlay pattern as the
// confirm/directory-browser dialogs elsewhere on this page.

function openSettings() {
  document.getElementById('settings-overlay').classList.remove('hidden');
}

function closeSettings() {
  document.getElementById('settings-overlay').classList.add('hidden');
}

function setupSettingsPanel() {
  document.getElementById('btn-settings').onclick = openSettings;
  document.getElementById('settings-close').onclick = closeSettings;
  // Clicking the dimmed backdrop (not the panel itself) also closes it —
  // this is a low-stakes preferences panel, not a destructive confirm
  // dialog, so that extra convenience is fine here specifically.
  document.getElementById('settings-overlay').addEventListener('click', (evt) => {
    if (evt.target.id === 'settings-overlay') closeSettings();
  });
}

// --- Usage guide panel ----------------------------------------------------
// Same hidden-class overlay pattern as settings/confirm/directory-browser.
// This covers using the app once it's already installed and running —
// install/build steps live in the README instead (the guide content itself
// is English-only, deliberately not run through i18n's per-language dicts;
// t() falls back to the 'en' entry for any language missing a key, so
// leaving it only in I18N.en is enough — it just won't be translated yet).

function openUserGuide() {
  document.getElementById('user-guide-overlay').classList.remove('hidden');
}

function closeUserGuide() {
  document.getElementById('user-guide-overlay').classList.add('hidden');
}

function setupUserGuide() {
  document.getElementById('btn-user-guide').onclick = openUserGuide;
  document.getElementById('guide-close').onclick = closeUserGuide;
  document.getElementById('user-guide-overlay').addEventListener('click', (evt) => {
    if (evt.target.id === 'user-guide-overlay') closeUserGuide();
  });
}

// --- Custom background image --------------------------------------------
// Stored as a data: URL in localStorage — a per-viewer preference, not
// server state, same category as the theme/language choice. Downscaled
// through a canvas before storing so a large phone photo doesn't blow
// past typical per-origin localStorage quotas (~5-10MB).

const BG_STORAGE_KEY = 'autoortho_bg_image';
const BG_OPACITY_STORAGE_KEY = 'autoortho_bg_opacity';
const BG_MAX_DIMENSION = 1920;
const BG_DEFAULT_OPACITY_PERCENT = 3; // matches style.css's #bg-overlay-layer default

function setBackgroundImage(dataUrl) {
  const layer = document.getElementById('bg-overlay-layer');
  layer.style.backgroundImage = dataUrl ? `url("${dataUrl}")` : '';
  // The opacity slider only makes sense once there's actually an image to
  // adjust — hidden the rest of the time rather than sitting there inert.
  document.getElementById('bg-opacity-row').classList.toggle('hidden', !dataUrl);
}

function loadStoredBgOpacityPercent() {
  try {
    const stored = localStorage.getItem(BG_OPACITY_STORAGE_KEY);
    const n = stored ? parseInt(stored, 10) : NaN;
    if (!isNaN(n) && n >= 1 && n <= 5) return n;
  } catch (e) {
    // localStorage unavailable — fall through to the default.
  }
  return BG_DEFAULT_OPACITY_PERCENT;
}

function setBackgroundOpacityPercent(percent, persist) {
  const layer = document.getElementById('bg-overlay-layer');
  layer.style.opacity = String(percent / 100);
  document.getElementById('bg-opacity-slider').value = String(percent);
  document.getElementById('bg-opacity-value').textContent = `${percent}%`;
  if (persist) {
    try {
      localStorage.setItem(BG_OPACITY_STORAGE_KEY, String(percent));
    } catch (e) {
      // Non-fatal — the slider still works for this session either way.
    }
  }
}

function applyBackgroundFromStorage() {
  let dataUrl = null;
  try {
    dataUrl = localStorage.getItem(BG_STORAGE_KEY);
  } catch (e) {
    // localStorage unavailable — no persisted background, start plain.
  }
  setBackgroundImage(dataUrl);
  setBackgroundOpacityPercent(loadStoredBgOpacityPercent(), false);
}

function handleBackgroundFileChosen(file) {
  if (!file) return;
  const reader = new FileReader();
  reader.onload = () => {
    const img = new Image();
    img.onload = () => {
      let { width, height } = img;
      if (width > BG_MAX_DIMENSION || height > BG_MAX_DIMENSION) {
        const scale = BG_MAX_DIMENSION / Math.max(width, height);
        width = Math.round(width * scale);
        height = Math.round(height * scale);
      }
      const canvas = document.createElement('canvas');
      canvas.width = width;
      canvas.height = height;
      canvas.getContext('2d').drawImage(img, 0, 0, width, height);
      const dataUrl = canvas.toDataURL('image/jpeg', 0.82);
      try {
        localStorage.setItem(BG_STORAGE_KEY, dataUrl);
      } catch (e) {
        flashSaveStatus(t('settings.background_too_large'), true);
        return;
      }
      setBackgroundImage(dataUrl);
    };
    img.src = reader.result;
  };
  reader.readAsDataURL(file);
}

function removeBackgroundImage() {
  try {
    localStorage.removeItem(BG_STORAGE_KEY);
  } catch (e) {
    // Non-fatal — worst case the old image just reappears next load.
  }
  setBackgroundImage(null);
}

function setupBackgroundPicker() {
  const fileInput = document.getElementById('bg-file-input');
  document.getElementById('btn-choose-bg').onclick = () => fileInput.click();
  fileInput.onchange = () => handleBackgroundFileChosen(fileInput.files[0]);
  document.getElementById('btn-remove-bg').onclick = removeBackgroundImage;
  document.getElementById('bg-opacity-slider').oninput = (evt) => {
    setBackgroundOpacityPercent(parseInt(evt.target.value, 10), true);
  };
  applyBackgroundFromStorage();
}

// --- Desktop mascot ------------------------------------------------------
// A purely client-side, per-viewer toggle — same category as the theme and
// background-image preferences above, persisted the same way. The original
// plan was a native always-on-top desktop overlay, which runs into
// Wayland's deliberate lack of a global-cursor-position API.
// None of that applies here — this lives inside the page's own DOM, so
// "where's the cursor" is just a mousemove listener, no OS-level API needed.

// Each pupil layer is a full-canvas PNG (930x1408, see mascot/*.png) with the
// actual pupil art sitting at a fixed spot within it — these are that spot's
// center, as a fraction of the canvas, measured directly from the exported
// art (Pillow's alpha bbox) rather than guessed. Expressed as fractions (not
// pixels) so they stay correct regardless of the mascot's on-screen size.
const MASCOT_EYES = [
  { el: null, fx: 286 / 930, fy: 642 / 1408 },  // left_eye.png
  { el: null, fx: 559 / 930, fy: 606.5 / 1408 }, // right_eye.png
];
// How far a pupil may be nudged from its rest position, in canvas px, before
// it starts peeking past the body art's eye hole (a sliver of sclera shows
// past the pupil's edge). Tuned by eye against the actual exported art —
// 30-35 reads clearly as "looking that direction" in all 4 directions with
// no visible clipping; much above ~65 starts showing that sliver.
const MASCOT_PUPIL_MAX_SHIFT_CANVAS_PX = 32;
const MASCOT_CANVAS_WIDTH = 930;

// Outfits: swappable body-art layers, same canvas/eye-hole alignment as the
// default (mascot_body.png) so the sclera/pupil layers underneath still
// show through correctly regardless of which one is active — each file's
// transparent eye-hole mask was copied directly from mascot_body.png's own
// (not hand-detected per outfit), which is what actually keeps them
// pixel-aligned. Add a new {file, emoji} entry here (and the matching PNG
// in mascot/) to add another outfit later. No dedicated "fighter jet" emoji
// exists in Unicode, so these are the closest distinguishable stand-ins,
// not literal matches.
const MASCOT_OUTFITS = [
  { file: 'mascot_body.png', emoji: '🛩️', nameKey: 'mascot.outfit_jetfighter' },   // original flight suit
  { file: 'mascot_body_acrobatic.png', emoji: '✈️', nameKey: 'mascot.outfit_acrobatic' }, // acrobatic pilot
  { file: 'mascot_body_airliner.png', emoji: '🛫', nameKey: 'mascot.outfit_airliner' },  // airline captain
  { file: 'mascot_body_agricultural.png', emoji: '🌾', nameKey: 'mascot.outfit_agricultural' }, // ag/crop-duster pilot
];
const MASCOT_OUTFIT_STORAGE_KEY = 'autoortho_mascot_outfit';

function loadStoredMascotOutfit() {
  try {
    const stored = localStorage.getItem(MASCOT_OUTFIT_STORAGE_KEY);
    if (MASCOT_OUTFITS.some((o) => o.file === stored)) return stored;
  } catch (e) {
    // fall through to default
  }
  return MASCOT_OUTFITS[0].file;
}

function setMascotOutfit(file, persist) {
  document.getElementById('mascot-clickzone').src = 'mascot/' + file;
  document.getElementById('sel-mascot-outfit').value = file;
  if (persist) {
    try {
      localStorage.setItem(MASCOT_OUTFIT_STORAGE_KEY, file);
    } catch (e) {
      // Non-fatal — the outfit still applies for this session either way.
    }
  }
}

// renderMascotOutfits (re)builds the outfit <select>'s options with
// translated names — pulled out of setupMascot so a language switch can
// re-run it too (setupMascot itself only ever runs once, at startup).
function renderMascotOutfits() {
  const outfitSel = document.getElementById('sel-mascot-outfit');
  const current = outfitSel.value;
  outfitSel.innerHTML = '';
  for (const o of MASCOT_OUTFITS) {
    const opt = document.createElement('option');
    opt.value = o.file;
    opt.textContent = `${o.emoji} ${t(o.nameKey)}`;
    outfitSel.appendChild(opt);
  }
  if (current) outfitSel.value = current;
}

function setupMascot() {
  const mascot = document.getElementById('mascot');
  MASCOT_EYES[0].el = document.getElementById('mascot-pupil-left');
  MASCOT_EYES[1].el = document.getElementById('mascot-pupil-right');

  let lastX = window.innerWidth / 2;
  let lastY = window.innerHeight / 2;
  let rafPending = false;

  function applyPointer(x, y) {
    const rect = mascot.getBoundingClientRect();
    const maxShift = MASCOT_PUPIL_MAX_SHIFT_CANVAS_PX * (rect.width / MASCOT_CANVAS_WIDTH);
    for (const eye of MASCOT_EYES) {
      const cx = rect.left + eye.fx * rect.width;
      const cy = rect.top + eye.fy * rect.height;
      const dx = x - cx;
      const dy = y - cy;
      const dist = Math.hypot(dx, dy) || 1;
      const scale = Math.min(dist, maxShift) / dist;
      eye.el.style.transform = `translate(${dx * scale}px, ${dy * scale}px)`;
    }
  }

  window.addEventListener('mousemove', (evt) => {
    lastX = evt.clientX;
    lastY = evt.clientY;
    if (rafPending) return;
    rafPending = true;
    requestAnimationFrame(() => {
      rafPending = false;
      applyPointer(lastX, lastY);
    });
  });

  renderMascotOutfits();
  const outfitSel = document.getElementById('sel-mascot-outfit');
  outfitSel.onchange = () => setMascotOutfit(outfitSel.value, true);

  setupMascotSpeech();
  setMascotOutfit(loadStoredMascotOutfit(), false);
}

// --- Mascot speech bubble -------------------------------------------------
// Placeholder lines — English only for now, swap/extend freely; nothing
// else in the code assumes this exact list.
const MASCOT_PHRASES = [
  "Wheels up in 3... 2... 1!",
  "Scenery's looking crisp today.",
  "Clear skies ahead, captain.",
  "Don't mind me, just watching the radar.",
  "Beep boop. Still just a mascot.",
  "Cache looking nice and full!",
  "Is it just me, or is this horizon gorgeous today?",
  "Click me again, I dare you.",
  "Systems nominal. Vibes immaculate.",
  "I've got my eyes on you.",
  "Who's flying this thing, anyway?",
  "Just doing a little patrol of your screen.",
  "Tip: You can change the app background image in the settings menu",
  "I believe in you. You can accomplish anything you want in this life.",
  "I love when people comment 'FAA' on airplane videos that are not even in the USA, so quirky",
  "MIGgers rise up!",
  "Houston, we have a very good day.",
  "10/10, would fly again.",
  "Stealth is overrated",
  "Fun fact: F-35 is opensource",
  "Do you know what is the hardest question in programming?",
  "Helis are hard to fly",
  // Real setup/behavior tips, learned the hard way from actual flights.
  // Keep these accurate if the defaults they cite change.
  "Tip: the map shows what X-Plane has loaded (blue box) and what I'm building around it. Green squares are ready.",
  "Tip: squares fill up green from the bottom as their photo textures arrive. Until then X-Plane shows them grey.",
  "Tip: zoom 16 is about 2.4 m per pixel. Zoom 17 looks sharper but downloads four times as much.",
  "Tip: the first time the live packs are created, restart X-Plane once so it lists them.",
  "Tip: the memory watchdog steps in at 50% RAM used, warns loudly at 70%, and shuts down safely at 85%,before the OS ever has to kill me :(",
  "Tip: give it a minute over a new dense area before judging sharpness, cold tiles take longer to build than ones you've already flown over.",
  "It's never too late to get your PPL. You only get one life, go fly it.",
  "Short on cash for rudder pedals? A /diy/ pedals build is a great weekend project.",
  "I miss lighting up in the cockpit.",
  "The 'Black Box' is actually bright orange.",
  "Prior to 1926, a person could fly passengers or goods without obtaining a pilot's license.",
  "Give gliding a try, it's a lot of fun.",
  "WE GAAN!",
  "Everything I want to do is illegal!",
  "I'm 500 miles from my car rn.",
  "Krenemo kasnije, stignemo ranije.",
  "Don't succumb to hypoxia even if it feels good.",
  "Feeling a little sad? The FAA asks that you report it immediately, if that applies to you.",
  "Want to practice proper ATC communications? Give VATSIM or IVAO a try.",
  "When meeting your FBO: 'I need to request a service, please.'",
  "When meeting your FBO: open your jacket slightly to show her your pilot's gun.",
  "When meeting your FBO: 'They're my passengers, not yours.'",
  "I paid about $100K USD for my CPL and you tell me I can't have a single beer?",
  "I love motorcycles too.",
  "Маневрируй, маневрируй, давай!",
  "God bless you! and have a safe flight!"
];

const MASCOT_BUBBLE_DURATION_MS = 7000;
let mascotBubbleTimer = null;

function showMascotBubble() {
  const bubble = document.getElementById('mascot-bubble');
  const text = document.getElementById('mascot-bubble-text');
  text.textContent = MASCOT_PHRASES[Math.floor(Math.random() * MASCOT_PHRASES.length)];
  bubble.classList.remove('hidden');
  if (mascotBubbleTimer) clearTimeout(mascotBubbleTimer);
  mascotBubbleTimer = setTimeout(hideMascotBubble, MASCOT_BUBBLE_DURATION_MS);
}

function hideMascotBubble() {
  document.getElementById('mascot-bubble').classList.add('hidden');
  if (mascotBubbleTimer) {
    clearTimeout(mascotBubbleTimer);
    mascotBubbleTimer = null;
  }
}

function setupMascotSpeech() {
  document.getElementById('mascot-clickzone').onclick = showMascotBubble;
  document.getElementById('mascot-bubble').onclick = hideMascotBubble;
}

document.addEventListener('DOMContentLoaded', () => {
  setupDirBrowser();
  setupDetectXplane();
  setupLanguageSwitcher();
  setupThemeSwitcher();
  setupDemoModeToggle();
  setupSettingsPanel();
  setupUserGuide();
  setupBackgroundPicker();
  setupMascot();
  setupSaveDirtyTracking();

  setupMap();
  setupRoute();
  setupReload();
  setupPlugin();

  document.getElementById('cfg-auto_detail').addEventListener('change', syncTownZoom);
  document.getElementById('btn-run').onclick = () => send('start');
  document.getElementById('btn-stop').onclick = () =>
    confirmAction(t('confirm.stop_text'), () => send('stop'));
  document.getElementById('btn-restart').onclick = () =>
    confirmAction(t('confirm.restart_text'), () => send('restart'));
  document.getElementById('btn-shutdown').onclick = () =>
    confirmAction(t('confirm.shutdown_text'), () => send('shutdown'));
  setupColorPreview();
  document.getElementById('btn-trim').onclick = () => send('trim');

  document.getElementById('btn-save').onclick = () => {
    const num = (id) => parseInt(document.getElementById(id).value, 10);
    send('save_config', {
      xplane_path: pathFieldValue('cfg-xplane_path'),
      cache_dir: pathFieldValue('cfg-cache_dir'),
      maptype_override: document.getElementById('cfg-maptype_override').value,
      fetch_threads: num('cfg-fetch_threads'),
      texture_zoom: num('cfg-texture_zoom'),
      airport_zoom: num('cfg-airport_zoom'),
      auto_detail: document.getElementById('cfg-auto_detail').checked,
      town_zoom: num('cfg-town_zoom'),
      textures: document.getElementById('cfg-textures').value,
      square_workers: num('cfg-square_workers'),
      texture_workers: num('cfg-texture_workers'),
      ring: num('cfg-ring'),
      auto_start: document.getElementById('cfg-auto_start').checked,
      auto_reload: document.getElementById('cfg-auto_reload').checked,
      disk_limit_gb: num('cfg-disk_limit_gb'),
      min_free_gb: num('cfg-min_free_gb'),
      ...Object.fromEntries(PHOTO_COLOURS.map((k) => [`photo_${k}`, num(`cfg-photo_${k}`)])),
      auto_open_ui: document.getElementById('cfg-auto_open_ui').checked,
    });
  };

  connect();
});
