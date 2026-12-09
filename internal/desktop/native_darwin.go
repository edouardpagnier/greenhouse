package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

static bool atLogin; // main thread only

// The launch event can only be read while the app is being launched.
static void watchLaunch(void) {
	[NSNotificationCenter.defaultCenter
		addObserverForName:NSApplicationDidFinishLaunchingNotification object:nil queue:nil
		usingBlock:^(NSNotification *n) {
			NSAppleEventDescriptor *e = NSAppleEventManager.sharedAppleEventManager.currentAppleEvent;
			atLogin = e.eventID == kAEOpenApplication &&
				[e paramDescriptorForKeyword:keyAEPropData].enumCodeValue == keyAELaunchedAsLogInItem;
		}];
}

// Going through the main queue waits for the end of the launch.
static bool launchedAtLogin(void) {
	__block bool result;
	dispatch_sync(dispatch_get_main_queue(), ^{ result = atLogin; });
	return result;
}

static bool confirm(const char *title, const char *text, const char *action) {
	@autoreleasepool {
		NSAlert *alert = [NSAlert new];
		alert.messageText = @(title);
		alert.informativeText = @(text);
		// Cancel comes first: Enter must not confirm by accident.
		[alert addButtonWithTitle:@"Cancel"];
		[alert addButtonWithTitle:@(action)].hasDestructiveAction = YES;
		[NSApp activateIgnoringOtherApps:YES];
		return [alert runModal] == NSAlertSecondButtonReturn;
	}
}
*/
import "C"

import "unsafe"

// watchLaunch must be called before the app runs, for launchedAtLogin.
func watchLaunch() { C.watchLaunch() }

// launchedAtLogin reports whether macOS opened the app as a login item. Not
// from the main thread.
func launchedAtLogin() bool { return bool(C.launchedAtLogin()) }

// confirm asks a question and waits for the answer. Main thread only.
func confirm(title, text, action string) bool {
	t, x, a := C.CString(title), C.CString(text), C.CString(action)
	defer C.free(unsafe.Pointer(t))
	defer C.free(unsafe.Pointer(x))
	defer C.free(unsafe.Pointer(a))
	return bool(C.confirm(t, x, a))
}
