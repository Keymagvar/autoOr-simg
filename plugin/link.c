// autoOr-simg's X-Plane plugin, test version: it only observes. It logs the
// order in which X-Plane sends plugin messages, writes its flight file and
// opens terrain files, to find where loading could be held until the
// scenery around the start position is ready.
//
// Everything goes to Output/autoOr-simg-plugin.log, and over loopback UDP
// to the app if it runs. The XPLM API is only called on X-Plane's main
// thread; the watcher thread never touches it.
#define _GNU_SOURCE
#include <dirent.h>
#include <errno.h>
#include <fcntl.h>
#include <limits.h>
#include <netinet/in.h>
#include <poll.h>
#include <pthread.h>
#include <stdarg.h>
#include <stdatomic.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/inotify.h>
#include <sys/socket.h>
#include <sys/stat.h>
#include <time.h>
#include <unistd.h>

#include "XPLMDataAccess.h"
#include "XPLMPlanes.h"
#include "XPLMPlugin.h"
#include "XPLMProcessing.h"
#include "XPLMUtilities.h"

#define VERSION "0.1.0" // keep equal to Version in internal/xpplugin
#define PORT 49533      // keep equal to Port in internal/xpplugin
#define EXPORT __attribute__((visibility("default")))

static char root[PATH_MAX]; // X-Plane's folder, with a trailing slash
static FILE *logf;
static pthread_mutex_t logmu = PTHREAD_MUTEX_INITIALIZER;
static int sock = -1;
static pthread_t thread;
static int thread_on;
static atomic_int stopping;
static _Atomic int64_t main_ms; // last frame, monotonic
static XPLMDataRef dr_lat, dr_lon;

static int64_t now_ms(void) {
	struct timespec t;
	clock_gettime(CLOCK_MONOTONIC, &t);
	return (int64_t)t.tv_sec * 1000 + t.tv_nsec / 1000000;
}

static void udp(const char *kind, const char *text) {
	if (sock < 0) return;
	char b[700];
	int n = snprintf(b, sizeof b, "autoOr-simg|" VERSION "|%s|%s", kind, text);
	if (n >= (int)sizeof b) n = sizeof b - 1;
	struct sockaddr_in a = {.sin_family = AF_INET, .sin_port = htons(PORT)};
	a.sin_addr.s_addr = htonl(INADDR_LOOPBACK);
	sendto(sock, b, n, MSG_DONTWAIT | MSG_NOSIGNAL, (struct sockaddr *)&a, sizeof a);
}

__attribute__((format(printf, 1, 2))) static void event(const char *fmt, ...) {
	char text[600], line[700];
	va_list ap;
	va_start(ap, fmt);
	vsnprintf(text, sizeof text, fmt, ap);
	va_end(ap);
	struct timespec t;
	struct tm tm;
	clock_gettime(CLOCK_REALTIME, &t);
	localtime_r(&t.tv_sec, &tm);
	snprintf(line, sizeof line, "%02d:%02d:%02d.%03ld %s", tm.tm_hour, tm.tm_min, tm.tm_sec, t.tv_nsec / 1000000, text);
	pthread_mutex_lock(&logmu);
	if (logf) {
		fprintf(logf, "%s\n", line);
		fflush(logf);
	}
	pthread_mutex_unlock(&logmu);
	udp("EV", line);
}

// ---- watcher thread -------------------------------------------------------

enum { W_DSF_PARENT = 1, W_DSF, W_TEX, W_PREFS };
#define MAX_WATCH 4096
static struct {
	int kind;
	char *dir; // relative to root
} watches[MAX_WATCH];

static void watch(int fd, const char *rel, int kind) {
	char p[PATH_MAX + 300];
	snprintf(p, sizeof p, "%s%s", root, rel);
	uint32_t mask = IN_ONLYDIR;
	if (kind == W_DSF_PARENT) mask |= IN_CREATE | IN_MOVED_TO;
	if (kind == W_DSF || kind == W_TEX) mask |= IN_OPEN;
	if (kind == W_PREFS) mask |= IN_CLOSE_WRITE | IN_MOVED_TO;
	int wd = inotify_add_watch(fd, p, mask);
	if (wd < 0 || wd >= MAX_WATCH) return;
	free(watches[wd].dir);
	watches[wd].dir = strdup(rel);
	watches[wd].kind = kind;
}

