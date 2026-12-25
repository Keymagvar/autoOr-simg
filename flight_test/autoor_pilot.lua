-- autoOr-simg test pilot: flies the X-Crafts Legacy 650 from takeoff to
-- full stop, on one of the flights in FLIGHTS below.
-- It does nothing until a flight is switched on under
--   Plugins > FlyWithLua > FlyWithLua Macros
-- and hands the controls back when switched off, on landing, or on error.
-- One line a second goes to Output/autoOr-simg-flight.csv.

AOP = AOP or {}
local P = AOP

local rad, deg, floor = math.rad, math.deg, math.floor
local sin, cos, sqrt, abs = math.sin, math.cos, math.sqrt, math.abs
local max, min = math.max, math.min
local function clamp(v, lo, hi) return max(lo, min(hi, v)) end
local function wrap(a) return (a + 180) % 360 - 180 end

local NM = 1852
local FT = 0.3048

-- Flat coordinates (metres) around a point; fine over one leg.
local function xy(o, p)
  return rad(p.lon - o.lon) * 6371000 * cos(rad((o.lat + p.lat) / 2)), rad(p.lat - o.lat) * 6371000
end
local function dist(a, b) local x, y = xy(a, b) return sqrt(x * x + y * y) end
local function course(a, b) local x, y = xy(a, b) return deg(math.atan2(x, y)) % 360 end
local function beyond(a, b, nm) -- the point nm past b on the line a-b
  local d = dist(a, b)
  local f = 1 + nm * NM / d
  return { lat = a.lat + (b.lat - a.lat) * f, lon = a.lon + (b.lon - a.lon) * f }
end

-- dep, dep_end: the takeoff runway; thr, thr_end: the landing one, from its
-- landing threshold. The route is via, then a 16 nm straight final.
local FLIGHTS = {
  { title = "Dresden-Brno", id = "EDDC-LKTB", from = "runway 22 at EDDC", to = "Brno",
    dep = { lat = 51.1440445, lon = 13.7813218 }, dep_end = { lat = 51.1246767, lon = 13.7546615 },
    thr = { lat = 49.152872, lon = 16.675870 }, thr_end = { lat = 49.149756, lon = 16.711898 },
    thr_elev = 778, cruise = 25000,
    via = {
      { name = "OMELO", lat = 50.837913889, lon = 14.000758333 },
      { name = "EVIKU", lat = 50.460833333, lon = 14.541388889 },
      { name = "NIMUL", lat = 50.193913889, lon = 14.975 },
      { name = "SUKAV", lat = 49.679286111, lon = 15.569580556 },
      { name = "TUMKA", lat = 49.407894444, lon = 15.947266667 },
    } },
  -- Over Nagoya and past Mount Fuji, then down across the middle of Tokyo.
  -- 16R's threshold is 480 m in from the end of the pavement.
  { title = "Nagoya-Tokyo", id = "RJGG-RJTT", from = "runway 36 at RJGG", to = "Tokyo",
    dep = { lat = 34.8429420, lon = 136.8091139 }, dep_end = { lat = 34.8738918, lon = 136.8016750 },
    thr = { lat = 35.5562460, lon = 139.7717100 }, thr_end = { lat = 35.5366001, lon = 139.7856566 },
    thr_elev = 20, cruise = 21000,
    via = {
      { name = "NAGOYA", lat = 35.10, lon = 136.93 },
      { name = "FUJI", lat = 35.28, lon = 138.73 },
      { name = "KAWAGOE", lat = 35.93, lon = 139.36 },
    } },
}

