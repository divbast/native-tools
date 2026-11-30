// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// libvips-load LIBVIPS IN OUT [IN OUT ...]: loads LIBVIPS, a libvips.so.42,
// by its path, as Node loads sharp's module and the module loads libvips,
// then reads each IN and writes it to its OUT, and last prints the path of
// every shared object mapped into the process, one a line, as
// /proc/self/maps lists them. The libvips-seerr stage runs it, under the
// Node 22 runtime's loader and libraries, on the carrier's /lib copied to
// a directory no loader searches, to see where each library comes from.
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>

typedef int (*init_fn)(const char *);
typedef void *(*load_fn)(const char *, ...);
typedef int (*save_fn)(void *, const char *, ...);
typedef const char *(*error_fn)(void);
typedef void (*unref_fn)(void *);

int main(int argc, char **argv) {
	if (argc < 4 || argc % 2 != 0) {
		fprintf(stderr, "usage: libvips-load LIBVIPS IN OUT [IN OUT ...]\n");
		return 2;
	}
	void *vips = dlopen(argv[1], RTLD_NOW | RTLD_LOCAL);
	if (vips == NULL) {
		fprintf(stderr, "dlopen %s: %s\n", argv[1], dlerror());
		return 1;
	}
	init_fn init = (init_fn)dlsym(vips, "vips_init");
	load_fn load = (load_fn)dlsym(vips, "vips_image_new_from_file");
	save_fn save = (save_fn)dlsym(vips, "vips_image_write_to_file");
	error_fn error = (error_fn)dlsym(vips, "vips_error_buffer");
	unref_fn unref = (unref_fn)dlsym(vips, "g_object_unref");
	if (init == NULL || load == NULL || save == NULL || error == NULL || unref == NULL) {
		fprintf(stderr, "%s has no symbol of those libvips-load calls\n", argv[1]);
		return 1;
	}
	if (init("libvips-load") != 0) {
		fprintf(stderr, "vips_init: %s\n", error());
		return 1;
	}
	for (int i = 2; i < argc; i += 2) {
		void *image = load(argv[i], NULL);
		if (image == NULL || save(image, argv[i + 1], NULL) != 0) {
			fprintf(stderr, "%s to %s: %s\n", argv[i], argv[i + 1], error());
			return 1;
		}
		unref(image);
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