static void watch_pack(int fd, const char *rel) {
	char p[PATH_MAX + 300];
	snprintf(p, sizeof p, "%s%s", root, rel);
	watch(fd, rel, W_DSF_PARENT);
	DIR *d = opendir(p);
	if (!d) {
		event("not found: %s", rel);
		return;
	}
	for (struct dirent *e; (e = readdir(d));) {
		if (e->d_name[0] != '+' && e->d_name[0] != '-') continue;
		char sub[600];
		snprintf(sub, sizeof sub, "%s/%s", rel, e->d_name);
		watch(fd, sub, W_DSF);
	}
	closedir(d);
}

// held_here reports whether this process (X-Plane) has a file open whose
// path ends in tail; the app opens the same files.
static int held_here(const char *tail) {
	DIR *d = opendir("/proc/self/fd");
	if (!d) return 0;
	int found = 0;
	size_t tl = strlen(tail);
	for (struct dirent *e; !found && (e = readdir(d));) {
		char b[PATH_MAX];
		ssize_t n = readlinkat(dirfd(d), e->d_name, b, sizeof b - 1);
		if (n > 0 && (size_t)n >= tl && !memcmp(b + n - tl, tail, tl)) found = 1;
	}
	closedir(d);
	return found;
}

static int ends(const char *s, const char *suf) {
	size_t a = strlen(s), b = strlen(suf);
	return a >= b && !strcmp(s + a - b, suf);
}

static void *watcher(void *arg) {
	(void)arg;
	int fd = inotify_init1(IN_NONBLOCK | IN_CLOEXEC);
	if (fd < 0) event("file watching unavailable: %s", strerror(errno));
	else {
		watch(fd, "Output/preferences", W_PREFS);
		watch(fd, "Custom Scenery/z_xp_live/textures", W_TEX);
		watch_pack(fd, "Custom Scenery/z_xp_live/Earth nav data");
		watch_pack(fd, "Global Scenery/X-Plane 12 Global Scenery/Earth nav data");
	}
	int textures = 0;
	int64_t tex_since = 0, beat = 0;
	while (!atomic_load(&stopping)) {
		int64_t now = now_ms();
		if (now - beat >= 1000) {
			beat = now;
			char b[40];
			snprintf(b, sizeof b, "%lld", (long long)(now - atomic_load(&main_ms)));
			udp("HB", b);
		}
		if (textures && now - tex_since >= 1000) {
			event("FILE %d texture opens in z_xp_live since the last line", textures);
			textures = 0;
		}
		struct pollfd pf = {.fd = fd, .events = POLLIN};
		if (poll(&pf, 1, 200) <= 0) continue; // fd -1 just sleeps
		_Alignas(struct inotify_event) char buf[16384];
		ssize_t n = read(fd, buf, sizeof buf);
		for (ssize_t i = 0; i < n;) {
			struct inotify_event *e = (struct inotify_event *)(buf + i);
			i += sizeof *e + e->len;
			if (e->mask & IN_Q_OVERFLOW) {
				event("FILE some file events were lost");
				continue;
			}
			if (e->wd < 0 || e->wd >= MAX_WATCH || !watches[e->wd].dir || !e->len) continue;
			const char *dir = watches[e->wd].dir;
			switch (watches[e->wd].kind) {
			case W_PREFS:
				if (!strcmp(e->name, "Freeflight.prf")) event("FILE Freeflight.prf written");
				break;
			case W_DSF_PARENT:
				if (e->mask & IN_ISDIR) {
					char sub[600];
					snprintf(sub, sizeof sub, "%s/%s", dir, e->name);
					watch(fd, sub, W_DSF);
				}
				break;
			case W_DSF:
				if (ends(e->name, ".dsf"))
					event("FILE terrain opened: %s %s%s", strstr(dir, "z_xp_live") ? "ours" : "stock", e->name,
					      held_here(e->name) ? " (by X-Plane)" : " (reader unknown)");
				break;
			case W_TEX:
				if (!textures++) tex_since = now_ms();
				break;
			}
		}
	}
	if (textures) event("FILE %d texture opens in z_xp_live since the last line", textures);
	if (fd >= 0) close(fd);
	for (int i = 0; i < MAX_WATCH; i++) {
		free(watches[i].dir);
		watches[i].dir = NULL;
	}
	return NULL;
}

// ---- X-Plane callbacks ----------------------------------------------------

// Counts frames only to notice when X-Plane stops drawing them (loading).
static float frame(float a, float b, int c, void *r) {
	(void)a, (void)b, (void)c, (void)r;
	int64_t now = now_ms(), last = atomic_exchange(&main_ms, now);
	if (now - last > 1500) event("FRAME first one after %.1f s without frames", (now - last) / 1000.0);
	return -1;
}