local F, DEP, DEP_END, THR, THR_END, THR_ELEV_FT, CRUISE_FT, WPT
local function choose(i)
  F = FLIGHTS[i]
  DEP, DEP_END, THR, THR_END, THR_ELEV_FT, CRUISE_FT = F.dep, F.dep_end, F.thr, F.thr_end, F.thr_elev, F.cruise
  WPT = { { name = "DEP", lat = DEP.lat, lon = DEP.lon }, beyond(DEP, DEP_END, 3) }
  WPT[2].name = "DEP3"
  for _, w in ipairs(F.via) do WPT[#WPT + 1] = w end
  WPT[#WPT + 1] = beyond(THR_END, THR, 16)
  WPT[#WPT].name = "FINAL16"
  WPT[#WPT + 1] = { name = "THR", lat = THR.lat, lon = THR.lon }
  WPT[#WPT + 1] = { name = "END", lat = THR_END.lat, lon = THR_END.lon }
end
AOP_FLIGHTS = FLIGHTS

local NAMES = {
  lat = { "sim/flightmodel/position/latitude", "d" },
  lon = { "sim/flightmodel/position/longitude", "d" },
  elev = { "sim/flightmodel/position/elevation", "d" },
  agl = { "sim/flightmodel/position/y_agl", "f" },
  theta = { "sim/flightmodel/position/true_theta", "f" },
  phi = { "sim/flightmodel/position/true_phi", "f" },
  psi = { "sim/flightmodel/position/true_psi", "f" },
  track = { "sim/flightmodel/position/hpath", "f" },
  p = { "sim/flightmodel/position/P", "f" },
  q = { "sim/flightmodel/position/Q", "f" },
  r = { "sim/flightmodel/position/R", "f" },
  beta = { "sim/flightmodel/position/beta", "f" },
  gs = { "sim/flightmodel/position/groundspeed", "f" },
  ias = { "sim/flightmodel/position/indicated_airspeed", "f" },
  mach = { "sim/flightmodel/misc/machno", "f" },
  vs = { "sim/flightmodel/position/vh_ind", "f" },
  mass = { "sim/flightmodel/weight/m_total", "f" },
  onground = { "sim/flightmodel/failures/onground_any", "i" },
  crashed = { "sim/flightmodel2/misc/has_crashed", "i" },
  paused = { "sim/time/paused", "i" },
  replay = { "sim/time/is_in_replay", "i" },
  dt = { "sim/operation/misc/frame_rate_period", "f" },
  now = { "sim/time/total_running_time_sec", "f" },
  n1 = { "sim/flightmodel/engine/ENGN_N1_", "vf" },
  flap = { "sim/cockpit2/controls/flap_system_deploy_ratio", "f" },
  detents = { "sim/aircraft/controls/acf_flap_detents", "i" },
  ovr_stick = { "sim/operation/override/override_joystick", "i" },
  ovr_toe = { "sim/operation/override/override_toe_brakes", "i" },
  yoke_p = { "sim/joystick/yoke_pitch_ratio", "f" },
  yoke_r = { "sim/joystick/yoke_roll_ratio", "f" },
  yoke_y = { "sim/joystick/yoke_heading_ratio", "f" },
  thr = { "sim/cockpit2/engine/actuators/throttle_ratio_all", "f" },
  flap_req = { "sim/cockpit2/controls/flap_handle_request_ratio", "f" },
  gear = { "sim/cockpit2/controls/gear_handle_down", "i" },
  spd_brk = { "sim/cockpit2/controls/speedbrake_ratio", "f" },
  park = { "sim/flightmodel/controls/parkbrake", "f" },
  -- the Legacy's own lever; it sets X-Plane's parking brake every frame
  park_erj = { "XCrafts/ERJ/parking_brake_ratio", "f" },
  brk_l = { "sim/cockpit2/controls/left_brake_ratio", "f" },
  brk_r = { "sim/cockpit2/controls/right_brake_ratio", "f" },
  trim = { "sim/cockpit2/controls/elevator_trim", "f" },
}
P.ref = P.ref or {}
local function ref(k)
  local r = P.ref[k]
  if r == nil then r = XPLMFindDataRef(NAMES[k][1]) or false; P.ref[k] = r end
  return r
end
local function rd(k)
  local r = ref(k)
  if not r then return 0 end
  local t = NAMES[k][2]
  if t == "d" then return XPLMGetDatad(r) end
  if t == "i" then return XPLMGetDatai(r) end
  if t == "vf" then return XPLMGetDatavf(r, 0, 1)[0] or 0 end
  return XPLMGetDataf(r)
end
local function wr(k, v)
  local r = ref(k)
  if not r then return end
  if NAMES[k][2] == "i" then XPLMSetDatai(r, v) else XPLMSetDataf(r, v) end
end

local function parking(v) wr("park_erj", v) wr("park", v) end

local CSV = (SYSTEM_DIRECTORY or "") .. "Output/autoOr-simg-flight.csv"
local function csv(line, mode)
  local f = io.open(CSV, mode or "a")
  if f then f:write(line, "\n") f:close() end
end
local function say(s)
  P.msg = s
  logMsg("autoOr-simg pilot: " .. s)
  csv(string.format("# %.1f %s", rd("now"), s))
end
P.msg = P.msg or ""

local function release()
  wr("yoke_p", 0) wr("yoke_r", 0) wr("yoke_y", 0)
  wr("ovr_stick", 0) wr("ovr_toe", 0)
  P.on = false
end

local function setPhase(n)
  P.phase, P.tPhase = n, 0
  say("phase " .. n)
end

-- Flap lever: notch 1 = 9 deg, 2 = 22 deg, 3 = 45 deg.
local function flaps(n)
  if P.flapN == n then return end
  P.flapN = n
  wr("flap_req", n / max(1, rd("detents")))
  say("flaps " .. n)
end

-- Puts the lever back when something else moves it in the air (a key, a
-- joystick button). Gives up after 10 times: an axis would always win.
local function holdFlaps(dt)
  local want, tries = P.flapN / max(1, rd("detents")), P.flapFix or 0
  local lever = abs(rd("flap_req") - want) > 0.1
  -- the flaps themselves take up to 20 s from end to end
  P.flapOff = (lever or abs(rd("flap") - want) > 0.1) and (P.flapOff or 0) + dt or 0
  if tries >= 10 or P.flapOff < (lever and 1 or 25) then return end
  P.flapOff, P.flapFix = 0, tries + 1
  wr("flap_req", want)
  say(tries == 9 and "the flaps keep moving: is a joystick axis set to flaps? Leaving them alone"
    or "flaps moved by something else; back to " .. P.flapN)
end
local function gear(down)
  if P.gearDown == down then return end
  P.gearDown = down
  command_once(down and "sim/flight_controls/landing_gear_down" or "sim/flight_controls/landing_gear_up")
  say(down and "gear down" or "gear up")
end

function aop_start(i)
  if P.on then return end
  choose(i)
  csv("# autoOr-simg test flight " .. F.id .. ", started " .. os.date("%Y-%m-%d %H:%M:%S"), "w")
  csv("clock,sim_s,phase,lat,lon,alt_ft,agl_ft,ias_kt,mach,gs_kt,vs_fpm,theta,phi,track,xtk_m,togo_nm,throttle,n1,flaps,frame_avg_ms,frame_max_ms")
  local here = { lat = rd("lat"), lon = rd("lon") }
  local problem
  if rd("onground") == 0 or rd("gs") > 2 then
    problem = "start it while standing on the runway"
  elseif dist(here, DEP) > 1200 or abs(wrap(rd("psi") - course(DEP, DEP_END))) > 15 then
    problem = "start it on " .. F.from
  elseif rd("n1") < 15 then
    problem = "the engines are not running"
  end
  if problem then say("NOT STARTED: " .. problem) return end
  P.leg, P.i_theta, P.i_el, P.i_thr, P.i_yaw = 1, 0, 0, 0, 0
  P.th_cmd, P.vs_cl, P.flapN, P.gearDown = 0, 9, -1, true
  P.flapOff, P.flapFix = 0, 0
  P.agl0, P.elev0 = rd("agl"), rd("elev")
  P.stick0, P.lastLog, P.fsum, P.fn, P.fmax = nil, -1, 0, 0, 0
  P.iasF, P.accel, P.thrF, P.phase, P.el = rd("ias"), 0, 0, nil, 0
  P.touch, P.vs_s, P.held, P.bank, P.sb, P.i_x, P.hud, P.on = nil, nil, false, 0, 0, 0, nil, true
  P.vr = 136 * sqrt(rd("mass") * 2.20462 / 53572)
  P.vref = 144 * sqrt(rd("mass") * 2.20462 / 50000)
  wr("ovr_stick", 1) wr("ovr_toe", 1)
  wr("brk_l", 1) wr("brk_r", 1) parking(0) wr("thr", 0) wr("spd_brk", 0)
  command_once("sim/autopilot/servos_off_any")
  flaps(1)
  setPhase("setup")
  say(string.format("mass %.0f kg, VR %.0f kt", rd("mass"), P.vr))
end

function aop_stop(i) -- without i: whichever is flying
  if P.on and (not i or F == FLIGHTS[i]) then say("switched off by hand; you have the controls") release() end
end

-- Pitch: hold an attitude. Gains fall with dynamic pressure.
local function elevator(s, dt)
  local k = clamp((160 / max(80, s.ias)) ^ 2, 0.12, 1.6)
  local e = clamp(P.th_cmd - s.theta, -8, 8)
  P.i_el = clamp(P.i_el + 0.022 * e * k * dt, -0.7, 0.7)
  local u = k * (0.050 * e - 0.045 * s.q) + P.i_el
  -- hand steady stick over to the trim wheel
  if s.agl > 15 and P.phase ~= "flare" then
    local d = clamp(P.i_el * 0.25, -0.03, 0.03) * dt
    local t = clamp(rd("trim") + d, -0.9, 0.9)
    wr("trim", t)
    P.i_el = P.i_el - d
  end
  P.el = clamp(u, -1, 1)
  wr("yoke_p", P.el)
end

-- Fly a vertical speed (m/s) through the flight path angle.
local function flyVS(s, vs, dt)
  P.vs_s = P.vs_s or s.vs -- no sudden changes: 0.08 g
  P.vs_s = P.vs_s + clamp(vs - P.vs_s, -0.8 * dt, 0.8 * dt)
  vs = P.vs_s
  local v = max(50, s.gs)
  local e = clamp(deg(math.atan2(vs, v)) - deg(math.atan2(s.vs, v)), -4, 4)
  P.i_theta = clamp(P.i_theta + 0.22 * e * dt, -6, 13)
  local want = clamp(P.i_theta + 0.75 * e, -7, 15)
  P.th_cmd = P.th_cmd + clamp(want - P.th_cmd, -2.5 * dt, 2.5 * dt)
end

local function ailerons(s, bank)
  local k = clamp((160 / max(80, s.ias)) ^ 2, 0.12, 1.4)
  P.bank = (P.bank or 0) + clamp(bank - (P.bank or 0), -5 * s.dt, 5 * s.dt)
  wr("yoke_r", clamp(k * (0.030 * (P.bank - s.phi) - 0.022 * s.p), -0.8, 0.8))
end

local function speed(s, kt, dt, lo, hi)
  local e = kt - P.iasF
  local u = P.i_thr + 0.035 * e - 0.10 * P.accel
  if (u < hi or e < 0) and (u > lo or e > 0) then P.i_thr = clamp(P.i_thr + 0.0035 * e * dt, 0, 1) end
  P.thrF = P.thrF + clamp(clamp(u, lo, hi) - P.thrF, -0.25 * dt, 0.25 * dt)
  wr("thr", P.thrF)
end

-- Height wanted at a distance (nm) from the threshold, feet.
local function profile(d)
  local slope = 318 -- ft per nm, 3 degrees
  if d < 9 then return THR_ELEV_FT + 50 + slope * d end
  local base = THR_ELEV_FT + 50 + slope * 9
  if d < 13.5 then return base end
  return min(CRUISE_FT, base + 300 * (d - 13.5))
end

local function lateral(s)
  local a, b = WPT[P.leg], WPT[P.leg + 1]
  local trk = course(a, b)
  local x, y = xy(a, s.pos)
  local c, t = cos(rad(trk)), sin(rad(trk))
  local along, xtk = x * t + y * c, x * c - y * t
  local left = dist(a, b) - along
  if P.leg < #WPT - 1 then
    local turn = abs(wrap(course(b, WPT[P.leg + 2]) - trk))
    local lead = max(200, s.gs ^ 2 / (9.81 * math.tan(rad(20))) * math.tan(rad(turn / 2)) + s.gs * 3)
    if left < lead and s.agl > 100 then
      P.leg = P.leg + 1
      say("next " .. WPT[P.leg + 1].name)
      return lateral(s)
    end
  end
  local final = P.leg >= #WPT - 2
  local want = clamp(xtk * (final and 0.035 or 0.012) * 70 / max(60, s.gs), -30, 30)
  P.i_x = P.i_x or 0
  if final and abs(xtk) < 150 then P.i_x = clamp(P.i_x + 0.0012 * xtk * s.dt, -6, 6) end
  local e = wrap(trk - want - (final and P.i_x or 0) - s.track)
  return xtk, left, e, trk
end

local function togo(s, left)
  local d = left
  for i = P.leg + 1, #WPT - 2 do d = d + dist(WPT[i], WPT[i + 1]) end
  if P.leg >= #WPT - 1 then return -dist(s.pos, THR) / NM end
  return d / NM
end

-- Steering on the runway centreline a-b.
local function steer(s, a, b, dt)
  local trk = course(a, b)
  local x, y = xy(a, s.pos)
  local xtk = x * cos(rad(trk)) - y * sin(rad(trk))
  local want = clamp(-0.35 * xtk, -6, 6)
  local e = wrap(trk + want - s.psi)
  P.i_yaw = clamp(P.i_yaw + 0.004 * e * dt, -0.15, 0.15)
  local k = clamp(25 / max(12, s.gs), 0.35, 1.2)
  wr("yoke_y", clamp(k * (0.06 * e - 0.05 * s.r) + P.i_yaw, -0.6, 0.6))
  return xtk
end

local function fly()
  local dt = rd("dt")
  if rd("paused") ~= 0 or rd("replay") ~= 0 or dt <= 0 then return end
  local real = dt
  dt = min(dt, 0.1)
  P.tPhase = P.tPhase + dt
  local s = { dt = dt, pos = { lat = rd("lat"), lon = rd("lon") }, alt = rd("elev") / FT,
    agl = rd("agl") - P.agl0, theta = rd("theta"), phi = rd("phi"), psi = rd("psi"), track = rd("track"),
    p = rd("p"), q = rd("q"), r = rd("r"), gs = rd("gs"), ias = rd("ias"), vs = rd("vs"),
    ground = rd("onground") ~= 0 }
  if rd("crashed") ~= 0 then say("CRASHED in phase " .. P.phase) release() return end
  local f = min(1, dt / 0.8)
  local prev = P.iasF
  P.iasF = P.iasF + (s.ias - P.iasF) * f
  P.accel = P.accel + ((P.iasF - prev) / dt - P.accel) * min(1, dt / 1.0)

  local ph, xtk, d = P.phase, 0, 170
  if ph == "setup" then
    wr("brk_l", 1) wr("brk_r", 1)
    if P.tPhase > 4 and abs(rd("flap") - 1 / max(1, rd("detents"))) < 0.03 then setPhase("takeoff")
    elseif P.tPhase > 60 then say("NOT STARTED: the flaps did not move (no hydraulics?)") release() return end
  elseif ph == "takeoff" then
    P.thrF = min(P.tPhase < 5 and 0.5 or 1, P.thrF + 0.3 * dt)
    wr("thr", P.thrF)
    local b = P.tPhase < 3 and 1 or 0
    wr("brk_l", b) wr("brk_r", b)
    xtk = steer(s, DEP, DEP_END, dt)
    if P.tPhase > 25 and s.gs < 15 then
      wr("thr", 0) wr("brk_l", 1) wr("brk_r", 1)
      say("STOPPED: the aircraft is not accelerating; check the gust lock and parking brake") release() return
    end
    if abs(xtk) > 25 and s.ground and s.ias < P.vr then
      wr("thr", 0) wr("brk_l", 1) wr("brk_r", 1)
      say("STOPPED: too far from the runway centreline") release() return
    end
    parking(0)
    -- takeoff trim is nose-up: keep the nose wheel down until VR
    if s.ias > 70 and s.theta > 0.5 then P.held = true end
    P.th_cmd = 0
    if P.held then elevator(s, dt) end
    ailerons(s, 0)
    if s.ias > P.vr then P.th_cmd = s.theta setPhase("rotate") end
  elseif ph == "rotate" then
    wr("thr", 1)
    P.th_cmd = min(11, P.th_cmd + 2.5 * dt)
    elevator(s, dt)
    ailerons(s, 0)
    if s.ground then xtk = steer(s, DEP, DEP_END, dt) else wr("yoke_y", 0) end
    if s.agl > 15 and s.vs > 1.5 then gear(false) end
    if s.agl > 120 then
      P.i_theta, P.vs_cl, P.i_thr, P.thrF = P.th_cmd, clamp(s.vs, 5, 13), 1, 1
      setPhase("climb")
    end
    if P.tPhase > 20 and s.ground then
      wr("thr", 0) wr("brk_l", 1) wr("brk_r", 1)
      say("STOPPED: the aircraft did not lift off") release() return
    end
  elseif ph == "climb" or ph == "cruise" or ph == "descent" or ph == "approach" then
    local left, e
    xtk, left, e = lateral(s)
    d = togo(s, left)
    holdFlaps(dt)
    local near = ph == "approach" and d < 9
    local bank = clamp(e * (near and 1.0 or 1.3), -(near and 15 or 25), near and 15 or 25)
    ailerons(s, bank)
    wr("yoke_y", clamp(-0.010 * s.r, -0.1, 0.1))
    local path = profile(d)
    if ph == "climb" then
      local kt = s.agl < 330 and 175 or (s.alt < 10000 and 240 or 280)
      if rd("mach") > 0.70 then kt = min(kt, P.iasF) end
      if P.iasF > 185 and s.agl > 250 then flaps(0) end
      -- full climb power, less only when the climb limit can't hold the speed
      local full = s.agl > 330 and 0.95 or 1
      P.thrF = clamp(P.thrF + clamp(full - 0.02 * max(0, P.iasF - kt - 8) - P.thrF, -0.1, 0.1) * dt, 0.4, 1)
      wr("thr", P.thrF)
      -- speed on pitch: climb faster when fast, slower when slow
      P.vs_cl = clamp(P.vs_cl + (0.012 * (P.iasF - kt) + 0.45 * P.accel) * dt, 2, 17)
      local lim = (min(CRUISE_FT, path) - s.alt) * FT * 0.10
      flyVS(s, min(P.vs_cl, max(0, lim)), dt)
      if s.alt > CRUISE_FT - 150 then P.i_thr = 0.75 setPhase("cruise") end
      if d < 90 and path < s.alt + 200 then P.i_thr = 0.4 setPhase("descent") end
    elseif ph == "cruise" then
      flyVS(s, clamp((CRUISE_FT - s.alt) * FT * 0.08, -4, 4), dt)
      speed(s, rd("mach") > 0.735 and P.iasF - 3 or 290, dt, 0.2, 0.95)
      if path < CRUISE_FT - 30 then setPhase("descent") end
    else
      local slope = (profile(d - 0.3) - profile(d + 0.3)) / 0.6 * FT / NM -- per metre flown
      local vs = s.gs * slope + clamp((path - s.alt) * FT * (near and 0.16 or 0.06), -5, near and 3 or 4)
      flyVS(s, clamp(vs, -18, 6), dt)
      local kt = 280
      if s.alt < 11000 then kt = 248 end
      if d < 18 then kt = 210 end
      if d < 13.5 then kt = 180 end
      if d < 10 then kt = 160 end
      if d < 7 then kt = P.vref + 6 end
      if P.iasF < 215 and d < 18 then flaps(max(1, P.flapN)) end
      if P.iasF < 188 and d < 13.5 then flaps(max(2, P.flapN)) end
      if d < 10.5 and P.iasF < 220 then gear(true) end
      if d < 7.5 and P.iasF < 160 then flaps(3) end
      local over = P.iasF - kt
      local sb = 0
      if d > 8 and P.flapN < 3 and over > 12 then sb = clamp((over - 8) / 30, 0, 0.8) end
      P.sb = (P.sb or 0) + clamp(sb - (P.sb or 0), -0.3 * dt, 0.3 * dt)
      wr("spd_brk", P.sb)
      speed(s, kt, dt, 0, 0.95)
      if ph == "descent" and d < 12 then setPhase("approach") end
      if ph == "approach" and s.agl < 14 and d < 0.6 then
        P.fl_vs = s.vs
        P.fl_thr = P.thrF
        setPhase("flare")
      end
    end
    elevator(s, dt)
    P.togo = d
  elseif ph == "flare" then
    local _, _, e, trk = lateral(s)
    xtk = lateral(s)
    ailerons(s, clamp(1.6 * e, -7, 7))
    -- point the nose down the runway for touchdown
    if s.agl < 3 then wr("yoke_y", clamp(0.03 * wrap(trk - s.psi) - 0.03 * s.r, -0.35, 0.35)) end
    local vs = -max(0.6, 0.23 * max(0, s.agl) + 0.1)
    local v = max(50, s.gs)
    local err = deg(math.atan2(max(P.fl_vs, vs) - s.vs, v))
    P.i_theta = clamp(P.i_theta + 0.55 * err * dt, -2, 8)
    local want = clamp(P.i_theta + 1.1 * err, -1, 8)
    P.th_cmd = P.th_cmd + clamp(want - P.th_cmd, -2 * dt, 3.5 * dt)
    elevator(s, dt)
    P.thrF = max(0, P.thrF - (s.agl < 7 and 0.16 or 0.02) * dt)
    wr("thr", P.thrF)
    d = 0
    if not s.ground then P.lastVS = s.vs end
    if s.ground then
      P.touch = { fpm = (P.lastVS or s.vs) / FT * 60, xtk = xtk, kt = s.ias }
      P.touch.past = dist(s.pos, THR)
      say(string.format("touchdown at %.0f fpm, %.0f kt, %.1f m from the centreline, %.0f m past the threshold",
        P.touch.fpm, P.touch.kt, xtk, P.touch.past))
      P.i_yaw = 0
      setPhase("rollout")
    end
  elseif ph == "rollout" then
    d = 0
    wr("thr", 0)
    wr("spd_brk", 1)
    xtk = steer(s, THR, THR_END, dt)
    ailerons(s, 0)
    wr("yoke_p", s.gs > 25 and clamp(P.el * max(0, 1 - P.tPhase / 4), -0.3, 0.4) or 0)
    local b = P.tPhase > 2.5 and 0.45 or 0
    wr("brk_l", b) wr("brk_r", b)
    if s.gs < 0.5 then
      wr("spd_brk", 0) parking(1)
      csv(string.format("# frames: %d", P.frames or 0))
      say("FINISHED: stopped on the runway in " .. F.to)
      release()
      return
    end
  end

  -- log
  P.frames = (P.frames or 0) + 1
  P.fsum, P.fn, P.fmax = P.fsum + real, P.fn + 1, max(P.fmax, real)
  local now = floor(rd("now"))
  if now ~= P.lastLog then
    P.lastLog = now
    csv(string.format("%s,%d,%s,%.5f,%.5f,%.0f,%.0f,%.0f,%.3f,%.0f,%.0f,%.1f,%.1f,%.0f,%.0f,%.1f,%.2f,%.0f,%.2f,%.1f,%.1f",
      os.date("%H:%M:%S"), now, P.phase, s.pos.lat, s.pos.lon, s.alt, s.agl / FT, s.ias, rd("mach"), s.gs * 3600 / NM,
      s.vs / FT * 60, s.theta, s.phi, s.track, xtk, d, P.thrF, rd("n1"), rd("flap"), P.fsum / P.fn * 1000, P.fmax * 1000))
    P.fsum, P.fn, P.fmax = 0, 0, 0
    P.hud = string.format("%s   %.0f nm to go   %.0f ft   %.0f kt", P.phase, d, s.alt, s.ias)
  end
end

function aop_frame()
  if not P.on then return end
  local ok, err = pcall(fly)
  if not ok then
    say("ERROR, you have the controls: " .. tostring(err))
    release()
  end
end

function aop_draw()
  if P.on then
    draw_string(30, 60, "TEST PILOT  " .. (P.hud or ""), 0.4, 1, 0.4)
  elseif P.msg ~= "" then
    draw_string(30, 60, "TEST PILOT  " .. P.msg, 1, 0.9, 0.3)
  end
end

for i, f in ipairs(FLIGHTS) do
  add_macro("Test flight " .. f.title .. " (Legacy 650)", "aop_start(" .. i .. ")", "aop_stop(" .. i .. ")", "deactivate")
end
do_every_frame("aop_frame()")
do_every_draw("aop_draw()")
do_on_exit("aop_stop()")
