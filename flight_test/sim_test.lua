-- Flies autoor_pilot.lua against a rough model of a 20-tonne jet, so its
-- logic and stability can be checked without X-Plane.
--   FLIGHT=2 luajit sim_test.lua   all cases on flight 2
-- Not a model of the real Legacy: the cases vary weight, control power,
-- damping, wind and frame rate to show the pilot does not depend on them.
local dir = arg[1] or "/tmp/"
local FLIGHT = tonumber(os.getenv("FLIGHT") or 2) -- number in FLIGHTS
local function run(c)
  local D = {}
  local function g(k, v) D[k] = v end
  local pre = "sim/flightmodel/position/"
  local mass, S, rho0, grav = c.mass or 19500, 51.2, 1.225, 9.81
  local lat, lon, h, GROUND1, GROUND2, psi, midlon -- set once the flight is known
  local th, phi, p, q, r = 0, 0, 0, 0, 0
  local n1, flap, gearpos, el, ail = 25, 0, 1, 0, 0
  local t, crashed, stats = 0, 0, { maxbank = 0, minagl = 1e9, maxias = 0, minias = 999, maxxtk = 0, maxsink = 0 }
  local frame
  local env = setmetatable({}, { __index = _G })
  env.SYSTEM_DIRECTORY = c.dir
  env.XPLMFindDataRef = function(n) return n end
  local function get(n) return D[n] or 0 end
  env.XPLMGetDatad, env.XPLMGetDataf = get, get
  env.XPLMGetDatai = function(n) return math.floor(D[n] or 0) end
  env.XPLMGetDatavf = function(n) return { [0] = n1 } end
  env.XPLMSetDataf, env.XPLMSetDatai = g, g
  local log = {}
  env.logMsg = function(m) log[#log + 1] = string.format("%6.0f %s", t, m) end
  env.command_once = function(n)
    if n:find("gear_up") then D.gear = 0 elseif n:find("gear_down") then D.gear = 1 end
  end
  env.draw_string = function() end
  local macro
  env.add_macro = function(_, a) macro = a end
  env.do_every_frame = function(f) frame = f end
  env.do_every_draw, env.do_on_exit = function() end, function() end
  D.gear = 1
  D["sim/aircraft/controls/acf_flap_detents"] = 3
  D["sim/cockpit2/controls/elevator_trim"] = c.trim or 0
  D["XCrafts/ERJ/parking_brake_ratio"] = c.park and 1 or 0
  D["sim/flightmodel/weight/m_total"] = mass
  local f = assert(loadfile("autoor_pilot.lua")); setfenv(f, env); f()
  do -- 100 m down the takeoff runway
    local F = env.AOP_FLIGHTS[FLIGHT]
    local a, b = F.dep, F.dep_end
    local y, x = b.lat - a.lat, (b.lon - a.lon) * math.cos(math.rad(a.lat))
    local k = 100 / (math.sqrt(x * x + y * y) * 111195)
    lat, lon, psi = a.lat + (b.lat - a.lat) * k, a.lon + (b.lon - a.lon) * k, math.deg(math.atan2(x, y)) % 360
    GROUND1, GROUND2 = FLIGHT == 1 and 230 or 4, F.thr_elev * 0.3048
    midlon, h = (a.lon + F.thr.lon) / 2, GROUND1 + 2.0
  end
  local rng = 12345
  local function rnd() rng = (rng * 1103515245 + 12345) % 2147483648 return rng / 2147483648 - 0.5 end
  local gustu, gustw, gustv = 0, 0, 0
  local wx, wy = 0, 0 -- wind towards east / north, m/s
  local ws, wd = (c.wind or 0) * 0.5144, math.rad((c.wdir or 0) + 180)
  local dtb = 1 / (c.fps or 40)
  local vy, vh, vx = 0, 0, 0 -- east, north
  local ground = true
  local vz, tas = 0, 0.1
  local started
  while t < 4200 do
    local dt = dtb * (1 + 0.5 * rnd())
    if c.stutter and rnd() > 0.4985 then dt = 0.35 end
    t = t + dt
    local sub = math.max(1, math.ceil(dt / 0.02))
    local d1 = dt / sub
    local gl = lon < midlon and GROUND1 or GROUND2
    for _ = 1, sub do
      local rho = rho0 * math.exp(-h / 9300)
      local windf = ground and 0.6 or math.min(2.0, 0.8 + (h - gl) / 4000)
      wx, wy = ws * windf * math.sin(wd), ws * windf * math.cos(wd)
      local gk = (c.gust or 0) * math.min(1, math.max(0.2, (h - gl) / 100))
      gustu = gustu - gustu * d1 / 3 + gk * rnd() * math.sqrt(d1) * 2
      gustw = gustw - gustw * d1 / 1.5 + gk * rnd() * math.sqrt(d1) * 1.2
      local thr = D["sim/cockpit2/engine/actuators/throttle_ratio_all"] or 0
      n1 = n1 + math.max(-12, math.min(12, 25 + 70 * thr - n1)) * d1 * 0.8
      local fr = D["sim/cockpit2/controls/flap_handle_request_ratio"] or 0
      flap = flap + math.max(-d1 / 20, math.min(d1 / 20, fr - flap))
      gearpos = gearpos + math.max(-d1 / 8, math.min(d1 / 8, D.gear - gearpos))
      local va = tas + gustu
      local qb = 0.5 * rho * va * va
      local gamma_air = math.deg(math.asin(math.max(-0.5, math.min(0.5, (vz - gustw) / math.max(5, va)))))
      local alpha = th - gamma_air
      if tas < 20 then alpha = th end
      local cl = 0.25 + 0.092 * alpha + 0.95 * flap
      local clmax = 1.45 + 0.75 * flap
      if cl > clmax then cl = clmax - 0.3 end
      local sb = math.max(0, D["sim/cockpit2/controls/speedbrake_ratio"] or 0)
      if ground and sb > 0.5 then cl = 0.1 end
      local cd = 0.021 + 0.048 * cl * cl + 0.075 * flap ^ 1.3 + 0.018 * gearpos + 0.035 * sb
      local L, Dr = qb * S * cl, qb * S * cd
      local T = 76000 * (c.thrust or 1) * math.max(0.02, ((n1 - 25) / 70)) ^ 1.4 * (rho / rho0) ^ 0.8 * (1 - 0.35 * va / 250)
      local mu = 0.02
      if ground then mu = mu + 0.35 * (D["sim/cockpit2/controls/left_brake_ratio"] or 0) + 0.3 * (D["sim/flightmodel/controls/parkbrake"] or 0) end
      local N = ground and math.max(0, mass * grav - L) or 0
      local fx = T * math.cos(math.rad(alpha)) - Dr - mass * grav * vz / math.max(tas, 20) - mu * N * (tas > 0.05 and 1 or 0)
      if ground and tas < 0.1 and T < mu * N then fx = 0 end
      tas = math.max(0.05, tas + fx / mass * d1)
      local cp = math.cos(math.rad(phi))
      local az = (L * cp * math.cos(math.rad(gamma_air)) + T * math.sin(math.rad(math.max(0, th)))) / mass - grav
      if ground and az < 0 then az = 0; vz = 0 end
      vz = vz + az * d1
      -- rotation
      local qn = qb / 4150 -- 1 at 160 kt sea level
      local yp = math.max(-1, math.min(1, (D["sim/joystick/yoke_pitch_ratio"] or 0) + (D["sim/cockpit2/controls/elevator_trim"] or 0)))
      el = el + (yp - el) * math.min(1, d1 / 0.12)
      local yr = D["sim/joystick/yoke_roll_ratio"] or 0
      ail = ail + (yr - ail) * math.min(1, d1 / 0.12)
      local qdot = (c.elev or 1) * 24 * el * qn - 1.1 * (alpha - 3 - (c.cg or 0)) * qn - (c.damp or 1) * 1.5 * q * math.sqrt(qn * rho / rho0)
      q = q + qdot * d1
      local pdot = (c.ail or 1) * 70 * ail * qn - (c.damp or 1) * 1.9 * p * math.sqrt(qn) * math.sqrt(rho / rho0) + (c.gust or 0) * rnd() * 10
      p = p + pdot * d1
      if ground then p = 0; phi = 0
        if th <= 0 and q < 0 then q = 0 th = 0 end
        if th < 0 then th = 0 end
      end
      th = th + q * d1; phi = phi + p * d1
      local yy = D["sim/joystick/yoke_heading_ratio"] or 0
      local hx, hy
      if ground then
        r = r + (yy * 25 * math.min(1, tas / 8) - r) * math.min(1, d1 / 0.3) + (c.wind or 0) * 0.004 * rnd()
        psi = psi + r * d1
        vx, vh = tas * math.sin(math.rad(psi)), tas * math.cos(math.rad(psi))
      else
        r = math.deg(grav * math.tan(math.rad(phi)) / math.max(40, tas)) + yy * 6
        psi = psi + r * d1
        vx = tas * math.sin(math.rad(psi)) + wx
        vh = tas * math.cos(math.rad(psi)) + wy
      end
      lon = lon + math.deg(vx * d1 / (6371000 * math.cos(math.rad(lat))))
      lat = lat + math.deg(vh * d1 / 6371000)
      h = h + vz * d1
      if h - 2.0 <= gl then
        if not ground then
          stats.td = -vz / 0.3048 * 60
          if vz < -4 or math.abs(phi) > 8 or th < -2 then crashed = 1 end
        end
        h = gl + 2.0; ground = true; if vz < 0 then vz = 0 end
      elseif h - 2.0 > gl + 0.15 then ground = false end
    end
    psi = psi % 360
    local gs = math.sqrt(vx * vx + vh * vh)
    local rho = rho0 * math.exp(-h / 9300)
    local ias = (tas + gustu) * math.sqrt(rho / rho0) / 0.5144
    g(pre .. "latitude", lat) g(pre .. "longitude", lon) g(pre .. "elevation", h) g(pre .. "y_agl", h - gl)
    g(pre .. "true_theta", th) g(pre .. "true_phi", phi) g(pre .. "true_psi", psi)
    g(pre .. "hpath", math.deg(math.atan2(vx, vh)) % 360)
    g(pre .. "P", p) g(pre .. "Q", q) g(pre .. "R", r) g(pre .. "groundspeed", tas < 0.1 and 0 or gs)
    g(pre .. "indicated_airspeed", ias) g(pre .. "vh_ind", vz)
    g("sim/flightmodel/misc/machno", tas / math.sqrt(1.4 * 287 * math.max(216, 288 - 0.0065 * h)))
    g("sim/flightmodel/failures/onground_any", ground and 1 or 0)
    g("sim/flightmodel2/misc/has_crashed", crashed)
    g("sim/operation/misc/frame_rate_period", dt) g("sim/time/total_running_time_sec", t)
    g("sim/cockpit2/controls/flap_system_deploy_ratio", flap)
    if c.park then g("sim/flightmodel/controls/parkbrake", D["XCrafts/ERJ/parking_brake_ratio"]) end
    if t > 3 and not started then started = true; env.aop_start(FLIGHT) end
    if c.flapkey and t > c.flapkey and not stats.knocked then
      stats.knocked = true
      g("sim/cockpit2/controls/flap_handle_request_ratio", 2 / 3)
    end
    if c.flapkey and t > c.flapkey + 10 and t < c.flapkey + 60 and flap > 0.05 then stats.flapsleft = true end
    env.aop_frame()
    if not ground then
      stats.maxbank = math.max(stats.maxbank, math.abs(phi))
      stats.maxias = math.max(stats.maxias, ias)
      if h - gl > 150 then stats.minias = math.min(stats.minias, ias) end
      stats.maxsink = math.max(stats.maxsink, -vz / 0.3048 * 60)
    end
    if started and not env.AOP.on then break end
  end
  return log, stats, t, env.AOP
end

if arg[2] then io.stdout:setvbuf("line") end
os.execute("mkdir -p '" .. dir .. "/Output'")
dir = dir .. "/"
local cases = {
  { name = "calm, normal weight" },
  { name = "light", mass = 16500 }, { name = "heavy", mass = 23500 },
  { name = "weak elevator", elev = 0.45 }, { name = "strong elevator", elev = 2.2 },
  { name = "little damping", damp = 0.5 }, { name = "weak ailerons", ail = 0.4 }, { name = "strong ailerons", ail = 2.2 },
  { name = "nose heavy", cg = -3 }, { name = "tail heavy", cg = 4 },
  { name = "less thrust", thrust = 0.75 }, { name = "more thrust", thrust = 1.3 },
  { name = "15 kt crosswind left", wind = 15, wdir = 8 }, { name = "15 kt crosswind right", wind = 15, wdir = 188 },
  { name = "20 kt tailwind aloft", wind = 10, wdir = 275 }, { name = "20 kt headwind", wind = 20, wdir = 95 },
  { name = "gusts", wind = 12, wdir = 60, gust = 2 },
  { name = "nose-up takeoff trim", trim = 0.35 }, { name = "strong takeoff trim", trim = 0.6 },
  { name = "own parking brake", park = true },
  { name = "15 frames a second", fps = 15 }, { name = "stutters", stutter = true },
  { name = "flaps knocked in cruise", flapkey = 1000 },
}
local bad = 0
for i, c in ipairs(cases) do
  if not arg[2] or tonumber(arg[2]) == i then
  c.dir = dir
  local log, st, t, A = run(c)
  local ok = A.msg:find("FINISHED") and A.touch and A.touch.fpm > -600 and math.abs(A.touch.xtk) < 12 and A.touch.past < 1100
    and not st.flapsleft and (not c.flapkey or st.knocked)
  if not ok then bad = bad + 1 end
  print(string.format("%-24s %s %5.1f min  touchdown %5.0f fpm, %5.1f m off centre, %4.0f m in, %3.0f kt | bank %2.0f, IAS %3.0f-%3.0f, sink %4.0f  %s",
    c.name, ok and "ok  " or "FAIL", t / 60, A.touch and A.touch.fpm or 0, A.touch and A.touch.xtk or 0, A.touch and A.touch.past or 0, A.touch and A.touch.kt or 0,
    st.maxbank, st.minias, st.maxias, st.maxsink, ok and "" or A.msg))
  if arg[2] then print(table.concat(log, "\n")) end
  end
end
os.exit(bad == 0 and 0 or 1)
