// SPDX-License-Identifier: BSD-2-Clause
// SPDX-FileCopyrightText: 2026 Aryan Ameri <github@aryan.ameri.coffee>

// The module libvips-load opens, built as sharp's is: a shared object that
// links libvips-cpp and libvips by the flags the carrier's vips-cpp.pc
// gives, and finds them through its RUNPATH. Its convert reads each IN
// and writes it to its OUT, as pairs in argv, through vips::VImage.
#include <cstdio>
#include <vips/vips8>

extern "C" int convert(int argc, char **argv) {
	if (VIPS_INIT("libvips-load") != 0) {
		std::fprintf(stderr, "vips_init: %s\n", vips_error_buffer());
		return 1;
	}
	try {
		for (int i = 0; i + 1 < argc; i += 2) {
			vips::VImage::new_from_file(argv[i]).write_to_file(argv[i + 1]);
		}
	} catch (const vips::VError &error) {
		std::fprintf(stderr, "convert: %s\n", error.what());
		return 1;
	}
	return 0;
}
