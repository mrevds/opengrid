//go:build darwin

package platform

/*
#cgo LDFLAGS: -framework CoreText -framework CoreFoundation
#include <CoreText/CoreText.h>
#include <CoreFoundation/CoreFoundation.h>
#include <stdlib.h>

static char** ogCopyMacFontFamilies(int* outCount) {
	CFArrayRef families = CTFontManagerCopyAvailableFontFamilyNames();
	if (families == NULL) {
		*outCount = 0;
		return NULL;
	}
	CFIndex count = CFArrayGetCount(families);
	char** list = (char**)calloc((size_t)count, sizeof(char*));
	int written = 0;
	for (CFIndex i = 0; i < count; i++) {
		CFStringRef s = (CFStringRef)CFArrayGetValueAtIndex(families, i);
		if (s == NULL) continue;
		CFIndex maxSize = CFStringGetMaximumSizeForEncoding(CFStringGetLength(s), kCFStringEncodingUTF8) + 1;
		char* buf = (char*)malloc((size_t)maxSize);
		if (buf != NULL && CFStringGetCString(s, buf, maxSize, kCFStringEncodingUTF8)) {
			list[written++] = buf;
		} else {
			free(buf);
		}
	}
	CFRelease(families);
	*outCount = written;
	return list;
}

static void ogFreeMacFontFamilies(char** list, int count) {
	if (list == NULL) return;
	for (int i = 0; i < count; i++) {
		free(list[i]);
	}
	free(list);
}
*/
import "C"
import "unsafe"

// ListSystemFonts returns Office compatibility fonts plus all macOS CoreText font families.
func ListSystemFonts() []string {
	var count C.int
	cList := C.ogCopyMacFontFamilies(&count)
	if cList == nil || count <= 0 {
		return MergeAndSortFonts(nil)
	}
	defer C.ogFreeMacFontFamilies(cList, count)

	ptrs := unsafe.Slice(cList, int(count))
	sys := make([]string, 0, int(count))
	for _, p := range ptrs {
		if p != nil {
			sys = append(sys, C.GoString(p))
		}
	}
	return MergeAndSortFonts(sys)
}
