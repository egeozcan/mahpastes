//go:build darwin && cgo

// Carbon hot keys (RegisterEventHotKey). Unlike a CGEventTap they need no
// Accessibility or Input Monitoring permission: the system delivers only the
// registered combination, and only to this application. Carbon calls run on
// the main thread, where Wails runs the NSApplication loop that delivers them.

#import <Carbon/Carbon.h>
#import <Foundation/Foundation.h>
#include <ctype.h>
#include <stdint.h>

extern void globalShortcutPressed(uint32_t id);

static const OSType gsSignature = 'mahp';
static EventHandlerRef gsHandler = NULL;

static OSStatus gsHotKeyHandler(EventHandlerCallRef next, EventRef event, void *data) {
    EventHotKeyID hkid;
    OSStatus err = GetEventParameter(event, kEventParamDirectObject, typeEventHotKeyID,
                                     NULL, sizeof(hkid), NULL, &hkid);
    if (err != noErr || hkid.signature != gsSignature) {
        return eventNotHandledErr;
    }
    globalShortcutPressed(hkid.id);
    return noErr;
}

static void gsOnMain(dispatch_block_t block) {
    if ([NSThread isMainThread]) {
        block();
    } else {
        dispatch_sync(dispatch_get_main_queue(), block);
    }
}

int gsRegister(uint32_t id, uint32_t keyCode, uint32_t modifiers, uintptr_t *outRef) {
    __block OSStatus status = noErr;
    __block EventHotKeyRef ref = NULL;
    gsOnMain(^{
        if (gsHandler == NULL) {
            EventTypeSpec spec = { kEventClassKeyboard, kEventHotKeyPressed };
            status = InstallApplicationEventHandler(NewEventHandlerUPP(gsHotKeyHandler),
                                                    1, &spec, NULL, &gsHandler);
            if (status != noErr) {
                gsHandler = NULL;
                return;
            }
        }
        EventHotKeyID hkid = { gsSignature, id };
        status = RegisterEventHotKey(keyCode, modifiers, hkid, GetApplicationEventTarget(), 0, &ref);
    });
    *outRef = (uintptr_t)ref;
    return (int)status;
}

void gsUnregister(uintptr_t ref) {
    gsOnMain(^{
        UnregisterEventHotKey((EventHotKeyRef)ref);
    });
}

// gsKeyCodeForLetter finds the key that types ch (a lowercase ASCII letter)
// on the current ASCII-capable layout, so a shortcut recorded as "z" is the
// key labelled Z on a German keyboard too. -1 when no key types it.
int gsKeyCodeForLetter(uint16_t ch) {
    __block int found = -1;
    gsOnMain(^{
        TISInputSourceRef source = TISCopyCurrentASCIICapableKeyboardLayoutInputSource();
        if (source == NULL) {
            return;
        }
        CFDataRef data = (CFDataRef)TISGetInputSourceProperty(source, kTISPropertyUnicodeKeyLayoutData);
        if (data != NULL) {
            const UCKeyboardLayout *layout = (const UCKeyboardLayout *)CFDataGetBytePtr(data);
            for (UInt16 code = 0; code < 128 && found < 0; code++) {
                UInt32 dead = 0;
                UniChar chars[4];
                UniCharCount length = 0;
                OSStatus err = UCKeyTranslate(layout, code, kUCKeyActionDisplay, 0, LMGetKbdType(),
                                              kUCKeyTranslateNoDeadKeysBit, &dead, 4, &length, chars);
                if (err == noErr && length == 1 && chars[0] < 128 && tolower(chars[0]) == ch) {
                    found = code;
                }
            }
        }
        CFRelease(source);
    });
    return found;
}
