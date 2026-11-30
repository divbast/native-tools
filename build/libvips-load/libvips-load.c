// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// libvips-load MODULE IN OUT [IN OUT ...]: loads MODULE, a shared object
// built as sharp's module is, which needs libvips-cpp.so.42 and finds it
// through its RUNPATH, by its path with dlopen, as Node loads sharp's
// module late, after start-up; has its convert read each IN and write it
// to its OUT through libvips' C++ API; and last prints the path of every
// shared object mapped into the process, one a line, as /proc/self/maps
// lists them. The libvips-seerr stage runs it, under the Node 22 runtime's
// loader and libraries, with the carrier's /lib copied to a directory no
// loader searches, to see where each library comes from.
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef int (*convert_fn)(int, char **);

int main(int argc, char **argv) {
	if (argc < 4 || argc % 2 != 0) {
		fprintf(stderr, "usage: libvips-load MODULE IN OUT [IN OUT ...]\n");
		return 2;
	}
	void *module = dlopen(argv[1], RTLD_NOW | RTLD_LOCAL);
	if (module == NULL) {
		fprintf(stderr, "dlopen %s: %s\n", argv[1], dlerror());
		return 1;
	}
	convert_fn convert = (convert_fn)dlsym(module, "convert");
	if (convert == NULL) {
		fprintf(stderr, "%s has no symbol convert\n", argv[1]);
		return 1;
	}
	if (convert(argc - 2, argv + 2) != 0) {
		return 1;
	}
	FILE *maps = fopen("/proc/self/maps", "r");
	if (maps == NULL) {
		perror("/proc/self/maps");
		return 1;
	}
	char line[4096];
	while (fgets(line, sizeof line, maps) != NULL) {
		char *path = strchr(line, '/');
		if (path != NULL && strstr(path, ".so") != NULL) {
			fputs(path, stdout);
		}
	}
	fclose(maps);
	return 0;
}
