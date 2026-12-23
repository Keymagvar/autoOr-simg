// Stands in for X-Plane: loads the plugin, plays a flight load, unloads it.
//   test_host <plugin.xpl> <fake X-Plane folder with a trailing slash>
#include <dlfcn.h>
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>

#include "XPLMDataAccess.h"
#include "XPLMPlanes.h"
#include "XPLMPlugin.h"
#include "XPLMProcessing.h"
#include "XPLMUtilities.h"

static const char *sys;
static XPLMFlightLoop_f loop;
void XPLMGetSystemPath(char p[512]) { strcpy(p, sys); }
void XPLMEnableFeature(const char *f, int on) { (void)f, (void)on; }
XPLMDataRef XPLMFindDataRef(const char *n) { return (XPLMDataRef)(strstr(n, "latitude") ? "a" : "b"); }
double XPLMGetDatad(XPLMDataRef r) { return *(const char *)r == 'a' ? 52.3667 : 13.5033; }
void XPLMGetNthAircraftModel(int i, char f[256], char p[512]) { (void)i, strcpy(f, "Test.acf"), strcpy(p, "/Test.acf"); }
void XPLMRegisterFlightLoopCallback(XPLMFlightLoop_f f, float i, void *r) { (void)i, (void)r, loop = f; }
void XPLMUnregisterFlightLoopCallback(XPLMFlightLoop_f f, void *r) { (void)f, (void)r, loop = NULL; }

static void touch(const char *rel, int flags) {
	char p[4096];
	snprintf(p, sizeof p, "%s%s", sys, rel);
	int fd = open(p, flags, 0644);
	if (fd < 0) perror(p), exit(1);
	usleep(50000); // a real load holds the file open for a while
	close(fd);
}

int main(int argc, char **argv) {
	if (argc != 3) return 2;
	sys = argv[2];
	for (int round = 0; round < 2; round++) { // twice: disable and enable again must work
		void *h = dlopen(argv[1], RTLD_NOW | RTLD_LOCAL);
		if (!h) return fprintf(stderr, "%s\n", dlerror()), 1;
		int (*start)(char *, char *, char *) = (int (*)(char *, char *, char *))dlsym(h, "XPluginStart");
		int (*enable)(void) = (int (*)(void))dlsym(h, "XPluginEnable");
		void (*disable)(void) = (void (*)(void))dlsym(h, "XPluginDisable");
		void (*stop)(void) = (void (*)(void))dlsym(h, "XPluginStop");
		void (*msg)(XPLMPluginID, int, void *) = (void (*)(XPLMPluginID, int, void *))dlsym(h, "XPluginReceiveMessage");
		if (!start || !enable || !disable || !stop || !msg) return fprintf(stderr, "missing entry point\n"), 1;
		char a[256], b[256], c[256];
		if (!start(a, b, c) || !enable()) return 1;
		usleep(300000);
		loop(0, 0, 0, NULL);
		touch("Output/preferences/Freeflight.prf", O_CREAT | O_WRONLY | O_TRUNC);
		msg(XPLM_PLUGIN_XPLANE, XPLM_MSG_PLANE_LOADED, (void *)0);
		msg(XPLM_PLUGIN_XPLANE, XPLM_MSG_FMOD_BANK_LOADED, (void *)0);
		msg(XPLM_PLUGIN_XPLANE, XPLM_MSG_WEATHER_DELIVERED, (void *)0);
		touch("Custom Scenery/z_xp_live/Earth nav data/+50+010/+52+013.dsf", O_RDONLY);
		touch("Custom Scenery/z_xp_live/textures/a.dds", O_RDONLY);
		usleep(1700000);
		loop(0, 0, 0, NULL);
		msg(XPLM_PLUGIN_XPLANE, XPLM_MSG_SCENERY_LOADED, (void *)0);
		disable();
		stop();
		dlclose(h);
	}
	return 0;
}
