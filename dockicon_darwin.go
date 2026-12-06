//go:build darwin

package main

/*
#cgo CFLAGS: -x objective-c
#cgo LDFLAGS: -framework Cocoa
#include <stdlib.h>
#import <Cocoa/Cocoa.h>

static void setDockIconC(const char* path) {
	@autoreleasepool {
		NSString* p = [NSString stringWithUTF8String:path];
		NSImage* img = [[NSImage alloc] initWithContentsOfFile:p];
		if (img != nil) {
			[NSApp setApplicationIconImage:img];
		}
	}
}
*/
import "C"

import (
	"os"
	"unsafe"
)

// setDockIcon — логотип игры в Dock, пока она запущена.
func setDockIcon(path string) {
	if _, err := os.Stat(path); err != nil {
		return
	}
	cs := C.CString(path)
	defer C.free(unsafe.Pointer(cs))
	C.setDockIconC(cs)
}