EXPORT int XPluginStart(char *name, char *sig, char *desc) {
	strcpy(name, "autoOr-simg");
	strcpy(sig, "autoorsimg.link");
	strcpy(desc, "Test version " VERSION ": logs X-Plane's loading order for autoOr-simg.");
	XPLMEnableFeature("XPLM_USE_NATIVE_PATHS", 1);
	XPLMGetSystemPath(root); // the SDK asks for 512 bytes or more
	size_t n = strlen(root);
	if (n && root[n - 1] != '/' && n + 1 < sizeof root) strcpy(root + n, "/");
	char p[PATH_MAX + 64];
	snprintf(p, sizeof p, "%sOutput/autoOr-simg-plugin.log", root);
	struct stat st;
	int big = !stat(p, &st) && st.st_size > 5 << 20;
	logf = fopen(p, big ? "we" : "ae");
	sock = socket(AF_INET, SOCK_DGRAM | SOCK_CLOEXEC, 0);
	atomic_store(&main_ms, now_ms());
	time_t t = time(NULL);
	char day[40];
	struct tm tm;
	strftime(day, sizeof day, "%Y-%m-%d", localtime_r(&t, &tm));
	event("---- PLUGIN start, version " VERSION ", %s", day);
	return 1;
}

EXPORT int XPluginEnable(void) {
	dr_lat = XPLMFindDataRef("sim/flightmodel/position/latitude");
	dr_lon = XPLMFindDataRef("sim/flightmodel/position/longitude");
	XPLMRegisterFlightLoopCallback(frame, -1, NULL);
	atomic_store(&stopping, 0);
	thread_on = !pthread_create(&thread, NULL, watcher, NULL);
	event("PLUGIN enabled");
	return 1;
}

EXPORT void XPluginDisable(void) {
	XPLMUnregisterFlightLoopCallback(frame, NULL);
	atomic_store(&stopping, 1);
	if (thread_on) pthread_join(thread, NULL);
	thread_on = 0;
	event("PLUGIN disabled");
	udp("BYE", "");
}

EXPORT void XPluginStop(void) {
	event("PLUGIN stop");
	if (sock >= 0) close(sock);
	sock = -1;
	pthread_mutex_lock(&logmu);
	if (logf) fclose(logf);
	logf = NULL;
	pthread_mutex_unlock(&logmu);
}

EXPORT void XPluginReceiveMessage(XPLMPluginID from, int msg, void *param) {
	if (from != XPLM_PLUGIN_XPLANE) return;
	const char *what = NULL;
	switch (msg) {
	case XPLM_MSG_PLANE_LOADED: what = "PLANE_LOADED"; break;
	case XPLM_MSG_PLANE_UNLOADED: what = "PLANE_UNLOADED"; break;
	case XPLM_MSG_AIRPORT_LOADED: what = "AIRPORT_LOADED"; break;
	case XPLM_MSG_SCENERY_LOADED: what = "SCENERY_LOADED"; break;
	case XPLM_MSG_AIRPLANE_COUNT_CHANGED: what = "AIRPLANE_COUNT_CHANGED"; break;
	case XPLM_MSG_WILL_WRITE_PREFS: what = "WILL_WRITE_PREFS"; break;
	case XPLM_MSG_LIVERY_LOADED: what = "LIVERY_LOADED"; break;
	case XPLM_MSG_FMOD_BANK_LOADED: what = "FMOD_BANK_LOADED"; break;
	case XPLM_MSG_FMOD_BANK_UNLOADING: what = "FMOD_BANK_UNLOADING"; break;
	case XPLM_MSG_PLANE_CRASHED: what = "PLANE_CRASHED"; break;
	case 115: return; // weather updates, all the time
	}
	char num[24];
	if (!what) {
		snprintf(num, sizeof num, "message %d", msg);
		what = num;
	}
	double lat = dr_lat ? XPLMGetDatad(dr_lat) : 0, lon = dr_lon ? XPLMGetDatad(dr_lon) : 0;
	if (msg == XPLM_MSG_PLANE_LOADED || msg == XPLM_MSG_LIVERY_LOADED) {
		char file[256] = "", path[512] = "";
		int idx = (int)(intptr_t)param;
		if (idx == 0) XPLMGetNthAircraftModel(0, file, path);
		event("MSG %s plane %d %s at %.4f,%.4f", what, idx, file, lat, lon);
	} else {
		// for some messages the parameter is a pointer or unused: not logged
		event("MSG %s at %.4f,%.4f", what, lat, lon);
	}
}
