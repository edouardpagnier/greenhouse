package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Cocoa
#import <Cocoa/Cocoa.h>

// Asynchronous so as to be callable from any thread, the main one included.
static void setDockIcon(bool visible) {
	dispatch_async(dispatch_get_main_queue(), ^{
		[NSApp setActivationPolicy:visible ? NSApplicationActivationPolicyRegular
		                                   : NSApplicationActivationPolicyAccessory];
	});
}
*/
import "C"

// setDockIcon shows or hides the app in the Dock and the app switcher.
func setDockIcon(visible bool) { C.setDockIcon(C.bool(visible)) }
